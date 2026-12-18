package cleanup

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Use the isolated SDK owner for two attempts. Only a loan crosses the
// legacy VM. Explicitly attach the test owner after success to exercise
// result disposal without pretending production dispatch issued authority.
func TestHostToRaw(t *testing.T) {
	const query = "LET x = STEPK() ON ERROR RETRY 1 RETURN [x, @loan, @wrapped]"
	m := machine(t, compiler.Full, query)
	owner := sdktest.NewManagedScope(t, 2)
	loan := newFile(nil)
	wrapped := &struct{ runtime.Value }{loan}
	faults := []error{errors.New("first"), errors.New("second")}
	var published []*file
	var order []int
	var old runtime.CallContext
	var view runtime.Value
	open := func() (*file, error) {
		if len(published) == 2 {
			t.Fatal("unexpected factory start")
		}

		index := len(published)
		f := newFile(faults[index])
		f.onClose = func() { order = append(order, index+1) }
		published = append(published, f)

		return f, nil
	}
	step := func(parent runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
		return owner.Invoke(parent, func(c runtime.CallContext) (runtime.Value, error) {
			if old != nil {
				if _, err := sdk.AcquireHost(old, open); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
					t.Fatalf("stale invocation admitted during retry: %v", err)
				}
			}

			h, err := sdk.AcquireHost(c, open)
			check(t, err)
			if old == nil {
				old = c

				return runtime.None, errors.New("retry after publication")
			}

			if _, err := sdk.AcquireHost(c, open); !errors.Is(err, runtime.ErrAcquisitionLimit) {
				t.Fatalf("expected refusal at two live duties: %v", err)
			}

			view = &struct{ runtime.Value }{h.Target()}

			return view, nil
		})
	}

	env := environment(t, vm.WithFunction("STEPK", step), vm.WithParam("loan", loan), vm.WithParam("wrapped", wrapped))
	res, err := m.Run(t.Context(), env)
	check(t, err)
	res.AdoptCloser(owner)
	check(t, m.Close())

	for i, expected := range []runtime.Value{view, loan, wrapped} {
		got, err := res.Root().(runtime.List).At(t.Context(), runtime.Int(i))
		check(t, err)
		if got != expected {
			t.Fatalf("lost identity at %d", i)
		}
	}

	if len(published) != 2 || string(published[0].body) != "live" || string(published[1].body) != "live" {
		t.Fatal("lost a publication before result disposal")
	}

	assertOrder(t, res.Close(), faults[1], faults[0])
	check(t, res.Close())
	if !slices.Equal(order, []int{2, 1}) {
		t.Fatalf("physical release order=%v", order)
	}

	if string(loan.body) != "live" || loan.attempts != 0 {
		t.Fatal("lost caller loan")
	}

	for _, f := range published {
		if f.attempts != 1 || len(f.body) != 0 {
			t.Fatal("wrong disposition")
		}
	}

	t.Logf("starts=%d disposal=%v attempts=%d,%d loanAttempts=%d", len(published), order,
		published[1].attempts, published[0].attempts, loan.attempts)
}

// Complete the P refusal observation in X2j on both output channels.
func TestNativeRefusal(t *testing.T) {
	for _, method := range []string{"Collect", "Consume"} {
		t.Run(method, func(t *testing.T) {
			ctx := t.Context()
			loan := newFile(nil)
			var calls, starts, deliveries int
			var refusal error
			eng, err := ferret.New(ferret.WithRuntimeParam("loan", loan), ferret.WithFunctionsRegistrar(func(ns runtime.Namespace) {
				ns.Function().A1().Add("MIXJ", func(c runtime.CallContext, v runtime.Value) (runtime.Value, error) {
					calls++
					if v != loan {
						t.Fatal("wrong loan")
					}

					_, refusal = sdk.AcquireHost(c, func() (*file, error) {
						starts++

						return newFile(nil), nil
					})

					return runtime.None, refusal
				})
			}))
			check(t, err)
			t.Cleanup(func() { check(t, eng.Close()) })
			plan, err := eng.Compile(ctx, source.NewAnonymous("RETURN MIXJ(@loan)"))
			check(t, err)
			t.Cleanup(func() { check(t, plan.Close()) })
			session, err := plan.NewSession(ctx)
			check(t, err)
			t.Cleanup(func() { check(t, session.Close()) })

			out, err := session.Run(ctx)
			check(t, err)
			if out == nil || calls != 1 || starts != 0 || !errors.Is(refusal, runtime.ErrOwnershipUnavailable) {
				t.Fatalf("output=%v calls=%d starts=%d refusal=%v", out, calls, starts, refusal)
			}

			if method == "Collect" {
				content, collected := out.Collect(ctx)
				if content != nil {
					t.Fatal("content on refused open")
				}

				err = collected
			} else {
				err = out.Consume(ctx, func(context.Context, []byte) error {
					deliveries++

					return nil
				})
			}

			check(t, out.Close())
			check(t, out.Close())
			check(t, session.Close())
			check(t, plan.Close())
			check(t, eng.Close())
			if !errors.Is(err, refusal) || deliveries != 0 || loan.attempts != 0 || string(loan.body) != "live" {
				t.Fatalf("output error=%v deliveries=%d loan=%v", err, deliveries, loan)
			}

			t.Logf("calls=%d starts=%d runErr=nil outputErr=unavailable closeErr=nil loanAttempts=%d", calls, starts, loan.attempts)
		})
	}
}

// The legacy void adoptions take effect immediately. Returned extras commit
// only after a successful conversion, even if the converter did real work.
func TestResultCustody(t *testing.T) {
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "failure"
		}

		t.Run(name, func(t *testing.T) {
			work, release := errors.New("convert"), errors.New("release")
			loan, accepted, extra := newFile(nil), newFile(release), newFile(nil)
			m := machine(t, compiler.Full, "RETURN [@loan, @loan]")
			res, err := m.Run(t.Context(), environment(t, vm.WithParam("loan", loan)))
			check(t, err)
			check(t, m.Close())
			res.AdoptValue(accepted)
			res.AdoptCloser(accepted)

			conversions := 0
			convert := func(root runtime.Value) (vm.Materialized[int], error) {
				conversions++
				for i := range 2 {
					item, err := root.(runtime.List).At(t.Context(), runtime.Int(i))
					check(t, err)
					if item != loan || string(loan.body) != "live" {
						t.Fatal("loan unreadable")
					}
				}

				data := vm.Materialized[int]{Value: 7, Closers: []io.Closer{extra}}
				if fail {
					return data, work
				}

				return data, nil
			}

			value, err := vm.Materialize(res, convert)
			if (fail && (value != 0 || err != work)) || (!fail && (value != 7 || err != nil)) {
				t.Fatalf("conversion=%d err=%v", value, err)
			}

			_, again := vm.Materialize(res, convert)
			if !errors.Is(again, runtime.ErrInvalidOperation) || conversions != 1 ||
				string(accepted.body) != "live" || string(extra.body) != "live" {
				t.Fatal("second conversion or early disposal")
			}

			assertOrder(t, res.Close(), release)
			check(t, res.Close())
			if res.Root() != runtime.None || accepted.attempts != 1 || len(accepted.body) != 0 ||
				loan.attempts != 0 || string(loan.body) != "live" {
				t.Fatal("wrong handoff, double close or lost loan")
			}

			t.Logf("value=%d conversionFault=%t accepted=%d extraByResult=%d loan=%d", value, fail, accepted.attempts, extra.attempts, loan.attempts)
			if fail {
				if extra.attempts != 0 || string(extra.body) != "live" {
					t.Fatal("failed conversion took an unaccepted extra")
				}

				check(t, extra.Close())
			}

			if extra.attempts != 1 || len(extra.body) != 0 {
				t.Fatal("extra lost or released twice")
			}
		})
	}
}
