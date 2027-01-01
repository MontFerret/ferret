package vm

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm/test"
)

type inspectingOffer struct {
	runtime.ManagedResource
	inspect func()
}

func (v inspectingOffer) ResourceID() uint64 {
	v.inspect()

	return v.ManagedResource.ResourceID()
}

func TestManagedResultTransfer(t *testing.T) {
	ctx := t.Context()
	r := runConversionResult(t, runtime.Int(42), 1)
	alias := *r
	other := runConversionResult(t, runtime.Int(43), 1)
	calls := 0
	h := runtime.NewAcquisition(func() error { calls++; return nil })
	offer := inspectingOffer{h, func() {
		if alias.Close() != sdk.ErrResourceBusy || alias.Root() != runtime.Int(42) ||
			TransferToResult(ctx, r, h) != sdk.ErrResourceBusy {
			t.Fatal("transfer did not protect the open result during host inspection")
		}
	}}
	cancelled, cancel := context.WithCancelCause(ctx)
	cause := errors.New("transfer canceled")
	cancel(cause)
	if err := TransferToResult(cancelled, r, nil); !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
		t.Fatalf("cancellation lost or checked after the malformed offer: %v", err)
	}

	requireManaged(t, TransferToResult(ctx, r, offer))
	copyOfHandle := *h
	requireManaged(t, TransferToResult(ctx, &alias, &copyOfHandle))
	for _, invalid := range []runtime.ManagedResource{nil, (*runtime.Acquisition)(nil), &runtime.Acquisition{}} {
		if err := TransferToResult(ctx, r, invalid); err != runtime.ErrInvalidAcquisition {
			t.Fatalf("invalid offer at capacity: %v", err)
		}
	}
	if TransferToResult(ctx, other, h) != runtime.ErrAcquisitionOwned || h.Close() != runtime.ErrAcquisitionOwned {
		t.Fatal("foreign result or source reclaimed an accepted offer")
	}
	refused := newTrackingCloser("source")
	source := runtime.NewAcquisition(refused.Close)
	if TransferToResult(ctx, r, source) != sdk.ErrResourceLimit || refused.closed != 0 || TrackLegacy(r, refused) {
		t.Fatal("managed result accepted a refused source")
	}
	requireManaged(t, alias.Close())
	requireManaged(t, r.Close())
	if calls != 1 || r.Root() != runtime.None || refused.closed != 0 || TransferToResult(ctx, other, h) != runtime.ErrAcquisitionSettled {
		t.Fatalf("wrong disposition: accepted=%d refused=%d", calls, refused.closed)
	}
	if err := TransferToResult(ctx, r, source); !errors.Is(err, runtime.ErrInvalidOperation) {
		t.Fatalf("closed result accepted offer: %v", err)
	}
	requireManaged(t, source.Close())
	requireManaged(t, other.Close())
	if refused.closed != 1 {
		t.Fatal("source lost its right to release")
	}
}

func TestManagedResultCompetingClaims(t *testing.T) {
	ctx := t.Context()
	results := [2]*Result{runConversionResult(t, runtime.True, 1), runConversionResult(t, runtime.True, 1)}
	started, resume := make(chan struct{}, 2), make(chan struct{})
	calls := 0
	handle := runtime.NewAcquisition(func() error { calls++; return nil })
	var done [2]chan error
	for i, r := range results {
		done[i] = make(chan error, 1)
		copied := *handle
		go func() {
			done[i] <- TransferToResult(ctx, r, inspectingOffer{&copied, func() {
				started <- struct{}{}
				<-resume
			}})
		}()
	}
	<-started
	<-started
	close(resume)
	winner := -1
	for i, answer := range done {
		switch err := <-answer; err {
		case nil:
			if winner != -1 {
				t.Fatal("two owners accepted the same handle")
			}
			winner = i
		case runtime.ErrAcquisitionOwned:
		default:
			t.Fatalf("unexpected admission error: %v", err)
		}
	}
	if winner < 0 {
		t.Fatal("both owners refused")
	}
	requireManaged(t, results[1-winner].Close())
	if calls != 0 {
		t.Fatal("loser released the backing")
	}
	requireManaged(t, results[winner].Close())
	if calls != 1 {
		t.Fatalf("physical releases=%d", calls)
	}
}

func TestManagedConversionLifetime(t *testing.T) {
	for _, mode := range []string{"success", "error", "panic", "cancel before", "cancel after", "cancel returned", "pure"} {
		t.Run(mode, func(t *testing.T) {
			r := runConversionResult(t, runtime.Int(5), 1)
			alias := *r
			work := errors.New("conversion")
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			var saved context.Context
			var caught any
			var err error
			var value, calls, releases int
			check := func(root runtime.Value) {
				calls++
				if root != runtime.Int(5) || r.Root() != root || alias.Close() != sdk.ErrResourceBusy {
					t.Fatal("conversion did not keep root live")
				}
			}
			pure := func(v runtime.Value) (Materialized[int], error) {
				check(v)

				return Materialized[int]{Value: 6}, nil
			}
			convert := func(call context.Context, root runtime.Value) (int, error) {
				check(root)
				saved = call
				_, err := sdk.Acquire(call, func(context.Context) (int, func() error, error) {
					return 6, func() error { releases++; return nil }, nil
				})
				requireManaged(t, err)
				switch mode {
				case "error":
					return 8, work
				case "panic":
					panic(work)
				case "cancel after":
					cancel(work)
				case "cancel returned":
					cancel(work)

					return 8, call.Err()
				}

				return 6, nil
			}
			func() {
				defer func() { caught = recover() }()
				if mode == "pure" {
					value, err = Materialize(r, pure)
				} else {
					if mode == "cancel before" {
						cancel(work)
					}
					value, err = MaterializeContext(ctx, r, convert)
				}
			}()

			wantCalls, wantReleases := 1, 1
			switch mode {
			case "pure", "success":
				if err != nil || value != 6 || caught != nil {
					t.Fatalf("value=%d err=%v panic=%v", value, err, caught)
				}
				if mode == "pure" {
					wantReleases = 0
				}
			case "error":
				if err != work || value != 0 || caught != nil {
					t.Fatalf("failed conversion value=%d err=%v panic=%v", value, err, caught)
				}
			case "panic":
				if caught != work || err != nil || value != 0 {
					t.Fatal("lost conversion panic")
				}
			default:
				if !errors.Is(err, context.Canceled) || !errors.Is(err, work) || value != 0 || caught != nil {
					t.Fatalf("cancellation value=%d err=%v panic=%v", value, err, caught)
				}
				if mode == "cancel before" {
					wantCalls, wantReleases = 0, 0
				}
			}
			if saved != nil && sdk.Transfer(saved, nil) != sdk.ErrExpiredAuthority {
				t.Fatal("conversion permit remained live")
			}
			_, pureErr := Materialize(&alias, pure)
			_, managedErr := MaterializeContext(t.Context(), r, convert)
			if !errors.Is(pureErr, runtime.ErrInvalidOperation) || !errors.Is(managedErr, runtime.ErrInvalidOperation) ||
				!errors.Is(TransferToResult(t.Context(), r, nil), runtime.ErrInvalidOperation) || calls != wantCalls || releases != 0 {
				t.Fatalf("after conversion: calls=%d releases=%d pure=%v managed=%v", calls, releases, pureErr, managedErr)
			}
			requireManaged(t, r.Close())
			requireManaged(t, alias.Close())
			if releases != wantReleases {
				t.Fatalf("accepted releases=%d, want %d", releases, wantReleases)
			}
		})
	}
}

func TestManagedResultReleaseEffects(t *testing.T) {
	a, b := errors.New("a"), errors.New("b")
	aggregate := errors.Join(a, b)
	r := runConversionResult(t, runtime.True, 1)
	requireManaged(t, TransferToResult(t.Context(), r, runtime.NewAcquisition(func() error { return aggregate })))
	if r.Close() != aggregate || r.Close() != nil {
		t.Fatal("sole prejoined fault changed or replayed")
	}

	r = runConversionResult(t, runtime.True, 3)
	var trace []int
	for i := range 3 {
		requireManaged(t, TransferToResult(t.Context(), r, runtime.NewAcquisition(func() error {
			trace = append(trace, i)
			switch i {
			case 2:
				if r.Root() != runtime.None || r.Close() != nil {
					t.Fatal("root remained live during disposal")
				}

				return nil
			case 1:
				panic(b)
			default:
				return aggregate
			}
		})))
	}
	err := r.Close()
	parts := err.(interface{ Unwrap() []error }).Unwrap()
	var panicErr *runtime.CleanupPanic
	if !slices.Equal(trace, []int{2, 1, 0}) || len(parts) != 2 || parts[1] != aggregate ||
		!errors.As(parts[0], &panicErr) || !errors.Is(parts[0], b) || panicErr.Payload != b || len(panicErr.Stack) == 0 {
		t.Fatalf("close trace=%v err=%v", trace, err)
	}
	requireManaged(t, r.Close())
	if len(trace) != 3 {
		t.Fatal("replayed release")
	}
}

func TestManagedOverlappingResults(t *testing.T) {
	for _, first := range []int{0, 1} {
		m := mustNewVM(t, mustCompileAt(t, compiler.Basic, "LET v = takelease() RETURN [[v], v]"),
			WithResourceLimit(1), WithTesting(test.WithBenchmarkMode()))
		var views [2]*trackingCloser
		var results [2]*Result
		var previous context.Context
		for i := range results {
			results[i] = mustRunResult(t, m, mustNewEnvironment(t, WithFunction("takelease", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				if previous != nil && sdk.Transfer(previous, nil) != sdk.ErrExpiredAuthority {
					t.Fatal("new run revived an old execution")
				}
				previous = ctx

				return sdk.Acquire(ctx, func(context.Context) (*trackingCloser, func() error, error) {
					views[i] = newTrackingCloser("lease")

					return views[i], views[i].Close, nil
				})
			})))
		}
		requireManaged(t, m.Close())
		if results[0] == results[1] || views[0] == views[1] {
			t.Fatal("shared result or lease across runs")
		}
		for i, r := range results {
			root := r.Root().(runtime.List)
			nested, err := root.At(t.Context(), 0)
			requireManaged(t, err)
			alias, err := nested.(runtime.List).At(t.Context(), 0)
			requireManaged(t, err)
			other, err := root.At(t.Context(), 1)
			requireManaged(t, err)
			if alias != views[i] || other != alias || views[i].closed != 0 {
				t.Fatal("lost live nested alias")
			}
		}
		requireManaged(t, results[first].Close())
		if views[first].closed != 1 || views[1-first].closed != 0 || results[1-first].Root() == runtime.None {
			t.Fatal("closing one result affected the other")
		}
		requireManaged(t, results[1-first].Close())
		if views[1-first].closed != 1 {
			t.Fatal("second result did not release independently")
		}
	}
}

func TestManagedConversionJoinsRollback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out := runConversionResult(t, runtime.True, 1)
		started, proceed, rollback := make(chan struct{}), make(chan struct{}), make(chan struct{})
		worker, done := make(chan error, 1), make(chan error, 1)
		var releases int
		go func() {
			_, err := MaterializeContext(t.Context(), out, func(ctx context.Context, _ runtime.Value) (int, error) {
				go func() {
					_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
						close(started)
						<-proceed

						return 7, func() error { releases++; <-rollback; return nil }, nil
					})
					worker <- err
				}()
				<-started

				return 1, nil
			})
			done <- err
		}()
		synctest.Wait()
		close(proceed)
		synctest.Wait()
		if releases != 1 || out.Close() != sdk.ErrResourceBusy || out.Root() != runtime.True || len(done) != 0 {
			t.Fatal("conversion ended before rollback")
		}
		close(rollback)
		if !errors.Is(<-worker, sdk.ErrExpiredAuthority) {
			t.Fatal("late materializer published")
		}
		requireManaged(t, <-done)
		requireManaged(t, out.Close())
	})
}

func TestManagedConversionBindsOriginalReporter(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")
	var seen, redirected []error
	program := mustCompileAt(t, compiler.None, "RETURN 7")
	m := mustNewVM(t, program, WithResourceLimit(1), WithCleanupReporter(func(e error) { seen = append(seen, e) }))
	r := mustRunResult(t, m, nil)
	requireManaged(t, m.Close())

	// Supply an unrelated live execution as the conversion's request. Its
	// authority and sink must never displace the detached result's.
	other := mustNewVM(t, mustCompileAt(t, compiler.None, "RETURN requestx()"), WithResourceLimit(1),
		WithCleanupReporter(func(e error) { redirected = append(redirected, e) }))
	env := mustNewEnvironment(t, WithFunction("requestx", func(parent context.Context, _ ...runtime.Value) (runtime.Value, error) {
		requireManaged(t, sdk.Transfer(parent, runtime.NewAcquisition(func() error { return nil })))
		n, err := MaterializeContext(parent, r, func(ctx context.Context, root runtime.Value) (runtime.Value, error) {
			for i, fault := range []error{first, second} {
				requireManaged(t, sdk.WithPrivate(ctx, func(private context.Context) error {
					return sdk.Transfer(private, runtime.NewAcquisition(func() error { return fault }))
				}))
				if len(seen) != i+1 || seen[i] != fault || len(redirected) != 0 {
					t.Fatalf("late or redirected diagnostic: %v / %v", seen, redirected)
				}
			}

			return root, nil
		})

		return n, err
	}))
	out := mustRunResult(t, other, env)
	if out.Root() != runtime.Int(7) {
		t.Fatal("conversion lost the root")
	}
	requireManaged(t, other.Close())
	requireManaged(t, out.Close())
	requireManaged(t, r.Close())
	if len(redirected) != 0 || !slices.Equal(seen, []error{first, second}) {
		t.Fatalf("replayed or redirected diagnostics: %v / %v", seen, redirected)
	}
}
