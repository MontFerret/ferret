package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type guardedLoan struct {
	*trackingCloser
	probes int
}

func (v *guardedLoan) ResourceID() uint64 {
	v.probes++

	return 1
}

func TestManagedOverloadsAndCache(t *testing.T) {
	const query = "RETURN [overx(), overx(1), overx(1,2), overx(1,2,3), overx(1,2,3,4), overx(1,2,3,4,5)]"
	for _, level := range optimizationLevels {
		t.Run(level.String(), func(t *testing.T) {
			type marker struct{}
			var calls, releases [6]int
			var previous context.Context
			run := 0
			publish := func(ctx context.Context, n int) (runtime.Int, error) {
				if ctx.Value(marker{}) != run {
					t.Fatal("cached registration lost the current parent")
				}

				calls[n]++
				if n == 0 {
					if previous != nil && sdk.Transfer(previous, nil) != sdk.ErrExpiredAuthority {
						t.Fatal("cached call reused an expired permit")
					}
					previous = ctx
				}
				if n == 1 {
					// A previous callback still has the same execution authority.
					ctx = previous
				}

				return sdk.Acquire(ctx, func(context.Context) (runtime.Int, func() error, error) {
					return 42, func() error { releases[n]++; return nil }, nil
				})
			}
			ns := runtime.NewLibrary()
			zero := sdk.Bind0(func(ctx context.Context) (runtime.Int, error) { return publish(ctx, 0) })
			requireManaged(t, sdk.RegisterFunctions(ns,
				sdk.Func("overx", zero),
				sdk.Func("overx", sdk.Bind1(func(ctx context.Context, _ runtime.Int) (runtime.Int, error) { return publish(ctx, 1) })),
				sdk.Func("overx", sdk.Bind2(func(ctx context.Context, _, _ runtime.Int) (runtime.Int, error) { return publish(ctx, 2) })),
				sdk.Func("overx", sdk.Bind3(func(ctx context.Context, _, _, _ runtime.Int) (runtime.Int, error) { return publish(ctx, 3) })),
				sdk.Func("overx", sdk.Bind4(func(ctx context.Context, _, _, _, _ runtime.Int) (runtime.Int, error) { return publish(ctx, 4) })),
				sdk.Func("overx", sdk.Bind(func(ctx context.Context, args ...runtime.Int) (runtime.Int, error) {
					if len(args) != 5 {
						t.Fatalf("variadic fallback ran for arity %d", len(args))
					}

					return publish(ctx, 5)
				})),
			))
			if err := sdk.RegisterFunctions(ns, sdk.Func("OVERX", zero)); err == nil {
				t.Fatal("accepted duplicate overload")
			}

			m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(6))
			defer m.Close()
			env := mustNewEnvironment(t, WithNamespace(ns))
			for run = 1; run <= 2; run++ {
				out, err := m.Run(context.WithValue(t.Context(), marker{}, run), env)
				requireManaged(t, err)
				for i := range calls {
					v, err := out.Root().(runtime.List).At(t.Context(), runtime.Int(i))
					if err != nil || v != runtime.Int(42) || calls[i] != run || releases[i] != run-1 {
						t.Fatalf("arity %d = %v, %v calls=%d releases=%d", i, v, err, calls[i], releases[i])
					}
				}
				requireManaged(t, out.Close())
				if calls != releases {
					t.Fatalf("calls=%v releases=%v", calls, releases)
				}
			}
		})
	}
}

func TestManagedSavedContextDuringNextCall(t *testing.T) {
	m := mustNewVM(t, mustCompileAt(t, compiler.Basic, "LET x = savex() RETURN spendx(x)"), WithResourceLimit(1))
	defer m.Close()
	var saved context.Context
	var starts, releases int
	open := func(context.Context) (int, func() error, error) {
		starts++

		return 7, func() error { releases++; return nil }, nil
	}
	env := mustNewEnvironment(t,
		WithFunction("savex", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
			saved = ctx

			return runtime.True, nil
		}),
		WithFunction("spendx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
			v, err := sdk.Acquire(saved, open)
			requireManaged(t, err)
			if _, err := sdk.Acquire(ctx, open); err != sdk.ErrResourceLimit || starts != 1 {
				t.Fatalf("current call had a second account: %v", err)
			}

			return runtime.Int(v), nil
		}))
	out := mustRunResult(t, m, env)
	if _, err := sdk.Acquire(saved, open); err != sdk.ErrExpiredAuthority || out.Root() != runtime.Int(7) || starts != 1 || releases != 0 {
		t.Fatalf("after handoff: %v starts=%d releases=%d", err, starts, releases)
	}
	requireManaged(t, out.Close())
	if releases != 1 {
		t.Fatalf("releases=%d", releases)
	}
}

func TestManagedLoanNeverInspectedForOwnership(t *testing.T) {
	loan := &guardedLoan{trackingCloser: newTrackingCloser("external")}
	env := mustNewEnvironment(t, WithParam("loan", loan), WithFunction("echox", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
		return args[0], nil
	}))
	for _, query := range []string{
		"RETURN echox(@loan)",
		"LET v = echox(@loan) RETURN [v, v]",
		"FUNC f(v) => echox(v) FUNC g(v) => f(v) RETURN g(@loan)",
	} {
		m := mustNewVM(t, mustCompileAt(t, compiler.Full, query), WithResourceLimit(1))
		out := mustRunResult(t, m, env)
		requireManaged(t, out.Close())
		requireManaged(t, m.Close())
		if loan.probes != 0 || loan.closed != 0 {
			t.Fatalf("%s: identity probes=%d releases=%d", query, loan.probes, loan.closed)
		}
	}
	m := mustNewVM(t, closeOperationProgram(loan), WithResourceLimit(1))
	out := mustRunResult(t, m, nil)
	requireManaged(t, out.Close())
	requireManaged(t, m.Close())
	if loan.probes != 0 || loan.closed != 0 {
		t.Fatalf("CLOSE inspected or released a loan: %d/%d", loan.probes, loan.closed)
	}
}

func TestManagedCancellationKeepsCommittedDuty(t *testing.T) {
	cause := errors.New("stopping")
	cleanup := errors.New("release failed")
	m := mustNewVM(t, mustCompileAt(t, compiler.Full, "RETURN stopx()"), WithResourceLimit(1),
		WithCleanupReporter(func(error) { t.Fatal("reported assigned release error") }))
	defer m.Close()
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	var calls, attempts int
	env := mustNewEnvironment(t, WithFunction("stopx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
		calls++
		requireManaged(t, sdk.Transfer(ctx, runtime.NewAcquisition(func() error {
			attempts++

			return cleanup
		})))
		cancel(cause)
		if attempts != 0 {
			t.Fatal("late cancellation retired an accepted duty before unwinding")
		}

		return runtime.True, nil
	}))
	for i := range 2 {
		r, err := m.Run(ctx, env)
		if r != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, cause) ||
			errors.Is(err, cleanup) != (i == 0) || calls != 1 || attempts != 1 {
			t.Fatalf("out=%v err=%v calls=%d attempts=%d", r, err, calls, attempts)
		}
	}
}
