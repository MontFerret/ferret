package xqualification

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type opaque struct{ r.List }
type delegate struct{ *backing }

func (d delegate) New(ctx context.Context) (r.List, error) {
	v, e := d.backing.New(context.WithoutCancel(ctx))
	return opaque{v}, e
}
func TestFinalRequest(t *testing.T) {
	for _, cancelLast := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelLast), func(t *testing.T) {
			root, end := sdk.Standalone(t.Context(), 3)
			prior := new(witness)
			_, e := sdk.Acquire(root, prior.open)
			ok(t, e)
			op, cancel := context.WithCancel(root)
			defer cancel()
			b := &backing{r.NewArrayWith(r.Int(1)), new(witness), new(witness), "cancel", func() {}}
			appends := 0
			b.cancel = func() {
				appends++
				if cancelLast {
					cancel()
				}
			}
			out, e := collections.Reverse(op, delegate{b})
			if appends != 1 || root.Err() != nil {
				t.Fatal(appends, root.Err())
			}
			b.scratch.check(t, 1, 1)
			prior.check(t, 1, 0)
			if cancelLast {
				want(t, e, context.Canceled)
				b.w.check(t, 1, 1)
				if out != r.None {
					t.Fatal("unpublished destination escaped")
				}
			} else {
				ok(t, e)
				b.w.check(t, 1, 0)
				v, e := out.(opaque).At(root, 0)
				ok(t, e)
				if v != r.Int(1) {
					t.Fatal(v)
				}
			}
			ok(t, end())
			b.w.check(t, 1, 1)
			b.scratch.check(t, 1, 1)
			prior.check(t, 1, 1)
		})
	}
}

type partial struct {
	*r.Array
	saved context.Context
	w     witness
}

func (p *partial) start(ctx context.Context, m sdk.Custody) error {
	p.saved = ctx
	_, _, e := sdk.AcquireGrant(ctx, m, p.w.open)
	if e != nil {
		return e
	}
	return injected
}
func (p *partial) New(ctx context.Context) (r.List, error) { return nil, p.start(ctx, sdk.Destination) }
func (p *partial) Iterate(ctx context.Context) (r.Iterator, error) {
	return nil, p.start(ctx, sdk.Private)
}
func TestInitError(t *testing.T) {
	for _, name := range []string{"New", "Iterate"} {
		t.Run(name, func(t *testing.T) {
			p := &partial{Array: r.NewArrayWith(r.Int(1))}
			root, end := sdk.Standalone(t.Context(), 1)
			var e error
			if name == "New" {
				_, e = collections.Reverse(root, p)
			} else {
				e = r.ForEach(root, p, func(context.Context, r.Value, r.Value) (r.Boolean, error) {
					t.Fatal("unexpected read")
					return false, nil
				})
			}
			want(t, e, injected)
			p.w.check(t, 1, 1)
			refused(t, p.saved, sdk.ErrExpiredAuthority)
			next := new(witness)
			_, e = sdk.Acquire(root, next.open)
			ok(t, e)
			ok(t, end())
			p.w.check(t, 1, 1)
			next.check(t, 1, 1)
		})
	}
}

// This producer receives the read request unchanged. The saved scope is
// used only for custody and the second admission barrier.
type delayed struct {
	saved context.Context
	w     witness
	start func(context.Context)
}

func (d *delayed) Next(ctx context.Context) (r.Value, r.Value, error) {
	_, e := sdk.AcquirePrivate(d.saved, ctx, func(actual context.Context) (*witness, func() error, error) {
		d.start(actual)
		return d.w.open(actual)
	})
	return r.Int(1), r.ZeroInt, e
}
func TestLazyRequest(t *testing.T) {
	root, end := sdk.Standalone(t.Context(), 2)
	owner, guard := lifetime.Open(root, false)
	other, dispose := sdk.Standalone(t.Context(), 2)
	d := &delayed{saved: owner, start: func(context.Context) { t.Fatal("unexpected open") }}
	_, _, e := d.Next(other)
	want(t, e, sdk.ErrInvalidGrant)
	ok(t, dispose())
	req, cancel := context.WithCancelCause(context.WithValue(root, key{}, 77))
	masked, h := lifetime.Open(req, false)
	cancel(injected)
	_, _, e = d.Next(context.WithoutCancel(masked))
	want(t, e, context.Canceled)
	ok(t, h.End())
	_, _, e = d.Next(masked)
	want(t, e, sdk.ErrExpiredAuthority)
	d.w.check(t, 0, 0)
	c, stop := context.WithTimeout(context.WithValue(root, key{}, 88), time.Minute)
	defer stop()
	request, finish := context.WithCancelCause(c)
	d.start = func(v context.Context) {
		a, yes := v.Deadline()
		b, _ := c.Deadline()
		if !yes || a != b || v.Value(key{}) != 88 || v.Done() != request.Done() {
			t.Fatal("wrong request")
		}
		finish(injected)
		want(t, context.Cause(v), injected)
	}
	_, _, e = d.Next(request)
	want(t, e, context.Canceled)
	d.w.check(t, 1, 1)
	d = &delayed{saved: owner, start: func(v context.Context) {
		if v.Value(key{}) != 88 {
			t.Fatal("lost value")
		}
	}}
	ok(t, sdk.Scope(c, func(borrow context.Context) error {
		_, _, e := d.Next(borrow)
		return e
	}))
	d.w.check(t, 1, 0)
	ok(t, guard.End())
	d.w.check(t, 1, 1)
	_, _, e = d.Next(root)
	want(t, e, sdk.ErrExpiredAuthority)
	ok(t, end())
	d.w.check(t, 1, 1)
}

func TestMixedAttempts(t *testing.T) {
	for _, first := range []string{"value", "context"} {
		for _, mode := range []string{"ok", "error", "panic"} {
			t.Run(first+"/"+mode, func(t *testing.T) {
				m, env := program(t, compiler.Full, "RETURN 1", 1)
				res, e := m.Run(t.Context(), env)
				ok(t, e)
				ok(t, m.Close())
				calls := 0
				action := func() error {
					calls++
					done := make(chan error, 1)
					go func() { done <- res.Close() }()
					want(t, <-done, sdk.ErrResourceBusy)
					want(t, res.Close(), sdk.ErrResourceBusy)
					if mode == "panic" {
						panic("boom")
					}
					if mode == "error" {
						return injected
					}
					return nil
				}
				attempt := func(kind string) error {
					if kind == "value" {
						_, e := vm.Materialize(res, func(r.Value) (vm.Materialized[int], error) { return vm.Materialized[int]{Value: 7}, action() })
						return e
					}
					_, e := vm.MaterializeContext(t.Context(), res, func(context.Context, r.Value) (int, error) { return 7, action() })
					return e
				}
				if mode == "panic" {
					caught(t, func() { _ = attempt(first) })
				} else if mode == "error" {
					want(t, attempt(first), injected)
				} else {
					ok(t, attempt(first))
				}
				second := "context"
				if first == second {
					second = "value"
				}
				want(t, attempt(second), r.ErrInvalidOperation)
				if calls != 1 {
					t.Fatal(calls)
				}
				ok(t, res.Close())
			})
		}
	}
}

type poison struct {
	r.Value
	w witness
}

func (s *poison) Iterate(ctx context.Context) (r.Iterator, error) {
	_, _, e := sdk.AcquireGrant(ctx, sdk.Private, func(c context.Context) (int, func() error, error) {
		_, fn, _ := s.w.open(c)
		return 1, func() error { return errors.Join(fn(), io.ErrClosedPipe) }, nil
	})
	return s, e
}
func (s *poison) Next(context.Context) (r.Value, r.Value, error) { return nil, nil, injected }
func TestCatchPreservesCleanup(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			s := &poison{Value: r.Int(0)}
			m, env := program(t, level, "RETURN (FOR x IN @src RETURN x)?", 2, vm.WithParam("src", s))
			res, e := m.Run(t.Context(), env)
			if res != nil {
				t.Fatal("cleanup suppressed")
			}
			want(t, e, io.ErrClosedPipe)
			want(t, e, injected)
			s.w.check(t, 1, 1)
			ok(t, m.Close())
		})
	}
}
func TestIndependentRootProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root, end := sdk.Standalone(context.Background(), 2)
		held, h := lifetime.Open(root, false)
		start, finish := make(chan struct{}), make(chan struct{})
		w, other := new(witness), new(witness)
		_, _, e := sdk.AcquireGrant(held, sdk.Private, func(c context.Context) (int, func() error, error) {
			_, fn, _ := w.open(c)
			return 1, func() error { close(start); <-finish; return fn() }, nil
		})
		ok(t, e)
		done := make(chan error, 1)
		go func() { done <- h.End() }()
		<-start
		_, e = sdk.Acquire(root, other.open)
		ok(t, e)
		w.check(t, 1, 0)
		other.check(t, 1, 0)
		close(finish)
		ok(t, <-done)
		w.check(t, 1, 1)
		other.check(t, 1, 0)
		ok(t, end())
		other.check(t, 1, 1)
	})
}

type lookupProbe struct {
	context.Context
	calls int
}

func (p *lookupProbe) Value(k any) any { p.calls++; return p.Context.Value(k) }

type plainWrapper struct{ *r.Array }

func TestBypass(t *testing.T) {
	// A zero-capacity owner makes accidental admission observable. A context
	// lookup also exposes unsuccessful attempts, even if an error was ignored.
	root := lifetime.Begin(context.Background(), lifetime.Policy{})
	defer root.End()
	a := r.NewArrayWith(r.Int(1))
	for _, item := range []struct {
		v      r.Iterable
		native bool
	}{
		{a, true}, {r.NewRange(1, 1), true}, {r.NewObjectWith(map[string]r.Value{"x": r.Int(1)}), true}, {plainWrapper{a}, false},
	} {
		c := &lookupProbe{Context: root}
		n := 0
		ok(t, r.ForEach(c, item.v, func(ctx context.Context, v, _ r.Value) (r.Boolean, error) {
			n++
			if (ctx == c) != item.native || v != r.Int(1) {
				t.Fatal("incorrect bypass")
			}
			return true, nil
		}))
		if (c.calls == 0) != item.native || n != 1 {
			t.Fatal(c.calls, n)
		}
	}
	for _, v := range []r.List{a, plainWrapper{a}} {
		c := &lookupProbe{Context: root}
		got, e := collections.Reverse(c, v)
		ok(t, e)
		if (c.calls == 0) != (v == a) || got == nil {
			t.Fatalf("%T lookups %d", v, c.calls)
		}
	}
	if used, peak, busy := root.Stats(); used+peak+busy != 0 {
		t.Fatal(used, peak, busy)
	}
}
func TestBorrowedForEachIter(t *testing.T) {
	c, end := sdk.Standalone(t.Context(), 1)
	s := fixture()
	ctx, guard := lifetime.Open(c, false)
	it, e := s.Iterate(ctx)
	ok(t, e)
	ok(t, r.ForEachIter(ctx, it, func(context.Context, r.Value, r.Value) (r.Boolean, error) { return false, nil }))
	s.w.check(t, 1, 0)
	ok(t, guard.End())
	s.w.check(t, 1, 1)
	ok(t, end())
	s.w.check(t, 1, 1)
}

func TestResultProtectedDuringConversion(t *testing.T) {
	var grant sdk.Grant
	w := new(witness)
	m, env := program(t, compiler.Full, "RETURN OPENX()", 1, vm.WithFunction("OPENX", func(c context.Context, _ ...r.Value) (r.Value, error) {
		_, g, e := sdk.AcquireGrant(c, sdk.Published, w.open)
		grant = g
		return &view{r.Int(1), w}, e
	}))
	res, e := m.Run(t.Context(), env)
	ok(t, e)
	_, e = vm.MaterializeContext(t.Context(), res, func(ctx context.Context, v r.Value) (int, error) {
		want(t, grant.Release(ctx), sdk.ErrInvalidGrant)
		if !v.(*view).use() {
			t.Fatal("invalidated handoff")
		}
		return 1, nil
	})
	ok(t, e)
	ok(t, res.Close())
	w.check(t, 1, 1)
	ok(t, m.Close())
}

func TestNestedResume(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			outer := fixture()
			outer.extra = 1
			var previous *source
			calls := 0
			m, env := program(t, level, "RETURN (FOR y IN @outer LET a = (FOR x IN INNERX(y) RETURN FAILX(x))? RETURN CHECKX(a))", 2,
				vm.WithParam("outer", outer),
				vm.WithFunction("INNERX", func(context.Context, ...r.Value) (r.Value, error) { previous = fixture(); return previous, nil }),
				vm.WithFunction("FAILX", func(context.Context, ...r.Value) (r.Value, error) { return nil, injected }),
				vm.WithFunction("CHECKX", func(c context.Context, a ...r.Value) (r.Value, error) {
					calls++
					previous.w.check(t, 1, 1)
					outer.w.check(t, 1, 0)
					return a[0].(r.List).Length(c)
				}))
			res, e := m.Run(t.Context(), env)
			ok(t, e)
			if calls != 2 || outer.reads != 2 {
				t.Fatal(calls, outer.reads)
			}
			outer.w.check(t, 1, 1)
			ok(t, res.Close())
			ok(t, m.Close())
		})
	}
}

// A result owns new publications from the first conversion callback even
// when the VM handed off an unused budget and no account was allocated yet.
func TestFirstConversionPublication(t *testing.T) {
	for _, transfer := range []bool{false, true} {
		t.Run(fmt.Sprintf("transfer=%t", transfer), func(t *testing.T) {
			m, env := program(t, compiler.Full, "RETURN 1", 1)
			defer m.Close()
			res, e := m.Run(t.Context(), env)
			ok(t, e)
			defer res.Close()
			w := new(witness)
			_, e = vm.MaterializeContext(t.Context(), res, func(ctx context.Context, _ r.Value) (int, error) {
				var g sdk.Grant
				if transfer {
					_, release, err := w.open(ctx)
					ok(t, err)
					g = sdk.NewGrant(release)
					ok(t, sdk.Transfer(ctx, g))
				} else {
					_, grant, err := sdk.AcquireGrant(ctx, sdk.Published, w.open)
					ok(t, err)
					g = grant
				}
				issuer := g
				want(t, issuer.Release(ctx), sdk.ErrInvalidGrant)
				w.check(t, 1, 0)
				return 1, nil
			})
			ok(t, e)
			w.check(t, 1, 0)
			ok(t, res.Close())
			w.check(t, 1, 1)
		})
	}
}

func TestTerminalBeforeCompletion(t *testing.T) {
	root, end := sdk.Standalone(t.Context(), 2)
	b := &backing{r.NewArrayWith(r.Int(1)), new(witness), new(witness), "cancel", func() { ok(t, end()) }}
	out, e := collections.Reverse(root, delegate{b})
	b.w.check(t, 1, 1)
	b.scratch.check(t, 1, 1)
	want(t, e, sdk.ErrExpiredAuthority)
	if out != r.None {
		t.Fatal("returned a drained destination")
	}
}
