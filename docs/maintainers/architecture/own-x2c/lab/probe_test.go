package lab

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestRealCount(t *testing.T) {
	for _, loan := range []bool{false, true} {
		s := &traversal{loan: loan}
		s.cursor = &cursor{parent: s}
		out, err := Run(t.Context(), 1, nil, func(ctx context.Context) error {
			return WithScope(ctx, func(op context.Context) error {
				v, err := collections.Count(op, scanView{s})
				must(t, err)
				if v != runtime.Int(2) || s.cursor.closed != 0 {
					t.Fatal(v, s.cursor.closed)
				}

				return nil
			})
		})
		must(t, err)
		if loan && s.cursor.closed != 0 || !loan && s.cursor.closed != 1 {
			t.Fatal("bad release")
		}

		must(t, out.Close())
	}
}

func TestOrdinaryTrace(t *testing.T) {
	funcs := library(t)
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctions(funcs)})
	must(t, err)
	m := machine(t, "RETURN PICK(PICK(1))")
	f, _ := funcs.A1().Get("pick")
	out, err := Run(t.Context(), 1, nil, func(ctx context.Context) error {
		w := &watcher{Context: ctx}
		for range 128 {
			_, err := native(w, f)
			must(t, err)
			_, err = method(w, benchGetter{})
			must(t, err)
		}

		if w.lookups+w.done+w.errs != 0 {
			t.Fatal(w)
		}

		raw, err := m.Run(w, env)
		must(t, err)
		must(t, raw.Close())
		t.Logf("VM Done=%d Err=%d", w.done, w.errs)
		before := w.errs
		_, err = collections.Reverse(w, runtime.NewArrayWith(runtime.Int(1)))
		must(t, err)
		if w.errs != before+1 || w.lookups != 0 {
			t.Fatal(w)
		}

		_, err = Acquire(w, fresh)
		if w.lookups != 1 {
			t.Fatal("missed positive control")
		}

		return err
	})
	must(t, err)
	must(t, out.Close())
}

func TestBuildDetachment(t *testing.T) {
	var saved context.Context
	out, err := Run(t.Context(), 2, nil, func(ctx context.Context) error {
		_, err := Stage(ctx, fresh)
		expect(t, err, ErrInvalid)

		return Build(ctx, func(op context.Context) error {
			saved = op
			_, _, err := Private(op, fresh)
			must(t, err)
			_, err = Stage(op, fresh)

			return err
		})
	})
	must(t, err)
	if out.book.used != 1 || saved.Value(buildKey{}).(*destination).grant.Load() != detachedDestination {
		t.Fatal("stale construction")
	}

	refused(t, saved, ErrExpired)
	must(t, out.Close())
}

func TestScopedIdentityAndRevocation(t *testing.T) {
	out, err := Run(t.Context(), 1, nil, func(ctx context.Context) error {
		var old context.Context
		must(t, WithScope(ctx, func(child context.Context) error {
			old = child
			if ctx == child || child.Done() != ctx.Done() {
				t.Fatal("identity or cancellation")
			}

			_, _, err := Private(child, fresh)

			return err
		}))

		return WithScope(ctx, func(next context.Context) error {
			refused(t, context.WithoutCancel(old), ErrExpired)
			_, _, err := Private(next, fresh)

			return err
		})
	})
	must(t, err)
	must(t, out.Close())
}

func TestEarlyAndTerminalFaults(t *testing.T) {
	var order []int
	out, err := Run(t.Context(), 2, nil, func(ctx context.Context) error {
		must(t, WithScope(ctx, func(op context.Context) error {
			_, g, err := Private(op, fresh)
			must(t, err)

			return Settle(op, g)
		}))
		for i := range 2 {
			_, err := Acquire(ctx, func(context.Context) (int, func() error, error) {
				return i, func() error {
					order = append(order, i)
					refused(t, ctx, ErrExpired)
					if i == 1 {
						panic(errCleanup)
					}

					return errWork
				}, nil
			})
			must(t, err)
		}

		return nil
	})
	must(t, err)
	err = out.Close()
	if !errors.Is(err, errCleanup) || !errors.Is(err, errWork) || len(order) != 2 || order[0] != 1 || order[1] != 0 {
		t.Fatal(order, err)
	}

	must(t, out.Close())
}
