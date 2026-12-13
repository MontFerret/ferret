package xqualification

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/engine"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	src "github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func program(t *testing.T, level compiler.OptimizationLevel, q string, n int, opts ...vm.EnvironmentOption) (*vm.VM, *vm.Environment) {
	t.Helper()
	c, e := compiler.New(compiler.WithOptimizationLevel(level))
	ok(t, e)
	p, e := c.Compile(t.Context(), src.NewAnonymous(q))
	ok(t, e)
	m, e := vm.NewWith(p, vm.WithResourceLimit(n))
	ok(t, e)
	env, e := vm.NewEnvironment(opts)
	ok(t, e)
	return m, env
}

func TestCX01CX02SameRunAndReuse(t *testing.T) {
	var old context.Context
	w := new(witness)
	m, env := program(t, compiler.Full, "LET a = FIRSTX() RETURN NEXTX(a)", 1,
		vm.WithFunction("FIRSTX", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
			if old != nil {
				refused(t, old, sdk.ErrExpiredAuthority)
			}
			old = ctx
			return r.Int(7), nil
		}),
		vm.WithFunction("NEXTX", func(ctx context.Context, args ...r.Value) (r.Value, error) {
			_, e := sdk.Acquire(old, w.open)
			refused(t, ctx, sdk.ErrResourceLimit)
			return args[0], e
		}))
	a, e := m.Run(t.Context(), env)
	ok(t, e)
	stale := old
	w.check(t, 1, 0)
	// Keep the first live across an acquisition-free run of the same machine.
	env2, e := vm.NewEnvironment([]vm.EnvironmentOption{
		vm.WithFunction("FIRSTX", func(context.Context, ...r.Value) (r.Value, error) {
			refused(t, stale, sdk.ErrExpiredAuthority)
			return r.Int(1), nil
		}),
		vm.WithFunction("NEXTX", func(ctx context.Context, args ...r.Value) (r.Value, error) { return args[0], nil })})
	ok(t, e)
	b, e := m.Run(t.Context(), env2)
	ok(t, e)
	if a.Root() != r.Int(7) || b.Root() != r.Int(1) {
		t.Fatal(a.Root(), b.Root())
	}
	ok(t, m.Close())
	ok(t, b.Close())
	w.check(t, 1, 0)
	ok(t, a.Close())
	w.check(t, 1, 1)
}

func TestCX08Leases(t *testing.T) {
	for _, first := range []int{0, 1} {
		var outstanding, closed int
		m, env := program(t, compiler.Full, "RETURN LEASEX()", 1, vm.WithFunction("LEASEX", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
			// Two independent duties share a backend. The returned aliases are closable.
			return sdk.Acquire(ctx, func(c context.Context) (*view, func() error, error) {
				w := new(witness)
				_, release, _ := w.open(c)
				outstanding++
				return &view{r.Int(1), w}, func() error {
					outstanding--
					if outstanding == 0 {
						closed++
					}
					return release()
				}, nil
			})
		}))
		var results [2]*vm.Result
		var leases [2]*view
		for i := range results {
			result, e := m.Run(t.Context(), env)
			ok(t, e)
			results[i] = result
			leases[i] = result.Root().(*view)
		}
		ok(t, m.Close())
		ok(t, results[first].Close())
		ok(t, results[first].Close())
		if leases[first].use() || !leases[1-first].use() || outstanding != 1 || closed != 0 {
			t.Fatal("wrong owner")
		}
		ok(t, results[1-first].Close())
		if outstanding != 0 || closed != 1 {
			t.Fatal("backend leak")
		}
		for _, v := range leases {
			v.w.check(t, 1, 1)
		}
	}
}

func TestCX09Conversion(t *testing.T) {
	for _, mode := range []string{"first", "error", "panic", "canceled", "transfer"} {
		t.Run(mode, func(t *testing.T) {
			m, env := program(t, compiler.Full, "RETURN 7", 1)
			res, e := m.Run(t.Context(), env)
			ok(t, e)
			other, e := m.Run(t.Context(), env)
			ok(t, e)
			ok(t, m.Close())
			w, refusal := new(witness), new(witness)
			offer := sdk.NewGrant(refusal.close)
			if mode == "transfer" {
				ok(t, vm.TransferToResult(t.Context(), res, sdk.NewGrant(w.close)))
			}
			var expired context.Context
			c, cancel := context.WithCancel(t.Context())
			defer cancel()
			run := func() {
				result, err := vm.MaterializeContext(c, res, func(ctx context.Context, v r.Value) (int, error) {
					expired = ctx
					if v != r.Int(7) {
						t.Fatal(v)
					}
					want(t, res.Close(), sdk.ErrResourceBusy)
					if mode != "transfer" {
						_, e := sdk.Acquire(ctx, w.open)
						ok(t, e)
					}
					refused(t, ctx, sdk.ErrResourceLimit)
					want(t, sdk.Transfer(ctx, offer), sdk.ErrResourceLimit)
					if mode == "panic" {
						panic("boom")
					}
					if mode == "error" {
						return 1, injected
					}
					if mode == "canceled" {
						cancel()
						refused(t, context.WithoutCancel(ctx), context.Canceled)
						return 1, ctx.Err()
					}
					return 7, nil
				})
				switch mode {
				case "error":
					want(t, err, injected)
				case "canceled":
					want(t, err, context.Canceled)
				default:
					ok(t, err)
					if result != 7 {
						t.Fatal(result)
					}
				}
			}
			if mode == "panic" {
				caught(t, run)
			} else {
				run()
			}
			refused(t, expired, sdk.ErrExpiredAuthority)
			_, err := vm.Materialize(res, func(r.Value) (vm.Materialized[int], error) {
				t.Fatal("second conversion")
				return vm.Materialized[int]{}, nil
			})
			want(t, err, r.ErrInvalidOperation)
			ok(t, other.Close())
			if w.closes.Load() != 0 {
				t.Fatal("premature close")
			}
			ok(t, res.Close())
			ok(t, res.Close())
			if w.closes.Load() != 1 {
				t.Fatal("lost duty")
			}
			want(t, vm.TransferToResult(t.Context(), res, offer), sdk.ErrExpiredAuthority)
			refusal.check(t, 0, 0)
			ok(t, offer.Release(t.Context()))
			refusal.check(t, 0, 1)
		})
	}
}

func TestResultConversionBarrier(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, env := program(t, compiler.Full, "RETURN 1", 2)
		res, e := m.Run(t.Context(), env)
		ok(t, e)
		ok(t, m.Close())
		w := new(witness)
		ok(t, vm.TransferToResult(t.Context(), res, sdk.NewGrant(w.close)))
		start, allow, finish, done := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
		worker := make(chan error, 1)
		go func() {
			_, err := vm.MaterializeContext(context.Background(), res, func(ctx context.Context, v r.Value) (int, error) {
				go func() {
					_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
						close(start)
						<-allow
						return 2, func() error {
							<-finish
							if w.closes.Load() != 0 {
								t.Error("parent closed")
							}
							return nil
						}, nil
					})
					worker <- err
				}()
				<-start
				return 1, injected
			})
			if !errors.Is(err, injected) {
				t.Error(err)
			}
			if err = res.Close(); err != nil {
				t.Error(err)
			}
			close(done)
		}()
		synctest.Wait()
		close(allow)
		synctest.Wait()
		w.check(t, 0, 0)
		select {
		case <-done:
			t.Fatal("escaped")
		default:
		}
		close(finish)
		<-done
		want(t, <-worker, sdk.ErrExpiredAuthority)
		w.check(t, 0, 1)
	})
}

func TestVMGuardClock(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		for _, mode := range []string{"normal", "limit", "borrowed", "lazy", "caught", "nested", "failure", "cancel", "panic"} {
			t.Run(level.String()+"/"+mode, func(t *testing.T) {
				s, outer := fixture(), fixture()
				s.self = mode == "borrowed"
				s.loan = s.self
				s.lazy = mode == "lazy"
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				query := "RETURN (FOR x IN @src RETURN STEPX(x))"
				if mode == "limit" {
					s.extra = 7
					query = "LET a = (FOR x IN @src LIMIT 1 RETURN STEPX(x)) RETURN CHECKX(a)"
				}
				if mode == "caught" || mode == "nested" {
					query = "LET a = (FOR x IN @src LIMIT 1 RETURN STEPX(x))? RETURN CHECKX(a)"
					if mode == "nested" {
						query = "RETURN (FOR y IN @outer " + query + ")"
					}
				}
				seen, calls := false, 0
				m, env := program(t, level, query, 3, vm.WithParam("src", s), vm.WithParam("outer", outer),
					vm.WithFunction("STEPX", func(ctx context.Context, a ...r.Value) (r.Value, error) {
						calls++
						if s.w.closes.Load() != 0 {
							t.Fatal("closed during body")
						}
						switch mode {
						case "caught", "nested", "failure":
							return nil, injected
						case "cancel":
							cancel()
						case "panic":
							panic("boom")
						}
						return a[0], nil
					}), vm.WithFunction("CHECKX", func(ctx context.Context, a ...r.Value) (r.Value, error) {
						seen = true
						s.w.check(t, 1, 1)
						if mode == "nested" {
							outer.w.check(t, 1, 0)
						}
						return a[0].(r.List).Length(ctx)
					}))
				res, e := m.Run(ctx, env)
				if mode == "panic" || mode == "failure" || mode == "cancel" {
					if e == nil || res != nil {
						t.Fatal("expected failure")
					}
					if mode == "cancel" {
						want(t, e, context.Canceled)
					}
				} else {
					ok(t, e)
					if mode == "limit" && (!seen || s.reads < 1 || s.reads > 2 || res.Root() != r.Int(1)) {
						t.Fatal("LIMIT boundary", seen, s.reads, res.Root())
					}
					if mode == "caught" && res.Root() != r.ZeroInt {
						t.Fatal(res.Root())
					}
					if mode == "nested" || mode == "caught" {
						if !seen {
							t.Fatal("continuation absent")
						}
					}
				}
				if calls != 1 {
					t.Fatal("body calls", calls)
				}
				if mode == "nested" {
					outer.w.check(t, 1, 1)
				}
				n := int32(1)
				if s.loan {
					n = 0
				}
				s.w.check(t, n, n)
				refused(t, s.scope, sdk.ErrExpiredAuthority)
				if res != nil {
					ok(t, res.Close())
				}
				ok(t, m.Close())
				s.w.check(t, n, n)
			})
		}
	}
}

func TestPublicEngine(t *testing.T) {
	s := fixture()
	s.lazy = true
	w := new(witness)
	eng, e := engine.New(engine.WithFunctionsRegistrar(func(ns r.Namespace) {
		ns.Function().A0().Add("OPENX", func(c context.Context) (r.Value, error) {
			_, err := sdk.Acquire(c, w.open)
			return s, err
		})
	}))
	ok(t, e)
	p, e := eng.Compile(t.Context(), src.NewAnonymous("RETURN OPENX()"))
	ok(t, e)
	session, e := p.NewSession(t.Context())
	ok(t, e)
	out, e := session.Run(t.Context())
	ok(t, e)
	v, e := out.Collect(t.Context())
	ok(t, e)
	if string(v.Data) != "[7]" {
		t.Fatal(string(v.Data))
	}
	w.check(t, 1, 1)
	s.w.check(t, 1, 1)
	ok(t, out.Close())
	ok(t, session.Close())
	ok(t, p.Close())
	ok(t, eng.Close())
}
