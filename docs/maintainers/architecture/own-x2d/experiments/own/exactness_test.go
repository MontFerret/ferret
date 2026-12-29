package own

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// parkedIn waits until some goroutine is parked on a mutex inside the named
// function. It makes an interleaving that depends on "the other goroutine has
// reached the lock" deterministic without a hook in the code under test.
func parkedIn(t *testing.T, fn string) {
	t.Helper()

	buf := make([]byte, 1<<20)
	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		n := runtime.Stack(buf, true)

		for _, g := range strings.Split(string(buf[:n]), "\n\n") {
			if strings.Contains(g, fn) && strings.Contains(g, "lockSlow") {
				return
			}
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatalf("no goroutine parked in %s", fn)
}

// The lock-free End of an idle scope and a first reservation through that
// scope compete for one state word. This is the order in which the End wins
// after the reservation has already passed its lock-free admission check: the
// reservation must then be refused before its factory runs, and the End must
// not need the ledger lock.
func TestIdleEndWinsAgainstAdmittedReservation(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	// An earlier publication, so that the ledger exists and can be held.
	keep := newRes(tr, "keep")
	mustAcquire(t, ctx, keep)

	a := ctx.(*authority).acct.Load()
	sctx, s := OpenScope(ctx)
	late := newRes(tr, "late")

	a.mu.Lock()

	acquired := make(chan error, 1)

	go func() {
		_, err := Acquire(sctx, late.open)
		acquired <- err
	}()

	// The acquisition found the scope idle and now waits for the ledger.
	parkedIn(t, "(*authority).reserve")

	ended := make(chan error, 1)

	go func() { ended <- s.End() }()

	select {
	case err := <-ended:
		if err != nil {
			a.mu.Unlock()
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		a.mu.Unlock()
		t.Fatal("End of an idle scope waited for the ledger lock")
	}

	a.mu.Unlock()

	if err := <-acquired; !errors.Is(err, ErrExpired) {
		t.Fatalf("reservation after the End won: %v, want ErrExpired", err)
	}

	if late.opened.Load() != 0 {
		t.Fatal("the factory of a refused reservation ran")
	}

	if st := e.Stats(); st.Charged != 1 || st.Private != 0 {
		t.Fatalf("refused reservation left bookkeeping behind: %+v", st)
	}

	if !keep.live() {
		t.Fatal("the unrelated publication must be untouched")
	}
}

// The same competition in the other order: the reservation takes the state
// word first. The End must then take the slow path, wait for the factory and
// release its product.
func TestReservationWinsAgainstIdleEnd(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	sctx, s := OpenScope(ctx)
	inFactory := make(chan struct{})
	finish := make(chan struct{})
	early := newRes(tr, "early")

	acquired := make(chan error, 1)

	go func() {
		_, err := Acquire(sctx, func(ctx context.Context) (*res, func() error, error) {
			close(inFactory)
			<-finish

			return early.open(ctx)
		})
		acquired <- err
	}()

	wait(t, inFactory, "factory entered")

	ended := make(chan error, 1)

	go func() { ended <- s.End() }()

	// The End is parked on the ledger's condition until the factory returns.
	settleWindow()

	select {
	case <-ended:
		t.Fatal("End returned while an admitted factory was running")
	default:
	}

	close(finish)

	if err := <-ended; err != nil {
		t.Fatal(err)
	}

	// The scope was sealed while the factory ran, so the product is rolled
	// back by the acquisition itself, and the End has waited for that.
	if err := <-acquired; !errors.Is(err, ErrExpired) {
		t.Fatalf("acquire: %v, want ErrExpired", err)
	}

	if early.opened.Load() != 1 || early.closes.Load() != 1 {
		t.Fatalf("product: %d opened, %d released, want 1 and 1", early.opened.Load(), early.closes.Load())
	}

	wantNoDouble(t, tr)
}

// A first reservation that is refused because its scope ended must never
// detach an account that another acquisition has started to use. Four parties
// race on one execution: a scoped acquisition, the end of its scope on another
// goroutine, an acquisition through the execution, and the terminal. The
// terminal must wait for any admitted factory and release every product.
func TestRefusedFirstReservationKeepsTheAccount(t *testing.T) {
	outcomes := make(map[string]int)

	for round := range 3000 {
		var opened, closed, running atomic.Int32

		open := func(context.Context) (int, func() error, error) {
			running.Add(1)
			opened.Add(1)
			runtime.Gosched()
			running.Add(-1)

			return 1, func() error { closed.Add(1); return nil }, nil
		}

		ctx, e := Begin(bg())
		sctx, s := OpenScope(ctx)
		start := make(chan struct{})

		var (
			wg             sync.WaitGroup
			scoped, direct error
		)

		wg.Add(3)

		go func() {
			defer wg.Done()
			<-start

			_, scoped = Acquire(sctx, open)
		}()

		go func() {
			defer wg.Done()
			<-start

			_ = s.End()
		}()

		go func() {
			defer wg.Done()
			<-start

			_, direct = Acquire(ctx, open)
		}()

		close(start)

		// Vary how far the three get before the terminal.
		for range round % 6 {
			runtime.Gosched()
		}

		var r Result

		if round%2 == 0 {
			_ = e.HandoffInto(&r)
		} else {
			_ = e.Abort()
		}

		// A terminal has returned: nothing it admitted may still be running.
		// A refused acquisition never entered its factory.
		wg.Wait()

		if n := running.Load(); n != 0 {
			t.Fatalf("round %d: %d factories running after everything returned", round, n)
		}

		_ = r.Close()

		if opened.Load() != closed.Load() {
			t.Fatalf("round %d: %d opened, %d released (scoped: %v, direct: %v)",
				round, opened.Load(), closed.Load(), scoped, direct)
		}

		outcomes[outcome(scoped)+"/"+outcome(direct)]++
	}

	t.Logf("outcomes scoped/direct over 3000 rounds: %v", outcomes)
}

func outcome(err error) string {
	switch {
	case err == nil:
		return "accepted"
	case errors.Is(err, ErrExpired):
		return "refused"
	default:
		return err.Error()
	}
}

// Commit into an enclosing scope that has already been sealed cannot promote:
// the duties are released at once and the caller is told.
func TestCommitIntoSealedParentReleasesAndReports(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	outerCtx, outer := OpenScope(ctx)
	bctx, build := OpenScope(outerCtx)
	dst := newRes(tr, "dst")
	mustAcquire(t, bctx, dst)

	// A factory admitted through the enclosing scope keeps its End waiting
	// after the seal.
	inFactory := make(chan struct{})
	finish := make(chan struct{})

	go func() {
		_, _ = Acquire(outerCtx, func(context.Context) (int, func() error, error) {
			close(inFactory)
			<-finish

			return 0, nil, errors.New("no product")
		})
	}()

	wait(t, inFactory, "factory entered")

	ended := make(chan error, 1)

	go func() { ended <- outer.End() }()

	for outer.c.state.Load() != stateSealed {
		runtime.Gosched()
	}

	if err := build.Commit(); !errors.Is(err, ErrExpired) {
		t.Fatalf("commit into a sealed parent: %v, want ErrExpired", err)
	}

	if dst.closes.Load() != 1 {
		t.Fatal("a destination that cannot be promoted must be released by the commit")
	}

	close(finish)

	if err := <-ended; err != nil {
		t.Fatal(err)
	}

	wantNoDouble(t, tr)
}

// A published or committed duty takes its place in the enclosing lifetime
// when it enters it, not when it was first accepted.
func TestPublishedDutyIsOrderedByPublication(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())
	sctx, s := OpenScope(ctx)

	cursor := newRes(tr, "cursor")
	g := mustAcquire(t, sctx, cursor)

	row := newRes(tr, "row")
	mustAcquire(t, ctx, row)

	if err := g.Publish(); err != nil {
		t.Fatal(err)
	}

	_ = s.End()
	_ = e.Abort()

	if !before(tr, "release:cursor", "release:row") {
		t.Fatalf("order: %v", tr.list())
	}

	wantNoDouble(t, tr)
}

func TestStandaloneExpiresAtDisposal(t *testing.T) {
	tr := new(trace)
	ctx, dispose := Standalone(bg())

	held := newRes(tr, "held")
	mustAcquire(t, ctx, held)

	if err := dispose(); err != nil {
		t.Fatal(err)
	}

	if held.closes.Load() != 1 {
		t.Fatal("disposal must release what the standalone owner holds")
	}

	late := newRes(tr, "late")

	if _, err := Acquire(ctx, late.open); !errors.Is(err, ErrExpired) {
		t.Fatalf("acquire after disposal: %v, want ErrExpired", err)
	}

	if late.opened.Load() != 0 {
		t.Fatal("the factory ran after disposal")
	}

	if err := dispose(); err != nil {
		t.Fatalf("second disposal must be inert: %v", err)
	}

	wantNoDouble(t, tr)
}

func TestDeadlineIsTheParents(t *testing.T) {
	when := time.Now().Add(time.Hour)
	parent, cancel := context.WithDeadline(bg(), when)

	defer cancel()

	ctx, e := Begin(parent)

	defer e.Abort()

	sctx, s := OpenScope(ctx)

	defer s.End()

	for name, c := range map[string]context.Context{"execution": ctx, "scope": sctx} {
		if got, ok := c.Deadline(); !ok || !got.Equal(when) {
			t.Fatalf("%s deadline: %v %v, want %v", name, got, ok, when)
		}
	}
}

// A release action that leaves through runtime.Goexit must not leave the
// pending count behind: later terminals would wait for it forever.
func TestGoexitInReleaseKeepsSettlementBalanced(t *testing.T) {
	for _, via := range []string{"early release", "scope end", "rollback"} {
		t.Run(via, func(t *testing.T) {
			ctx, e := Begin(bg())
			sctx, s := OpenScope(ctx)
			exit := func() error { runtime.Goexit(); return nil }
			done := make(chan struct{})

			go func() {
				defer close(done)

				switch via {
				case "early release":
					_, g, err := AcquireGrant(ctx, func(context.Context) (int, func() error, error) { return 1, exit, nil })
					if err == nil {
						_ = g.Release()
					}
				case "scope end":
					_, _ = Acquire(sctx, func(context.Context) (int, func() error, error) { return 1, exit, nil })
					_ = s.End()
				case "rollback":
					// The scope ends while the factory runs, so the product
					// is rolled back.
					_, _ = Acquire(sctx, func(context.Context) (int, func() error, error) {
						go s.End()

						for s.c.state.Load() != stateSealed {
							runtime.Gosched()
						}

						return 1, exit, nil
					})
				}
			}()

			wait(t, done, "goroutine exit")

			aborted := make(chan struct{})

			go func() {
				_ = s.End()
				_ = e.Abort()

				close(aborted)
			}()

			wait(t, aborted, "terminal after a release that called Goexit")
		})
	}
}
