package lab

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestLengthAndIndependentResults(t *testing.T) {
	for _, first := range []int{0, 1} {
		b := new(backend)
		m := machine(t, "RETURN LENGTH(@source)")
		var raw [2]*vm.Result
		var results [2]*Result
		var providers [2]*lengthSource
		for i := range 2 {
			s := &lengthSource{Value: runtime.Int(1), shared: b}
			providers[i] = s
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithParam("source", s)})
			must(t, err)
			results[i], err = Run(t.Context(), 2, nil, func(ctx context.Context) error {
				if i == 1 {
					refused(t, providers[0].saved, ErrExpired)
				}

				var runErr error
				raw[i], runErr = m.Run(ctx, env)

				return runErr
			})
			must(t, err)
			if raw[i].Root() != runtime.Int(7) || s.lease.closed || s.saved == nil {
				t.Fatal("LENGTH")
			}
		}

		if b.refs != 2 || b.starts != 1 {
			t.Fatal(b)
		}

		for step, i := range []int{first, 1 - first} {
			if b.refs != 2-step || providers[i].lease.closed || b.ends != 0 {
				t.Fatal("lease invalidated")
			}

			p := new(provider)
			var saved context.Context
			// Released Materializer has no ctx parameter. The caller captures
			// the conversion context in this synchronous adapter.
			err := results[i].Convert(t.Context(), func(ctx context.Context) error {
				saved = ctx
				expect(t, results[i].Close(), ErrBusy)
				_, err := vm.Materialize(raw[i], func(value runtime.Value) (vm.Materialized[int], error) {
					if value != runtime.Int(7) {
						t.Fatal("root")
					}

					prefix, err := encoding.EncodeBytes(ctx, encoder{provider: p}, value)
					if string(prefix) != "prefix" {
						t.Fatal(string(prefix))
					}

					refused(t, ctx, ErrFull)

					return vm.Materialized[int]{}, err
				})

				return err
			})
			expect(t, err, errWork)
			refused(t, saved, ErrExpired)
			expect(t, results[i].Convert(t.Context(), noWork), ErrExpired)
			if len(p.views) != 1 || p.views[0].closed {
				t.Fatal("lost publication")
			}

			must(t, raw[i].Close())
			must(t, results[i].Close())
			must(t, results[i].Close())
			if !providers[i].lease.closed || !p.views[0].closed {
				t.Fatal("release")
			}
		}

		if b.refs != 0 || b.ends != 1 {
			t.Fatal(b)
		}
	}
}

func TestFirstOpenInConversion(t *testing.T) {
	a, err := Run(t.Context(), 1, nil, noWork)
	must(t, err)
	b, err := Run(t.Context(), 1, nil, func(ctx context.Context) error { _, err := Acquire(ctx, fresh); return err })
	must(t, err)
	p := new(provider)
	panics(t, func() {
		_ = a.Convert(t.Context(), func(ctx context.Context) error {
			_, err := encoding.EncodeBytes(ctx, encoder{provider: p, crash: true}, runtime.None)

			return err
		})
	})
	expect(t, a.Convert(t.Context(), noWork), ErrExpired)
	if p.views[0].closed {
		t.Fatal("lost")
	}

	must(t, b.Close())
	if p.views[0].closed {
		t.Fatal("foreign close")
	}

	must(t, a.Close())
	if !p.views[0].closed {
		t.Fatal("not disposed")
	}
}
