package lifetime

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func hold(t *testing.T, ctx context.Context, w *physical) Grant {
	t.Helper()
	_, g, e := Acquire(ctx, Private, w.open)
	if e != nil {
		t.Fatal(e)
	}
	return g
}

// A scope settles its own private record early, exactly once. Neither the
// root nor a sibling scope can claim it.
func TestScopeEarlyRelease(t *testing.T) {
	r := Begin(context.Background(), Policy{Limit: 1})
	c, s := Open(r, false)
	other, o := Open(r, false)
	w := new(physical)
	g := hold(t, c, w)
	for name, foreign := range map[string]context.Context{"root": r, "sibling": other} {
		if e := g.Release(foreign); e != ErrClaim {
			t.Fatal(name, e)
		}
	}
	w.want(t, 1, 0)
	if e := g.Release(c); e != nil {
		t.Fatal(e)
	}
	w.want(t, 1, 1)
	if used, peak, busy := r.Stats(); used != 0 || peak != 1 || busy != 0 {
		t.Fatal(used, peak, busy)
	}
	if e := g.Release(c); e != ErrClaim {
		t.Fatal("second release", e)
	}
	// The limit is one, so this succeeds only because the budget was freed.
	again := new(physical)
	hold(t, c, again)
	if s.End() != nil || o.End() != nil {
		t.Fatal("end")
	}
	w.want(t, 1, 1)
	again.want(t, 1, 1)
	if e := g.Release(c); e != ErrExpired {
		t.Fatal("release through an ended scope", e)
	}
	if p, e := r.Detach(); e != nil || p.Count() != 0 || p.Close() != nil {
		t.Fatal(p, e)
	}
}

// Sibling scopes unlink from the head, the middle and the tail of the
// root's list. Each end releases only its own record. The root terminal
// drains whatever is still linked.
func TestSiblingUnlink(t *testing.T) {
	for _, order := range [][]int{{1, 2, 0}, {0, 1, 2}, {2, 1, 0}, {1, 0, 2}, {1}, {0}, {2}, {}} {
		r := Begin(context.Background(), Policy{Limit: 3})
		var scopes [3]*Boundary
		var ws [3]*physical
		for i := range scopes {
			c, s := Open(r, false)
			scopes[i], ws[i] = s, new(physical)
			hold(t, c, ws[i])
		}
		ended := map[int]bool{}
		for _, i := range order {
			if e := scopes[i].End(); e != nil {
				t.Fatal(order, e)
			}
			ended[i] = true
			for j, w := range ws {
				var released int32
				if ended[j] {
					released = 1
				}
				w.want(t, 1, released)
			}
			if used, _, _ := r.Stats(); used != 3-len(ended) {
				t.Fatal(order, used)
			}
		}
		p, e := r.Detach()
		if e != nil || p.Limit != 3 || p.Count() != 0 || p.Close() != nil {
			t.Fatal(order, p, e)
		}
		for i, w := range ws {
			w.want(t, 1, 1)
			if e := scopes[i].End(); e != nil {
				t.Fatal("repeated end", e)
			}
		}
	}
}

// A second root terminal that arrives while the first is draining a
// private scope waits for that drain and takes nothing.
func TestRootTerminalsShareOneDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := Begin(context.Background(), Policy{Limit: 2})
		c, _ := Open(r, false)
		entered, finish := make(chan struct{}), make(chan struct{})
		var releases atomic.Int32
		if _, _, e := Acquire(c, Private, func(context.Context) (int, func() error, error) {
			return 1, func() error { releases.Add(1); close(entered); <-finish; return nil }, nil
		}); e != nil {
			t.Fatal(e)
		}
		type out struct {
			p Policy
			e error
		}
		first, second := make(chan out, 1), make(chan out, 1)
		go func() { p, e := r.Detach(); first <- out{p, e} }()
		<-entered
		go func() { p, e := r.Detach(); second <- out{p, e} }()
		synctest.Wait()
		select {
		case <-first:
			t.Fatal("custodian returned before the private release")
		case <-second:
			t.Fatal("competing terminal returned during the private drain")
		default:
		}
		close(finish)
		a, b := <-first, <-second
		if a.e != nil || b.e != nil || a.p.Limit != 2 || a.p.Count() != 0 || b.p != (Policy{}) || releases.Load() != 1 {
			t.Fatal(a, b, releases.Load())
		}
	})
}

// The first admission of a root may come from a scope, eagerly or through
// a lazy read. It meets the root seal exactly as a root acquisition does.
func TestScopeFirstAdmission(t *testing.T) {
	for _, lazy := range []bool{false, true} {
		acquire := func(saved, read context.Context, open func(context.Context) (int, func() error, error)) error {
			if lazy {
				_, e := AcquirePrivate(saved, read, open)
				return e
			}
			_, _, e := Acquire(saved, Private, open)
			return e
		}
		for name, terminal := range terminals {
			// The seal wins against a request parked before reservation.
			r := Begin(context.Background(), Policy{Limit: 3})
			c, s := Open(r, false)
			read, rs := Open(c, false)
			p := parked{c, make(chan struct{}), make(chan struct{})}
			w := new(physical)
			done := make(chan error, 1)
			go func() { done <- acquire(p, read, w.open) }()
			<-p.start
			out, err := terminal(r)
			if err != nil || out.book != nil || name != "end" && out.Limit != 3 {
				t.Fatal(name, lazy, out, err)
			}
			close(p.allow)
			if e := <-done; e != ErrExpired {
				t.Fatal(name, lazy, e)
			}
			w.want(t, 0, 0)
			if used, peak, busy := r.Stats(); used != 0 || peak != 0 || busy != 0 {
				t.Fatal("late admission reached the ledger", used, peak, busy)
			}
			if s.End() != nil || rs.End() != nil {
				t.Fatal("unused scopes")
			}

			// Admission wins. The root terminal joins the scope's factory.
			synctest.Test(t, func(t *testing.T) {
				r := Begin(context.Background(), Policy{Limit: 3})
				c, _ := Open(r, false)
				read, _ := Open(c, false)
				w := new(physical)
				started, resume := make(chan struct{}), make(chan struct{})
				done, ended := make(chan error, 1), make(chan error, 1)
				var out Policy
				go func() {
					done <- acquire(c, read, func(ctx context.Context) (int, func() error, error) {
						v, release, _ := w.open(ctx)
						close(started)
						<-resume
						return v, release, nil
					})
				}()
				<-started
				go func() {
					p, e := terminal(r)
					out = p
					ended <- e
				}()
				synctest.Wait()
				select {
				case <-ended:
					t.Fatal("terminal returned before the admitted factory")
				default:
				}
				if used, _, busy := r.Stats(); used != 1 || busy != 1 {
					t.Fatal(used, busy)
				}
				w.want(t, 1, 0)
				close(resume)
				if e := <-done; e != ErrExpired {
					t.Fatal(e)
				}
				if e := <-ended; e != nil || out.Count() != 0 || out.Close() != nil {
					t.Fatal(e, out)
				}
				if name != "end" && (out.Limit != 3 || out.book == nil) {
					t.Fatal("engaged root handed off no account", out)
				}
				w.want(t, 1, 1)
			})
		}
	}
}
