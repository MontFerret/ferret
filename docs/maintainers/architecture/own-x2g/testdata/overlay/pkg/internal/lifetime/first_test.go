package lifetime

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

type physical struct {
	starts, opens, live, peak, attempts atomic.Int32
}

func (p *physical) open() {
	p.opens.Add(1)
	n := p.live.Add(1)
	for prev := p.peak.Load(); n > prev; prev = p.peak.Load() {
		if p.peak.CompareAndSwap(prev, n) {
			break
		}
	}
}

func (p *physical) release() error {
	p.attempts.Add(1)
	p.live.Add(-1)
	return nil
}

func (p *physical) check(t *testing.T, starts, opens, live, peak, attempts int32) {
	t.Helper()
	got := [5]int32{p.starts.Load(), p.opens.Load(), p.live.Load(), p.peak.Load(), p.attempts.Load()}
	want := [5]int32{starts, opens, live, peak, attempts}
	if got != want {
		t.Fatalf("starts, opens, live, peak, attempts = %v, want %v", got, want)
	}
}

func terminal(t *testing.T, root *Boundary, op string) Policy {
	t.Helper()
	if op == "end" {
		if err := root.End(); err != nil {
			t.Error(err)
		}
		return Policy{}
	}

	p, err := root.Detach()
	if err != nil || p.Limit != math.MaxInt {
		t.Errorf("detach limit=%d err=%v", p.Limit, err)
	}
	return p
}

func TestFirstRootSeal(t *testing.T) {
	for _, op := range []string{"detach", "end"} {
		for _, action := range []string{"factory", "transfer"} {
			t.Run(op+"/"+action+"/seal-first", func(t *testing.T) {
				r := Begin(context.Background(), Policy{Limit: math.MaxInt})
				req := parked{r, make(chan struct{}), make(chan struct{})}
				var count physical
				var g Grant
				if action == "transfer" {
					count.open()
					g = NewGrant(count.release)
				}
				done := make(chan error, 1)
				go func() {
					if action == "transfer" {
						done <- Transfer(req, g)
						return
					}
					_, _, e := Acquire(req, Published, func(context.Context) (int, func() error, error) {
						count.starts.Add(1)
						count.open()
						return 1, count.release, nil
					})
					done <- e
				}()

				<-req.start
				r.Stop()
				close(req.allow)
				if e := <-done; !errors.Is(e, ErrExpired) {
					t.Fatal(e)
				}
				policy := terminal(t, r, op)
				if policy.Count() != 0 || policy.Close() != nil {
					t.Fatal("unexpected publication")
				}
				if action == "transfer" {
					count.check(t, 0, 1, 1, 1, 0)
					if e := g.Release(r); e != nil {
						t.Fatal(e)
					}
					count.check(t, 0, 1, 0, 1, 1)
				} else {
					count.check(t, 0, 0, 0, 0, 0)
				}
			})
		}

		t.Run(op+"/factory-first", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := Begin(context.Background(), Policy{Limit: math.MaxInt})
				started, resume, rolling, finish := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
				done := make(chan error, 1)
				var count physical
				go func() {
					_, _, e := Acquire(r, Published, func(context.Context) (int, func() error, error) {
						count.starts.Add(1)
						count.open()
						close(started)
						<-resume
						return 1, func() error { close(rolling); <-finish; return count.release() }, nil
					})
					done <- e
				}()
				<-started
				r.Stop()
				out := make(chan Policy, 1)
				go func() { out <- terminal(t, r, op) }()
				blocked := func() {
					synctest.Wait()
					select {
					case <-out:
						t.Fatal("terminal escaped unsettled work")
					default:
					}
					if used, peak, busy := r.Stats(); used != 1 || peak != 1 || busy != 1 {
						t.Fatal(used, peak, busy)
					}
					count.check(t, 1, 1, 1, 1, 0)
				}
				blocked()
				close(resume)
				<-rolling
				blocked()
				close(finish)
				if e := <-done; !errors.Is(e, ErrExpired) {
					t.Fatal(e)
				}
				p := <-out
				if p.Count() != 0 || p.Close() != nil {
					t.Fatal("rollback escaped")
				}
				count.check(t, 1, 1, 0, 1, 1)
			})
		})

		t.Run(op+"/transfer-first", func(t *testing.T) {
			r := Begin(context.Background(), Policy{Limit: math.MaxInt})
			req := parked{r, make(chan struct{}), make(chan struct{})}
			var count physical
			count.open()
			g := NewGrant(count.release)
			done := make(chan error, 1)
			go func() { done <- Transfer(req, g) }()
			<-req.start
			close(req.allow)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			r.Stop()
			if err := g.Release(r); !errors.Is(err, ErrExpired) {
				t.Fatal(err)
			}
			p := terminal(t, r, op)
			if op == "detach" {
				count.check(t, 0, 1, 1, 1, 0)
				if p.Count() != 1 {
					t.Fatal(p.Count())
				}
				// Resume a nonempty account without another admission.
				next := BeginResult(context.Background(), p)
				if err := g.Release(next); !errors.Is(err, ErrClaim) {
					t.Fatal(err)
				}
				p = terminal(t, next, op)
				if p.Count() != 1 {
					t.Fatal("lost resumed duty")
				}
			}
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			count.check(t, 0, 1, 0, 1, 1)
		})
	}
}
