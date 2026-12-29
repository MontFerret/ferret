package own

import (
	"context"
	"runtime"
	"testing"
)

// The settlement barrier (OWN.X2c review finding F3, decision D4): admission
// is sealed first, and nothing a dependent action could still need is released
// or handed over until every admitted factory, rollback, private settlement
// and early release has returned.
//
// Each scenario blocks the dependent action on a channel, lets the terminal
// run, and inspects the parent's physical state while the dependent is still
// blocked. Every scenario also runs with the barrier bypassed, as a negative
// control: the same witness must then observe the violation. A scenario that
// cannot tell the difference proves nothing.

type barrierScenario struct {
	name string
	// run starts the dependent action and the terminal, and returns the
	// parent, the gate that unblocks the dependent, a channel closed when the
	// dependent action is in flight and blocked, and one closed when the
	// terminal has returned.
	run func(t *testing.T, tr *trace) (parent *res, unblock func(), blocked, done <-chan struct{})
	// order is an event pair that must hold with the barrier in place.
	first, then string
}

func untilSealed(e Execution) {
	for e.Active() {
		runtime.Gosched()
	}
}

func barrierScenarios() []barrierScenario {
	return []barrierScenario{
		{
			name:  "in-flight factory during abort",
			first: "factory-returned", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				parent := newRes(tr, "parent")
				mustAcquire(t, ctx, parent)

				inFactory, gate, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
				child := newRes(tr, "child")

				go func() {
					_, _ = Acquire(ctx, func(c context.Context) (*res, func() error, error) {
						close(inFactory)
						<-gate
						tr.add("factory-returned")

						return child.open(c)
					})
				}()

				<-inFactory

				go func() {
					_ = e.Abort()
					close(done)
				}()

				return parent, func() { close(gate) }, inFactory, done
			},
		},
		{
			name:  "failed-commit rollback during handoff",
			first: "released:child", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				parent := newRes(tr, "parent")
				mustAcquire(t, ctx, parent)

				inFactory, proceed, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
				child := newRes(tr, "child").blocked()
				child.onClose = func() { tr.add("parent-live-at-rollback:%v", parent.live()) }

				go func() {
					_, _ = Acquire(ctx, func(c context.Context) (*res, func() error, error) {
						close(inFactory)
						<-proceed

						return child.open(c)
					})
				}()

				<-inFactory

				go func() {
					// Custody moves to the result, which its holder closes
					// at once. Without the barrier that disposes the parent
					// under the rollback.
					r, _ := e.Handoff()
					_ = r.Close()

					close(done)
				}()

				// The factory returns only after the seal, so its commit
				// loses and its product is rolled back.
				untilSealed(e)
				close(proceed)

				return parent, func() { close(child.gate) }, child.entered, done
			},
		},
		{
			name:  "early release during final disposal",
			first: "released:child", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				parent, child := newRes(tr, "parent"), newRes(tr, "child").blocked()
				mustAcquire(t, ctx, parent)
				g := mustAcquire(t, ctx, child)

				done := make(chan struct{})

				go func() { _ = g.Release() }()

				<-child.entered

				go func() {
					_ = e.Abort()
					close(done)
				}()

				return parent, func() { close(child.gate) }, child.entered, done
			},
		},
		{
			name:  "early release during handoff and result disposal",
			first: "released:child", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				parent, child := newRes(tr, "parent"), newRes(tr, "child").blocked()
				mustAcquire(t, ctx, parent)
				g := mustAcquire(t, ctx, child)

				done := make(chan struct{})

				go func() { _ = g.Release() }()

				<-child.entered

				go func() {
					r, _ := e.Handoff()
					_ = r.Close()

					close(done)
				}()

				return parent, func() { close(child.gate) }, child.entered, done
			},
		},
		{
			name:  "early release during scope end",
			first: "released:child", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				t.Cleanup(func() { _ = e.Abort() })

				sctx, s := OpenScope(ctx)
				parent, child := newRes(tr, "parent"), newRes(tr, "child").blocked()
				mustAcquire(t, sctx, parent)
				g := mustAcquire(t, sctx, child)

				done := make(chan struct{})

				go func() { _ = g.Release() }()

				<-child.entered

				go func() {
					_ = s.End()
					close(done)
				}()

				return parent, func() { close(child.gate) }, child.entered, done
			},
		},
		{
			name:  "nested scope settlement before the enclosing scope",
			first: "released:child", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				t.Cleanup(func() { _ = e.Abort() })

				outerCtx, outer := OpenScope(ctx)
				parent := newRes(tr, "parent")
				mustAcquire(t, outerCtx, parent)

				innerCtx, inner := OpenScope(outerCtx)
				child := newRes(tr, "child").blocked()
				mustAcquire(t, innerCtx, child)

				done := make(chan struct{})

				go func() { _ = inner.End() }()

				<-child.entered

				go func() {
					_ = outer.End()
					close(done)
				}()

				return parent, func() { close(child.gate) }, child.entered, done
			},
		},
		{
			name:  "private scope settlement during handoff",
			first: "released:child", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				parent := newRes(tr, "parent")
				mustAcquire(t, ctx, parent)

				sctx, s := OpenScope(ctx)
				child := newRes(tr, "child").blocked()
				mustAcquire(t, sctx, child)

				done := make(chan struct{})

				go func() { _ = s.End() }()

				<-child.entered

				go func() {
					r, _ := e.Handoff()
					_ = r.Close()

					close(done)
				}()

				return parent, func() { close(child.gate) }, child.entered, done
			},
		},
		{
			name:  "in-flight scoped factory during scope end",
			first: "factory-returned", then: "release:parent",
			run: func(t *testing.T, tr *trace) (*res, func(), <-chan struct{}, <-chan struct{}) {
				ctx, e := Begin(bg())
				t.Cleanup(func() { _ = e.Abort() })

				sctx, s := OpenScope(ctx)
				parent := newRes(tr, "parent")
				mustAcquire(t, sctx, parent)

				inFactory, gate, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
				child := newRes(tr, "child")

				go func() {
					_, _ = Acquire(sctx, func(c context.Context) (*res, func() error, error) {
						close(inFactory)
						<-gate
						tr.add("factory-returned")

						return child.open(c)
					})
				}()

				<-inFactory

				go func() {
					_ = s.End()
					close(done)
				}()

				return parent, func() { close(gate) }, inFactory, done
			},
		},
	}
}

func TestSettlementBarrier(t *testing.T) {
	for _, sc := range barrierScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			tr := new(trace)
			parent, unblock, blocked, done := sc.run(t, tr)

			wait(t, blocked, "the dependent action to block")
			settleWindow()

			if !parent.live() {
				t.Fatalf("parent released while its dependent was still in flight: %v", tr.list())
			}

			notDone(t, done, "terminal")

			unblock()
			wait(t, done, "the terminal")

			if parent.closes.Load() != 1 {
				t.Fatalf("parent release attempts: %d", parent.closes.Load())
			}

			if !before(tr, sc.first, sc.then) {
				t.Fatalf("want %q before %q: %v", sc.first, sc.then, tr.list())
			}

			wantNoDouble(t, tr)

			for _, e := range tr.list() {
				if e == "parent-live-at-rollback:false" {
					t.Fatal("rollback observed a disposed parent")
				}
			}
		})
	}
}

// TestSettlementBarrierNegativeControl proves the witnesses above are
// sensitive: with the waits disabled, each one observes its parent released
// under the blocked dependent.
func TestSettlementBarrierNegativeControl(t *testing.T) {
	bypassBarrier = true

	defer func() { bypassBarrier = false }()

	for _, sc := range barrierScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			tr := new(trace)
			parent, unblock, blocked, done := sc.run(t, tr)

			wait(t, blocked, "the dependent action to block")
			wait(t, done, "the unguarded terminal")

			if parent.live() {
				t.Fatalf("negative control did not reproduce the violation: %v", tr.list())
			}

			unblock()
		})
	}
}

func TestBlockedFactoryLosesToTerminalAndIsRolledBack(t *testing.T) {
	// The late worker never publishes: its product is rolled back, the slot
	// returns, and the caller sees the expiry.
	tr := new(trace)
	ctx, e := Begin(bg())

	inFactory, gate := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	child := newRes(tr, "child")

	go func() {
		_, err := Acquire(ctx, func(c context.Context) (*res, func() error, error) {
			close(inFactory)
			<-gate

			return child.open(c)
		})
		result <- err
	}()

	<-inFactory

	aborted := make(chan struct{})

	go func() {
		_ = e.Abort()
		close(aborted)
	}()

	untilSealed(e)
	close(gate)

	if err := <-result; err != ErrExpired {
		t.Fatalf("got %v, want ErrExpired", err)
	}

	wait(t, aborted, "abort")

	if child.opened.Load() != 1 || child.closes.Load() != 1 {
		t.Fatalf("late product: opened %d, released %d", child.opened.Load(), child.closes.Load())
	}
}
