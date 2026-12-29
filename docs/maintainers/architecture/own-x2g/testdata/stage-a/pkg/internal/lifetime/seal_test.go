package lifetime

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

// Physical observations for one resource, kept apart from the ledger.
type physical struct{ starts, opens, live, peak, releases atomic.Int32 }

func (p *physical) open(context.Context) (int, func() error, error) {
	p.starts.Add(1)
	p.opens.Add(1)
	if n := p.live.Add(1); n > p.peak.Load() {
		p.peak.Store(n)
	}
	return 1, p.release, nil
}
func (p *physical) release() error {
	p.live.Add(-1)
	if p.releases.Add(1) != 1 {
		return errors.New("duplicate release")
	}
	return nil
}
func (p *physical) want(t *testing.T, starts, releases int32) {
	t.Helper()
	if p.starts.Load() != starts || p.opens.Load() != starts || p.releases.Load() != releases || p.live.Load() != starts-releases || p.peak.Load() > 1 {
		t.Fatalf("starts=%d opens=%d live=%d peak=%d releases=%d", p.starts.Load(), p.opens.Load(), p.live.Load(), p.peak.Load(), p.releases.Load())
	}
}

var terminals = map[string]func(*Root) (Policy, error){
	"stop-detach": func(r *Root) (Policy, error) { r.Stop(); return r.Detach() },
	"detach":      func(r *Root) (Policy, error) { return r.Detach() },
	"end":         func(r *Root) (Policy, error) { return Policy{}, r.End() },
}

// The seal wins against a first acquisition parked between the context
// lookup and its reservation. No account appears and no factory starts.
func TestRootSealWins(t *testing.T) {
	for name, terminal := range terminals {
		t.Run(name, func(t *testing.T) {
			r := Begin(context.Background(), Policy{Limit: 3})
			p := parked{r, make(chan struct{}), make(chan struct{})}
			w := new(physical)
			done := make(chan error, 1)
			go func() {
				_, _, e := Acquire(p, Published, w.open)
				done <- e
			}()
			<-p.start
			out, err := terminal(r)
			if err != nil || out.book != nil || r.n != nil || r.state.Load() != ended || r.live() {
				t.Fatal(err, out, r.state.Load())
			}
			if name != "end" && out.Limit != 3 {
				t.Fatal("lost limit", out.Limit)
			}
			close(p.allow)
			if e := <-done; e != ErrExpired {
				t.Fatal(e)
			}
			if r.n != nil || r.state.Load() != ended {
				t.Fatal("late admission installed an account")
			}
			w.want(t, 0, 0)
			// A repeated disposal finds nothing and takes no custody.
			if again, e := r.Detach(); e != nil || again != (Policy{}) {
				t.Fatal(again, e)
			}
		})
	}
}

// Stop alone seals an idle root on its state word.
func TestStopSealsIdleRoot(t *testing.T) {
	r := Begin(context.Background(), Policy{Limit: 1})
	c, s := Open(r, false)
	r.Stop()
	if r.state.Load() != sealed || r.live() || s.live() {
		t.Fatal(r.state.Load())
	}
	w := new(physical)
	for _, ctx := range []context.Context{r, c} {
		mode := Published
		if ctx == c {
			mode = Private
		}
		if _, _, e := Acquire(ctx, mode, w.open); e != ErrExpired {
			t.Fatal(e)
		}
	}
	if e := Transfer(r, NewGrant(w.release)); e != ErrExpired {
		t.Fatal(e)
	}
	if r.n != nil || r.state.Load() != sealed {
		t.Fatal("refused admission engaged a sealed root")
	}
	w.want(t, 0, 0)
	if e := s.End(); e != nil {
		t.Fatal(e)
	}
	if p, e := r.Detach(); e != nil || p != (Policy{Limit: 1}) || r.state.Load() != ended {
		t.Fatal(p, e)
	}
}

// Admission wins. The terminal then waits for the admitted factory and for
// its blocked rollback, and the refused commit is released exactly once.
func TestRootAdmissionWins(t *testing.T) {
	for name, terminal := range terminals {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := Begin(context.Background(), Policy{Limit: 1})
				w := new(physical)
				started, resume, rollback, finish := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
				done, ended := make(chan error, 1), make(chan error, 1)
				var out Policy
				go func() {
					_, _, e := Acquire(r, Published, func(ctx context.Context) (int, func() error, error) {
						v, release, _ := w.open(ctx)
						close(started)
						<-resume
						return v, func() error { close(rollback); <-finish; return release() }, nil
					})
					done <- e
				}()
				<-started
				if r.state.Load() != active || r.n == nil {
					t.Fatal("admission did not engage the root")
				}
				go func() {
					p, e := terminal(r)
					out = p
					ended <- e
				}()
				check := func(releases int32) {
					t.Helper()
					synctest.Wait()
					if r.live() {
						t.Fatal("not sealed")
					}
					select {
					case <-ended:
						t.Fatal("terminal returned before settlement")
					default:
					}
					if used, _, busy := r.Stats(); used != 1 || busy != 1 {
						t.Fatal(used, busy)
					}
					w.want(t, 1, releases)
				}
				check(0)
				close(resume)
				<-rollback
				check(0)
				close(finish)
				if e := <-done; e != ErrExpired {
					t.Fatal(e)
				}
				if e := <-ended; e != nil {
					t.Fatal(e)
				}
				w.want(t, 1, 1)
				if out.Count() != 0 || out.Close() != nil {
					t.Fatal("rolled back work was handed off")
				}
				w.want(t, 1, 1)
			})
		})
	}
}

// A gate starts the competitor and the terminal close together. The
// competitor's head start varies with i from none to a yielded processor,
// so that both winners occur. No assertion depends on who wins, and the
// logged counts say what a run actually exercised.
type gate struct {
	armed chan struct{}
	open  atomic.Bool
}

func newGate() *gate { return &gate{armed: make(chan struct{})} }
func (g *gate) wait() {
	close(g.armed)
	for !g.open.Load() {
		runtime.Gosched()
	}
}
func (g *gate) release(i int) {
	<-g.armed
	g.open.Store(true)
	switch k := i / 3 % 16; {
	case k == 15:
		runtime.Gosched()
	default:
		for range k * k * 64 {
			g.open.Load()
		}
	}
}

// Unscheduled competition on a fresh root each time. Whoever wins, every
// started factory is released exactly once and the root ends empty.
func TestFirstAcquisitionRacesTerminal(t *testing.T) {
	var admitted, committed int
	for i := range 3000 {
		r := Begin(context.Background(), Policy{Limit: 1})
		w := new(physical)
		done := make(chan error, 1)
		start := newGate()
		go func() {
			start.wait()
			_, _, e := Acquire(r, Published, w.open)
			done <- e
		}()
		start.release(i)
		terminal := terminals[[]string{"stop-detach", "detach", "end"}[i%3]]
		p, err := terminal(r)
		e := <-done
		if err != nil || e != nil && e != ErrExpired {
			t.Fatal(err, e)
		}
		starts := w.starts.Load()
		if e == nil && starts != 1 || starts > 1 {
			t.Fatal("factory starts", starts, e)
		}
		if e == nil && i%3 != 2 && p.Count() != 1 {
			t.Fatal("committed publication missing from the handoff")
		}
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		w.want(t, starts, starts)
		if r.live() || r.n != nil {
			t.Fatal("root survived its terminal")
		}
		admitted += int(starts)
		if e == nil {
			committed++
		}
	}
	t.Logf("admitted=%d committed=%d of 3000", admitted, committed)
}

// A first checked transfer against the terminal, in both forced orders.
func TestFirstTransferOrders(t *testing.T) {
	for name, terminal := range terminals {
		t.Run("seal/"+name, func(t *testing.T) {
			r := Begin(context.Background(), Policy{Limit: 1})
			w := new(physical)
			g := NewGrant(w.release)
			w.live.Add(1)
			p := parked{r, make(chan struct{}), make(chan struct{})}
			done := make(chan error, 1)
			go func() { done <- Transfer(p, g) }()
			<-p.start
			out, err := terminal(r)
			close(p.allow)
			if e := <-done; e != ErrExpired || err != nil || out.Count() != 0 || r.n != nil {
				t.Fatal(e, err)
			}
			// Refusal left the duty with its source.
			if w.releases.Load() != 0 || out.Close() != nil || w.releases.Load() != 0 {
				t.Fatal("refused duty was released by the owner")
			}
			if e := g.Release(r); e != nil || w.releases.Load() != 1 {
				t.Fatal(e, w.releases.Load())
			}
			if e := g.Release(r); e == nil || w.releases.Load() != 1 {
				t.Fatal("second source release", e)
			}
		})
		t.Run("transfer/"+name, func(t *testing.T) {
			r := Begin(context.Background(), Policy{Limit: 1})
			w := new(physical)
			g := NewGrant(w.release)
			w.live.Add(1)
			if e := Transfer(r, g); e != nil || r.state.Load() != active {
				t.Fatal(e)
			}
			if e := Transfer(r, g); e != ErrClaim {
				t.Fatal("second acceptance", e)
			}
			out, err := terminal(r)
			if err != nil {
				t.Fatal(err)
			}
			if name != "end" {
				if out.Count() != 1 || w.releases.Load() != 0 {
					t.Fatal("accepted duty did not follow the handoff")
				}
				if e := out.Close(); e != nil {
					t.Fatal(e)
				}
			}
			if w.releases.Load() != 1 {
				t.Fatal(w.releases.Load())
			}
			if e := g.Release(r); e == nil || w.releases.Load() != 1 {
				t.Fatal("source kept a transferred duty", e)
			}
		})
	}
}

// Unscheduled transfer against the terminal. Exactly one custodian holds the
// duty afterwards, and it is released exactly once.
func TestFirstTransferRacesTerminal(t *testing.T) {
	accepted := 0
	for i := range 3000 {
		r := Begin(context.Background(), Policy{Limit: 1})
		w := new(physical)
		g := NewGrant(w.release)
		w.live.Add(1)
		done := make(chan error, 1)
		start := newGate()
		go func() { start.wait(); done <- Transfer(r, g) }()
		start.release(i)
		p, err := terminals[[]string{"stop-detach", "detach", "end"}[i%3]](r)
		e := <-done
		if err != nil || e != nil && e != ErrExpired {
			t.Fatal(err, e)
		}
		if e == nil {
			accepted++
			if i%3 != 2 && p.Count() != 1 {
				t.Fatal("accepted claim lost between empty and active")
			}
			if err := p.Close(); err != nil || w.releases.Load() != 1 {
				t.Fatal(err, w.releases.Load())
			}
			if g.Release(r) == nil {
				t.Fatal("source released an accepted duty")
			}
		} else {
			if p.Count() != 0 || p.Close() != nil || w.releases.Load() != 0 {
				t.Fatal("refused duty reached the owner")
			}
			if err := g.Release(r); err != nil {
				t.Fatal(err)
			}
		}
		if w.releases.Load() != 1 || w.live.Load() != 0 || r.live() {
			t.Fatal(w.releases.Load(), w.live.Load())
		}
	}
	t.Logf("accepted=%d of 3000", accepted)
}

// Concurrent terminals on a root that never admitted. Exactly one takes
// the limit, whichever of them also stops the root first.
func TestIdleTerminalsHandOffOnce(t *testing.T) {
	for i := range 2000 {
		r := Begin(context.Background(), Policy{Limit: 5})
		start := make(chan struct{})
		var handoffs atomic.Int32
		var wg sync.WaitGroup
		for k := range 4 {
			wg.Go(func() {
				<-start
				if k == i%5 {
					r.Stop()
				}
				p, e := r.Detach()
				if e != nil || p.book != nil || p.Limit != 0 && p.Limit != 5 {
					t.Error(p, e)
				}
				if p.Limit == 5 {
					handoffs.Add(1)
				}
			})
		}
		close(start)
		wg.Wait()
		if handoffs.Load() != 1 || r.state.Load() != ended || r.n != nil {
			t.Fatal("handoffs", handoffs.Load(), r.state.Load())
		}
	}
}

// An empty handoff keeps the exact limit, and a root resumed from an
// account is engaged from the start, so it never takes the empty path.
func TestResumedAccountIsEngaged(t *testing.T) {
	first := Begin(context.Background(), Policy{Limit: 2})
	empty, err := first.Detach()
	if err != nil || empty != (Policy{Limit: 2}) {
		t.Fatal(empty, err)
	}
	conv := BeginResult(context.Background(), empty)
	if conv.state.Load() != idle || !conv.result || conv.n != nil {
		t.Fatal("fresh result root")
	}
	a, b := new(physical), new(physical)
	if _, _, e := Acquire(conv, Published, a.open); e != nil {
		t.Fatal(e)
	}
	held, err := conv.Detach()
	if err != nil || held.Limit != 2 || held.Count() != 1 {
		t.Fatal(held, err)
	}
	again := BeginResult(context.Background(), held)
	if again.state.Load() != active || again.n == nil {
		t.Fatal("resumed account started idle")
	}
	again.Stop()
	if again.state.Load() != stopped {
		t.Fatal("resumed account took the empty seal")
	}
	if _, _, e := Acquire(again, Published, b.open); e != ErrExpired {
		t.Fatal(e)
	}
	final, err := again.Detach()
	if err != nil || final.book != held.book || final.Count() != 1 {
		t.Fatal(final, err)
	}
	a.want(t, 1, 0)
	if e := final.Close(); e != nil {
		t.Fatal(e)
	}
	a.want(t, 1, 1)
	b.want(t, 0, 0)

	// The budget survives an empty handoff exactly.
	c := BeginResult(context.Background(), empty)
	x, y, z := new(physical), new(physical), new(physical)
	_, _, e1 := Acquire(c, Published, x.open)
	_, _, e2 := Acquire(c, Published, y.open)
	_, _, e3 := Acquire(c, Published, z.open)
	if e1 != nil || e2 != nil || e3 != ErrLimit {
		t.Fatal(e1, e2, e3)
	}
	if e := c.End(); e != nil {
		t.Fatal(e)
	}
	x.want(t, 1, 1)
	y.want(t, 1, 1)
	z.want(t, 0, 0)
}

// A refused first admission still engages the root. The terminal then takes
// the joining path and hands off the unused account.
func TestRefusedAdmissionEngages(t *testing.T) {
	r := Begin(context.Background(), Policy{})
	w := new(physical)
	if _, _, e := Acquire(r, Published, w.open); e != ErrLimit {
		t.Fatal(e)
	}
	if r.state.Load() != active {
		t.Fatal(r.state.Load())
	}
	r.Stop()
	if r.state.Load() != stopped {
		t.Fatal(r.state.Load())
	}
	p, e := r.Detach()
	if e != nil || p.Count() != 0 || p.Close() != nil || r.state.Load() != ended {
		t.Fatal(p, e)
	}
	w.want(t, 0, 0)
}

// Detached publications are released once by the caller taking custody,
// which also receives the cleanup error. A concurrent repeated disposal does
// not wait for that callback and receives nothing.
func TestDisposalDetachesOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := Begin(context.Background(), Policy{Limit: 1})
		fault := errors.New("release failure")
		entered, finish := make(chan struct{}), make(chan struct{})
		var attempts atomic.Int32
		if _, _, e := Acquire(r, Published, func(context.Context) (int, func() error, error) {
			return 1, func() error { attempts.Add(1); close(entered); <-finish; return fault }, nil
		}); e != nil {
			t.Fatal(e)
		}
		first := make(chan error, 1)
		go func() { first <- r.End() }()
		<-entered
		if e := r.End(); e != nil {
			t.Fatal("repeated disposal", e)
		}
		if p, e := r.Detach(); e != nil || p != (Policy{}) {
			t.Fatal(p, e)
		}
		synctest.Wait()
		select {
		case <-first:
			t.Fatal("custodian returned before its release callback")
		default:
		}
		close(finish)
		if e := <-first; !errors.Is(e, fault) || attempts.Load() != 1 {
			t.Fatal(e, attempts.Load())
		}
	})
}
