package own

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"
)

func bg() context.Context { return context.Background() }

// ---- representation ----

func TestRepresentationSizes(t *testing.T) {
	if got := unsafe.Sizeof(authority{}); got != 48 {
		t.Fatalf("authority is %d bytes, want 48", got)
	}

	if got := unsafe.Sizeof(Scope{}); got != 48 {
		t.Fatalf("Scope is %d bytes, want 48", got)
	}

	if got := unsafe.Sizeof(grant{}); got > 64 {
		t.Fatalf("grant is %d bytes, want at most 64", got)
	}

	// The lazily created records, as the documents cite them (64-bit).
	for name, size := range map[string][2]uintptr{
		"Result":     {unsafe.Sizeof(Result{}), 24},
		"account":    {unsafe.Sizeof(account{}), 128},
		"privateSet": {unsafe.Sizeof(privateSet{}), 64},
		"grant":      {unsafe.Sizeof(grant{}), 56},
	} {
		if size[0] != size[1] {
			t.Fatalf("%s is %d bytes, want %d", name, size[0], size[1])
		}
	}
}

func TestAllocationBudget(t *testing.T) {
	parent := bg()

	// The result stands for the VM's own result object, which exists anyway.
	r := new(Result)

	if n := testing.AllocsPerRun(200, func() {
		_, e := Begin(parent)
		_ = e.HandoffInto(r)
		_ = r.Close()
	}); n != 1 {
		t.Fatalf("begin, seal, handoff and close of an empty execution: %v allocs, want 1", n)
	}

	ctx, e := Begin(parent)
	defer e.Abort()

	type holder struct {
		pad   [3]uintptr
		scope Scope
	}

	// The holder stands for consumer state that exists anyway; the scope
	// itself must add no allocation of its own, used or not.
	var sink *holder

	base := testing.AllocsPerRun(200, func() { sink = new(holder) })

	embedded := testing.AllocsPerRun(200, func() {
		sink = new(holder)
		_ = sink.scope.Open(ctx)
		_ = sink.scope.End()
	})
	if embedded != base {
		t.Fatalf("embedded empty scope: %v allocs against %v for the holder alone", embedded, base)
	}

	if n := testing.AllocsPerRun(200, func() {
		_, s := OpenScope(ctx)
		_ = s.End()
	}); n != 1 {
		t.Fatalf("standalone empty scope: %v allocs, want 1", n)
	}
}

// ---- authority ----

func TestUnmanagedRefusesBeforeOpen(t *testing.T) {
	tr := new(trace)
	r := newRes(tr, "r")

	for name, ctx := range map[string]context.Context{
		"background": bg(),
		"with-value": context.WithValue(bg(), "k", "v"),
	} {
		if _, err := Acquire(ctx, r.open); !errors.Is(err, ErrUnmanaged) {
			t.Fatalf("%s: got %v, want ErrUnmanaged", name, err)
		}

		if _, err := Transfer(ctx, r.release); !errors.Is(err, ErrUnmanaged) {
			t.Fatalf("%s transfer: got %v, want ErrUnmanaged", name, err)
		}
	}

	wantEvents(t, tr)

	// A scope opened on an unmanaged context is inert and changes nothing.
	sctx, s := OpenScope(bg())
	if sctx != bg() || s.Opened() {
		t.Fatal("scope on an unmanaged context must be inert and return the context unchanged")
	}

	if _, err := Acquire(sctx, r.open); !errors.Is(err, ErrUnmanaged) {
		t.Fatalf("inert scope: got %v, want ErrUnmanaged", err)
	}

	wantEvents(t, tr)
}

func TestStandardContextBehaviourIsPreserved(t *testing.T) {
	type key struct{}

	parent, cancel := context.WithCancelCause(context.WithValue(bg(), key{}, "v"))
	ctx, e := Begin(parent)
	sctx, s := OpenScope(ctx)

	if sctx.Value(key{}) != "v" || ctx.Value(key{}) != "v" {
		t.Fatal("user values must pass through")
	}

	if ctx.Done() != parent.Done() || sctx.Done() != parent.Done() {
		t.Fatal("cancellation channel must be the parent's own")
	}

	fired := make(chan struct{})
	stop := context.AfterFunc(sctx, func() { close(fired) })

	defer stop()

	cause := errors.New("why")
	cancel(cause)
	<-fired

	if !errors.Is(sctx.Err(), context.Canceled) || context.Cause(sctx) != cause {
		t.Fatal("error and cause must propagate")
	}

	_ = s.End()
	_ = e.Abort()

	// A dead authority is still an ordinary context.
	if sctx.Value(key{}) != "v" || !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("ended authority must remain a valid context")
	}
}

func TestLimitRefusesBeforeOpen(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg(), WithLimit(2))
	a, b, c := newRes(tr, "a"), newRes(tr, "b"), newRes(tr, "c")

	ga := mustAcquire(t, ctx, a)
	mustAcquire(t, ctx, b)

	if _, err := Acquire(ctx, c.open); !errors.Is(err, ErrLimit) {
		t.Fatalf("got %v, want ErrLimit", err)
	}

	if c.opened.Load() != 0 {
		t.Fatal("factory ran at capacity")
	}

	// A scope shares the execution's limit; a nested indirect acquisition is
	// refused before the factory as well.
	if err := RunScope(ctx, func(sctx context.Context) error {
		_, err := Acquire(sctx, c.open)

		return err
	}); !errors.Is(err, ErrLimit) || c.opened.Load() != 0 {
		t.Fatalf("scoped acquisition at capacity: %v, opened %d", err, c.opened.Load())
	}

	// Capacity returns only after the release has run.
	if err := ga.Release(); err != nil {
		t.Fatal(err)
	}

	mustAcquire(t, ctx, c)

	if st := e.Stats(); st.Refused != 2 || st.Charged != 2 || st.Peak != 2 {
		t.Fatalf("stats %+v", st)
	}

	if err := e.Abort(); err != nil {
		t.Fatal(err)
	}

	wantEvents(t, tr,
		"open:a", "open:b", "release:a", "released:a", "open:c",
		"release:c", "released:c", "release:b", "released:b")
}

func TestExecutionExpiryAndStaleContextAfterReuse(t *testing.T) {
	tr := new(trace)
	parent := bg()

	ctx1, e1 := Begin(parent)
	stale := context.WithValue(ctx1, "k", "v") // retained derivation
	r1 := newRes(tr, "r1")
	mustAcquire(t, ctx1, r1)

	res1, err := e1.Handoff()
	if err != nil {
		t.Fatal(err)
	}

	// The same VM starts another execution on the same parent.
	ctx2, e2 := Begin(parent)
	late := newRes(tr, "late")

	for _, ctx := range []context.Context{ctx1, stale} {
		if _, err := Acquire(ctx, late.open); !errors.Is(err, ErrExpired) {
			t.Fatalf("stale context: got %v, want ErrExpired", err)
		}

		if _, err := Transfer(ctx, late.release); !errors.Is(err, ErrExpired) {
			t.Fatalf("stale transfer: got %v, want ErrExpired", err)
		}

		if _, s := OpenScope(ctx); s.Opened() {
			t.Fatal("a scope must not open on an expired authority")
		}
	}

	if late.opened.Load() != 0 || late.closes.Load() != 0 {
		t.Fatal("stale authority reached the factory or the release")
	}

	if st := e2.Stats(); st != (Stats{}) {
		t.Fatalf("second execution was charged by a stale context: %+v", st)
	}

	if st := res1.Stats(); st.Live != 1 || st.Charged != 1 {
		t.Fatalf("first result was disturbed: %+v", st)
	}

	_ = ctx2
	_ = e2.Abort()

	if !r1.live() {
		t.Fatal("first result's duty must survive the second execution")
	}

	if err := res1.Close(); err != nil || r1.closes.Load() != 1 {
		t.Fatalf("close: %v, closes %d", err, r1.closes.Load())
	}
}

// ---- cancellation (F2) ----

func TestWithoutCancelCannotBypassExecution(t *testing.T) {
	tr := new(trace)
	parent, cancel := context.WithCancel(bg())
	ctx, e := Begin(parent)

	defer e.Abort()

	detached := context.WithoutCancel(ctx)
	cancel()

	if detached.Err() != nil {
		t.Fatal("WithoutCancel must keep its ordinary Go meaning")
	}

	r := newRes(tr, "r")

	if _, err := Acquire(detached, r.open); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}

	wantEvents(t, tr)
}

func TestNestedScopeCancellationRefusesDescendants(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	// The operation runs under its own cancelable context. The execution
	// stays active throughout.
	opCtx, cancelOp := context.WithCancelCause(ctx)
	sctx, s := OpenScope(opCtx)

	defer s.End()

	inner, innerScope := OpenScope(context.WithoutCancel(sctx))
	defer innerScope.End()

	detached := context.WithoutCancel(inner)

	why := errors.New("operation abandoned")
	cancelOp(why)

	if detached.Err() != nil || inner.Err() != nil {
		t.Fatal("derived contexts must keep ordinary Go semantics")
	}

	r := newRes(tr, "r")

	for name, c := range map[string]context.Context{"scope": sctx, "nested": inner, "detached": detached} {
		_, err := Acquire(c, r.open)
		if !errors.Is(err, context.Canceled) || !errors.Is(err, why) {
			t.Fatalf("%s: got %v, want cancellation with cause", name, err)
		}
	}

	if r.opened.Load() != 0 {
		t.Fatal("factory ran under a canceled enclosing scope")
	}

	// The execution itself still admits.
	mustAcquire(t, ctx, newRes(tr, "exec"))
}

func TestCancellationDuringFactoryRollsBack(t *testing.T) {
	tr := new(trace)
	parent, cancel := context.WithCancel(bg())
	ctx, e := Begin(parent)
	r := newRes(tr, "r")

	_, err := Acquire(ctx, func(c context.Context) (*res, func() error, error) {
		v, rel, err := r.open(c)
		cancel()

		return v, rel, err
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}

	if r.closes.Load() != 1 {
		t.Fatal("a resource opened by a factory that lost admission must be rolled back")
	}

	if st := e.Stats(); st.Charged != 0 || st.Rollbacks != 1 || st.Live != 0 {
		t.Fatalf("stats %+v", st)
	}

	_ = e.Abort()
	wantNoDouble(t, tr)
}

// ---- private scopes ----

func TestScopeIsPrivateAndPublishSurvives(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())
	pub, priv, kept := newRes(tr, "pub"), newRes(tr, "priv"), newRes(tr, "kept")

	mustAcquire(t, ctx, pub)

	boom := errors.New("setter failed")

	err := RunScope(ctx, func(sctx context.Context) error {
		mustAcquire(t, sctx, priv)

		g := mustAcquire(t, sctx, kept)
		if err := g.Publish(); err != nil {
			return err
		}

		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}

	if priv.closes.Load() != 1 || !kept.live() || !pub.live() {
		t.Fatal("scope exit must release exactly its unpublished duty")
	}

	if st := e.Stats(); st.Charged != 2 || st.Private != 0 {
		t.Fatalf("stats %+v", st)
	}

	res, err := e.Handoff()
	if err != nil {
		t.Fatal(err)
	}

	if !kept.live() || !pub.live() {
		t.Fatal("publications must survive handoff")
	}

	if err := res.Close(); err != nil {
		t.Fatal(err)
	}

	wantEvents(t, tr,
		"open:pub", "open:priv", "open:kept",
		"release:priv", "released:priv",
		"release:kept", "released:kept",
		"release:pub", "released:pub")
}

func TestPublishSurvivesPanic(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())
	kept, priv := newRes(tr, "kept"), newRes(tr, "priv")

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic must continue")
			}
		}()

		_ = RunScope(ctx, func(sctx context.Context) error {
			g := mustAcquire(t, sctx, kept)
			_ = g.Publish()
			mustAcquire(t, sctx, priv)

			panic("setter panicked")
		})
	}()

	if !kept.live() || priv.closes.Load() != 1 {
		t.Fatal("publication must survive the panic and private work must end with it")
	}

	_ = e.Abort()
	wantNoDouble(t, tr)
}

func TestRetainedExpiredScopeRefusesBeforeOpen(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	var retained context.Context

	_ = RunScope(ctx, func(sctx context.Context) error {
		retained = context.WithValue(sctx, "k", "v")

		return nil
	})

	r := newRes(tr, "r")

	if _, err := Acquire(retained, r.open); !errors.Is(err, ErrExpired) {
		t.Fatalf("got %v, want ErrExpired", err)
	}

	if _, err := Transfer(retained, r.release); !errors.Is(err, ErrExpired) {
		t.Fatalf("transfer: got %v, want ErrExpired", err)
	}

	// A scope opened under the ended scope is equally dead: an expired
	// scope cannot be used to reach the still-active execution.
	inner, s := OpenScope(retained)
	if s.Opened() {
		t.Fatal("scope opened under an ended scope")
	}

	if _, err := Acquire(inner, r.open); !errors.Is(err, ErrExpired) {
		t.Fatalf("nested: got %v, want ErrExpired", err)
	}

	wantEvents(t, tr)

	// The execution is unaffected.
	mustAcquire(t, ctx, r)
}

func TestLazyAcquisitionThroughOpenScope(t *testing.T) {
	// A cursor may open lazily, after Iterate returned, through the context
	// Iterate received. The scope is still open, so the duty is private to
	// the traversal and ends with it.
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	var holder struct{ scope Scope }

	iterCtx := holder.scope.Open(ctx) // what Iterate receives and retains

	if holder.scope.Used() {
		t.Fatal("scope must be idle after an Iterate that acquired nothing")
	}

	cursor := newRes(tr, "cursor")
	mustAcquire(t, iterCtx, cursor) // first Next opens lazily

	row := newRes(tr, "row")
	mustAcquire(t, ctx, row) // a row acquired through Next's context

	if err := holder.scope.End(); err != nil {
		t.Fatal(err)
	}

	if cursor.closes.Load() != 1 {
		t.Fatal("lazily opened cursor must end with the traversal")
	}

	if !row.live() {
		t.Fatal("an independently acquired row must outlive its cursor")
	}

	wantEvents(t, tr, "open:cursor", "open:row", "release:cursor", "released:cursor")
}

func TestConcurrentUnrelatedAcquisitionIsNotCaptured(t *testing.T) {
	// While one traversal is being initialized, another goroutine of the
	// same execution acquires through the execution context. Attribution is
	// by context, so the traversal can neither capture nor release it.
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	inIterate := make(chan struct{})
	otherDone := make(chan struct{})
	cursor, other := newRes(tr, "cursor"), newRes(tr, "other")

	var wg sync.WaitGroup

	wg.Add(1)

	go func() {
		defer wg.Done()
		<-inIterate
		mustAcquire(t, ctx, other)
		close(otherDone)
	}()

	sctx, s := OpenScope(ctx)

	// Iterate: acquire, then let the unrelated acquisition land strictly
	// inside the initialization window, before and after our own.
	mustAcquire(t, sctx, cursor)
	close(inIterate)
	<-otherDone
	mustAcquire(t, sctx, newRes(tr, "cursor2"))

	if err := s.End(); err != nil {
		t.Fatal(err)
	}

	wg.Wait()

	if cursor.closes.Load() != 1 {
		t.Fatal("the traversal's own duty must end with it")
	}

	if !other.live() {
		t.Fatal("an unrelated concurrent acquisition was captured by the traversal")
	}

	if st := e.Stats(); st.Live != 1 || st.Charged != 1 {
		t.Fatalf("stats %+v", st)
	}
}

func TestNestedAndSiblingScopesAreIsolated(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	outerCtx, outer := OpenScope(ctx)
	a := newRes(tr, "outer")
	mustAcquire(t, outerCtx, a)

	innerCtx, inner := OpenScope(outerCtx)
	b := newRes(tr, "inner")
	mustAcquire(t, innerCtx, b)

	siblingCtx, sibling := OpenScope(ctx)
	c := newRes(tr, "sibling")
	mustAcquire(t, siblingCtx, c)

	if err := inner.End(); err != nil {
		t.Fatal(err)
	}

	if b.closes.Load() != 1 || !a.live() || !c.live() {
		t.Fatal("ending the inner scope must release only its own duty")
	}

	if err := outer.End(); err != nil {
		t.Fatal(err)
	}

	if a.closes.Load() != 1 || !c.live() {
		t.Fatal("ending the outer scope must not touch its sibling")
	}

	_ = sibling.End()
	wantNoDouble(t, tr)
}

func TestOuterEndSettlesAbandonedInnerScopesFirst(t *testing.T) {
	// A caught failure leaves an inner guard open. Ending the enclosing
	// guard settles it first, newest first, before the outer duties.
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	outerCtx, outer := OpenScope(ctx)
	mustAcquire(t, outerCtx, newRes(tr, "outer"))

	in1, _ := OpenScope(outerCtx)
	mustAcquire(t, in1, newRes(tr, "in1"))

	in2, abandoned := OpenScope(in1)
	mustAcquire(t, in2, newRes(tr, "in2"))

	if err := outer.End(); err != nil {
		t.Fatal(err)
	}

	wantEvents(t, tr,
		"open:outer", "open:in1", "open:in2",
		"release:in2", "released:in2",
		"release:in1", "released:in1",
		"release:outer", "released:outer")

	if _, err := Acquire(in2, newRes(tr, "late").open); !errors.Is(err, ErrExpired) {
		t.Fatalf("abandoned inner scope must be dead: %v", err)
	}

	if err := abandoned.End(); err != nil {
		t.Fatal(err)
	}

	wantNoDouble(t, tr)

	if st := e.Stats(); st.Charged != 0 || st.Private != 0 {
		t.Fatalf("stats %+v", st)
	}
}

// ---- destination construction (F5) ----

func TestCommitPromotesDestinationOnSuccess(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())
	dst, scratch := newRes(tr, "dst"), newRes(tr, "scratch")

	bctx, build := OpenScope(ctx)
	mustAcquire(t, bctx, dst)

	// Provider-local scratch belongs to a scope of the provider's own.
	_ = RunScope(bctx, func(pctx context.Context) error {
		mustAcquire(t, pctx, scratch)

		return nil
	})

	if err := build.Commit(); err != nil {
		t.Fatal(err)
	}

	if !dst.live() || scratch.closes.Load() != 1 {
		t.Fatal("commit must keep the destination and nothing else")
	}

	if st := e.Stats(); st.Charged != 1 || st.Private != 0 {
		t.Fatalf("stats %+v", st)
	}

	// The committed scope is over: it admits nothing more.
	if _, err := Acquire(bctx, newRes(tr, "late").open); !errors.Is(err, ErrExpired) {
		t.Fatalf("got %v, want ErrExpired", err)
	}

	res, _ := e.Handoff()
	if !dst.live() {
		t.Fatal("a committed destination is a publication")
	}

	_ = res.Close()
	wantNoDouble(t, tr)
}

func TestFailedPopulationRollsBackPromptly(t *testing.T) {
	for _, mode := range []string{"error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			tr := new(trace)
			ctx, e := Begin(bg())
			dst := newRes(tr, "dst")
			boom := errors.New("append failed")

			build := func() (err error) {
				bctx, scope := OpenScope(ctx)
				committed := false

				defer func() {
					if !committed {
						err = join(err, scope.End())
					}
				}()

				mustAcquire(t, bctx, dst)
				tr.add("partial-mutation")

				if mode == "panic" {
					panic(boom)
				}

				if true {
					return boom
				}

				committed = true

				return scope.Commit()
			}

			func() {
				defer func() { _ = recover() }()

				_ = build()
			}()

			// Promptly: before the execution's terminal, not at it.
			if dst.closes.Load() != 1 {
				t.Fatal("unpublished backing must be released when population fails")
			}

			if !e.Active() {
				t.Fatal("execution must still be active")
			}

			if st := e.Stats(); st.Charged != 0 {
				t.Fatalf("capacity not returned: %+v", st)
			}

			_ = e.Abort()
			wantEvents(t, tr, "open:dst", "partial-mutation", "release:dst", "released:dst")
		})
	}
}

func TestCommitIntoEndedParentReleases(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())

	defer e.Abort()

	outerCtx, outer := OpenScope(ctx)
	bctx, build := OpenScope(outerCtx)
	dst := newRes(tr, "dst")
	mustAcquire(t, bctx, dst)

	// The enclosing operation ends first; it settles the nested scope.
	_ = outer.End()

	if dst.closes.Load() != 1 {
		t.Fatal("the enclosing end must settle the nested destination")
	}

	if err := build.Commit(); err != nil {
		t.Fatalf("commit after settlement must be inert: %v", err)
	}

	wantNoDouble(t, tr)
}

// ---- factories, transfer and release ----

func TestFactoryOutcomes(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg(), WithLimit(1))

	defer e.Abort()

	boom := errors.New("dial failed")

	// Error without a release action: the factory cleaned up itself.
	if _, err := Acquire(ctx, func(context.Context) (int, func() error, error) {
		return 0, nil, boom
	}); !errors.Is(err, boom) {
		t.Fatal(err)
	}

	// Error with a release action: it is the rollback.
	r := newRes(tr, "half-open")
	if _, err := Acquire(ctx, func(c context.Context) (*res, func() error, error) {
		v, rel, _ := r.open(c)

		return v, rel, boom
	}); !errors.Is(err, boom) || r.closes.Load() != 1 {
		t.Fatalf("got %v, closes %d", err, r.closes.Load())
	}

	// Success without a release action is refused; nothing is inferred.
	if _, err := Acquire(ctx, func(context.Context) (*res, func() error, error) {
		return newRes(tr, "closable-looking"), nil, nil
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}

	// A panicking factory returns its slot and keeps panicking.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic must continue")
			}
		}()

		_, _ = Acquire(ctx, func(context.Context) (int, func() error, error) { panic("factory") })
	}()

	if st := e.Stats(); st.Charged != 0 || st.Live != 0 {
		t.Fatalf("slots leaked: %+v", st)
	}

	// The limit of one is intact.
	mustAcquire(t, ctx, newRes(tr, "ok"))
}

func TestTransferRefusalLeavesCustodyWithCaller(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg(), WithLimit(1))
	held := newRes(tr, "held")
	mustAcquire(t, ctx, held)

	already := newRes(tr, "already-open")
	_, _, _ = already.open(ctx) // opened by its owner, outside the protocol

	if _, err := Transfer(ctx, already.release); !errors.Is(err, ErrLimit) {
		t.Fatalf("got %v, want ErrLimit", err)
	}

	if _, err := Transfer(ctx, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}

	if already.closes.Load() != 0 {
		t.Fatal("a refused transfer must not release the resource")
	}

	_ = e.Abort()

	if already.closes.Load() != 0 {
		t.Fatal("a refused transfer must leave no duty behind")
	}

	// Accepted transfer: the protocol now owns the one release.
	ctx2, e2 := Begin(bg())

	g, err := Transfer(ctx2, already.release)
	if err != nil || !g.Live() {
		t.Fatalf("transfer: %v", err)
	}

	_ = e2.Abort()

	if already.closes.Load() != 1 {
		t.Fatalf("closes %d, want 1", already.closes.Load())
	}

	wantNoDouble(t, tr)
}

func TestReleaseIsAttemptedExactlyOnce(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())
	r := newRes(tr, "r")
	g := mustAcquire(t, ctx, r)

	var wg sync.WaitGroup

	for range 16 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_ = g.Release()
		}()
	}

	wg.Add(1)

	go func() {
		defer wg.Done()

		_ = e.Abort()
	}()

	wg.Wait()

	if r.closes.Load() != 1 {
		t.Fatalf("release attempts: %d, want 1", r.closes.Load())
	}

	if err := g.Publish(); !errors.Is(err, ErrSettled) {
		t.Fatalf("publish on a settled duty: %v", err)
	}

	wantNoDouble(t, tr)
}

func TestReleaseFaultsAreIsolated(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())
	a, b, c := newRes(tr, "a"), newRes(tr, "b"), newRes(tr, "c")
	b.panics = "release exploded"
	c.fail = errors.New("release failed")

	mustAcquire(t, ctx, a)
	mustAcquire(t, ctx, b)
	mustAcquire(t, ctx, c)

	err := e.Abort()

	var cp *CleanupPanic
	if !errors.As(err, &cp) || !errors.Is(err, c.fail) {
		t.Fatalf("got %v, want both cleanup faults", err)
	}

	for _, r := range []*res{a, b, c} {
		if r.closes.Load() != 1 {
			t.Fatalf("%s: %d release attempts", r.name, r.closes.Load())
		}
	}

	if !before(tr, "release:c", "release:b") || !before(tr, "release:b", "release:a") {
		t.Fatalf("drain must run in reverse acceptance order: %v", tr.list())
	}
}

// ---- result (F6) ----

func TestResultInheritsPolicyAfterAcquisitionFreeExecution(t *testing.T) {
	tr := new(trace)

	DefaultLimit = 1
	ctx, e := Begin(bg())
	_ = ctx

	// The mutable default changes while the result is outstanding, and the
	// VM runs something else.
	DefaultLimit = 0

	defer func() { DefaultLimit = 0 }()

	var r Result

	if err := e.HandoffInto(&r); err != nil {
		t.Fatal(err)
	}

	if r.Owns() {
		t.Fatal("an acquisition-free execution must hand off no account")
	}

	if r.Limit() != 1 {
		t.Fatalf("result limit %d, want the execution's own 1", r.Limit())
	}

	_, other := Begin(bg()) // VM reuse
	defer other.Abort()

	cctx, end, err := r.Conversion(bg())
	if err != nil {
		t.Fatal(err)
	}

	first, second := newRes(tr, "first"), newRes(tr, "second")
	mustAcquire(t, cctx, first) // the result's first record ever

	if _, err := Acquire(cctx, second.open); !errors.Is(err, ErrLimit) {
		t.Fatalf("conversion must admit against the original limit: %v", err)
	}

	if second.opened.Load() != 0 {
		t.Fatal("factory ran past the inherited limit")
	}

	if err := r.Close(); !errors.Is(err, ErrBusy) {
		t.Fatalf("close during conversion: %v, want ErrBusy", err)
	}

	if err := end(); err != nil {
		t.Fatal(err)
	}

	if _, err := Acquire(cctx, second.open); !errors.Is(err, ErrExpired) {
		t.Fatalf("conversion authority after its end: %v", err)
	}

	if _, _, err := r.Conversion(bg()); !errors.Is(err, ErrBusy) {
		t.Fatalf("second conversion: %v, want ErrBusy", err)
	}

	if !first.live() {
		t.Fatal("a duty accepted during conversion stays until the result closes")
	}

	if err := r.Close(); err != nil || first.closes.Load() != 1 {
		t.Fatalf("close: %v", err)
	}

	if err := r.Close(); err != nil {
		t.Fatal("repeated close must be inert")
	}

	if _, _, err := r.Conversion(bg()); !errors.Is(err, ErrExpired) {
		t.Fatalf("conversion after close: %v, want ErrExpired", err)
	}

	wantNoDouble(t, tr)
}

func TestConversionPrivateWorkEndsWithConversion(t *testing.T) {
	tr := new(trace)
	ctx, e := Begin(bg())
	page := newRes(tr, "page")
	mustAcquire(t, ctx, page)

	r, _ := e.Handoff()
	cctx, end, _ := r.Conversion(bg())

	sctx, _ := OpenScope(cctx) // an encoder leaves its guard open
	buf := newRes(tr, "buffer")
	mustAcquire(t, sctx, buf)

	if err := end(); err != nil {
		t.Fatal(err)
	}

	if buf.closes.Load() != 1 || !page.live() {
		t.Fatal("conversion end must settle private work and keep publications")
	}

	_ = r.Close()
	wantEvents(t, tr, "open:page", "open:buffer",
		"release:buffer", "released:buffer", "release:page", "released:page")
}

func TestIndependentResultsCloseInEitherOrder(t *testing.T) {
	tr := new(trace)

	mk := func(name string) (*Result, *res) {
		ctx, e := Begin(bg())
		r := newRes(tr, name)
		mustAcquire(t, ctx, r)
		out, _ := e.Handoff()

		return out, r
	}

	r1, a := mk("a")
	r2, b := mk("b")

	_ = r1.Close()

	if a.closes.Load() != 1 || !b.live() {
		t.Fatal("closing one result must not touch another")
	}

	_ = r2.Close()
	wantNoDouble(t, tr)
}

// ---- stress ----

func TestConcurrentAcquireAndTerminal(t *testing.T) {
	for round := range 300 {
		var opened, closed atomic.Int64

		ctx, e := Begin(bg())
		open := func(context.Context) (int, func() error, error) {
			opened.Add(1)

			return 1, func() error { closed.Add(1); return nil }, nil
		}

		var wg sync.WaitGroup

		for range 4 {
			wg.Add(1)

			go func() {
				defer wg.Done()

				for range 8 {
					_, _ = Acquire(ctx, open)

					_ = RunScope(ctx, func(sctx context.Context) error {
						_, _ = Acquire(sctx, open)

						return nil
					})
				}
			}()
		}

		var r Result

		if round%2 == 0 {
			_ = e.HandoffInto(&r)
		} else {
			_ = e.Abort()
		}

		wg.Wait()
		_ = r.Close()

		if opened.Load() != closed.Load() {
			t.Fatalf("round %d: %d opened, %d closed", round, opened.Load(), closed.Load())
		}

		if c := ctx.(*authority); c.acct.Load() != nil {
			t.Fatalf("round %d: sealed execution still reaches an account", round)
		}
	}
}

func TestIdleEndIsExactAgainstConcurrentReservation(t *testing.T) {
	// End on an idle scope is one compare-and-swap. A reservation racing
	// with it must either be refused before its factory, or be fully
	// released by that End or by an End that waited for it. This is the
	// undirected version: the two directed orders are tested deterministically
	// in exactness_test.go. The outcome distribution is logged.
	var accepted, refused int

	defer func() { t.Logf("accepted %d, refused %d", accepted, refused) }()

	for round := range 2000 {
		ctx, e := Begin(bg())
		sctx, s := OpenScope(ctx)

		var opened, closed atomic.Int32

		start := make(chan struct{})
		done := make(chan error, 1)

		go func() {
			<-start

			_, err := Acquire(sctx, func(context.Context) (int, func() error, error) {
				opened.Add(1)

				return 1, func() error { closed.Add(1); return nil }, nil
			})
			done <- err
		}()

		close(start)

		// Vary who gets ahead.
		for range round % 4 {
			runtime.Gosched()
		}

		if err := s.End(); err != nil {
			t.Fatal(err)
		}

		// End has returned. Whatever the acquisition did, nothing opened
		// through the scope may still be open once it has returned too.
		err := <-done

		if err == nil {
			accepted++
		} else {
			refused++
		}

		switch {
		case err == nil:
			// Admitted before the seal: End took the slow path and
			// released it, or the scope was still open when it committed
			// and a later End must release it.
			_ = s.End()

			if closed.Load() != 1 {
				// Committed after End returned idle: forbidden.
				if st := e.Stats(); st.Live != 0 {
					t.Fatalf("round %d: duty accepted by an ended scope", round)
				}
			}
		case errors.Is(err, ErrExpired):
			if opened.Load() != closed.Load() {
				t.Fatalf("round %d: refused acquisition left a resource open", round)
			}
		default:
			t.Fatalf("round %d: %v", round, err)
		}

		if st := e.Stats(); st.Charged != 0 || st.Private != 0 {
			t.Fatalf("round %d: scope left bookkeeping behind: %+v", round, st)
		}

		_ = e.Abort()

		if opened.Load() != closed.Load() {
			t.Fatalf("round %d: %d opened, %d closed", round, opened.Load(), closed.Load())
		}
	}
}

func TestChurnLeavesNoBookkeeping(t *testing.T) {
	ctx, e := Begin(bg())

	defer e.Abort()

	open := func(context.Context) (int, func() error, error) {
		return 1, func() error { return nil }, nil
	}

	keep, _, _ := AcquireGrant(ctx, open)
	_ = keep

	for range 200_000 {
		_, g, err := AcquireGrant(ctx, open)
		if err != nil {
			t.Fatal(err)
		}

		_ = g.Release()

		_ = RunScope(ctx, func(sctx context.Context) error {
			_, err := Acquire(sctx, open)

			return err
		})
	}

	st := e.Stats()
	if st.Live != 1 || st.Charged != 1 || st.Private != 0 || st.Peak > 2 {
		t.Fatalf("stats after churn: %+v", st)
	}

	// The ledger holds exactly the one live record.
	a := ctx.(*authority).acct.Load()
	n := 0

	for g := a.head; g != nil; g = g.next {
		n++
	}

	if n != 1 || a.sets != nil {
		t.Fatalf("ledger holds %d records and sets=%v", n, a.sets != nil)
	}
}
