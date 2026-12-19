package own

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

type (
	world struct {
		opens  atomic.Int64
		closes atomic.Int64
		order  []string
		mu     sync.Mutex
	}

	res struct {
		w        *world
		closeErr error
		name     string
		closed   atomic.Int32
		panics   bool
	}
)

func (w *world) open(name string) func(context.Context) (*res, error) {
	return func(context.Context) (*res, error) {
		w.opens.Add(1)

		return &res{w: w, name: name}, nil
	}
}

func (w *world) active() int64 { return w.opens.Load() - w.closes.Load() }

func (r *res) Close() error {
	r.closed.Add(1)
	r.w.closes.Add(1)
	r.w.mu.Lock()
	r.w.order = append(r.w.order, r.name)
	r.w.mu.Unlock()

	if r.panics {
		panic("close " + r.name)
	}

	return r.closeErr
}

func mustAcquire(t *testing.T, ctx context.Context, w *world, name string) (*res, Grant) {
	t.Helper()

	r, g, err := AcquireGrant(ctx, w.open(name))
	if err != nil {
		t.Fatalf("acquire %s: %v", name, err)
	}

	return r, g
}

func TestAuthorityIsOneSmallAllocation(t *testing.T) {
	if got := unsafe.Sizeof(authority{}); got != 48 {
		t.Fatalf("authority is %d bytes, want 48", got)
	}

	parent := context.Background()

	allocs := testing.AllocsPerRun(100, func() {
		ctx, e := Begin(parent)
		_ = ctx
		_ = e.Abort()
	})
	if allocs != 1 {
		t.Fatalf("Begin+Abort allocated %v objects, want 1", allocs)
	}
}

func TestUnmanagedContextIsRefusedWithoutOpening(t *testing.T) {
	w := &world{}

	for name, ctx := range map[string]context.Context{
		"background": context.Background(),
		"replaced":   context.WithValue(context.Background(), "k", "v"),
	} {
		if _, err := Acquire(ctx, w.open(name)); !errors.Is(err, ErrUnmanaged) {
			t.Fatalf("%s: got %v, want ErrUnmanaged", name, err)
		}
	}

	if w.opens.Load() != 0 {
		t.Fatalf("unmanaged acquisition started %d factories", w.opens.Load())
	}

	if _, err := Adopt(context.Background(), &res{w: w}); !errors.Is(err, ErrUnmanaged) {
		t.Fatalf("adopt: got %v", err)
	}
}

func TestStandaloneIsExplicitAndCallerOwned(t *testing.T) {
	w := &world{}
	ctx, done := Standalone(context.Background())
	mustAcquire(t, ctx, w, "a")

	if w.active() != 1 {
		t.Fatalf("active %d", w.active())
	}

	if err := done(); err != nil || w.active() != 0 {
		t.Fatalf("done: %v active %d", err, w.active())
	}

	if _, err := Acquire(ctx, w.open("late")); !errors.Is(err, ErrExpired) {
		t.Fatalf("after disposal: %v", err)
	}
}

func TestLimitRefusesBeforeFactoryEntry(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background(), WithLimit(2))
	mustAcquire(t, ctx, w, "a")
	_, g := mustAcquire(t, ctx, w, "b")

	if _, err := Acquire(ctx, w.open("c")); !errors.Is(err, ErrLimit) {
		t.Fatalf("got %v, want ErrLimit", err)
	}

	if w.opens.Load() != 2 {
		t.Fatalf("factory started at capacity: %d opens", w.opens.Load())
	}

	// Early settlement restores capacity; a nested scope shares the account.
	if err := g.Release(); err != nil {
		t.Fatal(err)
	}

	err := Scope(ctx, func(sctx context.Context) error {
		mustAcquire(t, sctx, w, "c")

		_, err := Acquire(sctx, w.open("d"))

		return err
	})
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("scope at capacity: %v", err)
	}

	st := e.Stats()
	if st.Refused != 2 || st.Peak != 2 || st.Charged != 1 {
		t.Fatalf("stats %+v", st)
	}

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatalf("abort: %v active %d", err, w.active())
	}
}

func TestFactoryFailureAndPanicRestoreCapacity(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background(), WithLimit(1))
	boom := errors.New("boom")

	_, err := Acquire(ctx, func(context.Context) (*res, error) { return nil, boom })
	if err != boom {
		t.Fatalf("factory error must come back unchanged, got %#v", err)
	}

	// Output returned together with an error is rolled back.
	partial := &res{w: w, name: "partial"}
	w.opens.Add(1)

	_, err = Acquire(ctx, func(context.Context) (*res, error) { return partial, boom })
	if !errors.Is(err, boom) || partial.closed.Load() != 1 {
		t.Fatalf("partial: %v closed %d", err, partial.closed.Load())
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("factory panic was swallowed")
			}
		}()

		_, _ = Acquire(ctx, func(context.Context) (*res, error) { panic("factory") })
	}()

	var typedNil *res

	if _, err := Acquire(ctx, func(context.Context) (*res, error) { return typedNil, nil }); !errors.Is(err, ErrInvalid) {
		t.Fatalf("typed nil: %v", err)
	}

	if st := e.Stats(); st.Charged != 0 || st.Rollbacks != 1 {
		t.Fatalf("stats %+v", st)
	}

	mustAcquire(t, ctx, w, "ok")

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatalf("abort: %v active %d", err, w.active())
	}
}

func TestSealedAuthorityRefusesEveryRetainedContext(t *testing.T) {
	w := &world{}
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()

	ctx, e := Begin(parent)
	retained := []context.Context{
		ctx,
		context.WithValue(ctx, "k", 1),
		context.WithoutCancel(ctx),
	}
	child, stop := context.WithTimeout(ctx, time.Hour)
	defer stop()

	retained = append(retained, child)
	mustAcquire(t, ctx, w, "a")

	r, err := e.Handoff()
	if err != nil {
		t.Fatal(err)
	}

	for i, c := range retained {
		if _, err := Acquire(c, w.open("late")); !errors.Is(err, ErrExpired) {
			t.Fatalf("retained %d: %v", i, err)
		}

		if Managed(c) {
			t.Fatalf("retained %d still managed", i)
		}
	}

	if w.opens.Load() != 1 || r.Stats().Charged != 1 {
		t.Fatalf("late work touched the result: opens %d stats %+v", w.opens.Load(), r.Stats())
	}

	if err := r.Close(); err != nil || w.active() != 0 {
		t.Fatalf("close: %v active %d", err, w.active())
	}
}

func TestDerivedContextsCannotBypassExecutionCancellation(t *testing.T) {
	w := &world{}
	cause := errors.New("stop")
	parent, cancel := context.WithCancelCause(context.Background())
	ctx, e := Begin(parent)

	derived := map[string]context.Context{
		"value":         context.WithValue(ctx, "k", 1),
		"withoutCancel": context.WithoutCancel(ctx),
	}
	deadline, stop := context.WithDeadline(context.WithoutCancel(ctx), time.Now().Add(time.Hour))
	defer stop()

	derived["freshDeadline"] = deadline

	for name, c := range derived {
		if _, err := Acquire(c, w.open(name)); err != nil {
			t.Fatalf("%s while active: %v", name, err)
		}
	}

	// A helper deadline restricts further while the execution is still live.
	expired, stop2 := context.WithTimeout(ctx, -time.Second)
	defer stop2()

	if _, err := Acquire(expired, w.open("expired")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired helper deadline: %v", err)
	}

	opens := w.opens.Load()
	cancel(cause)

	for name, c := range derived {
		_, err := Acquire(c, w.open(name))
		if !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
			t.Fatalf("%s after cancel: %v", name, err)
		}
	}

	if w.opens.Load() != opens {
		t.Fatal("factory ran after execution cancellation")
	}

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatalf("abort: %v active %d", err, w.active())
	}
}

func TestGoContextSemanticsArePreserved(t *testing.T) {
	type key struct{}

	cause := errors.New("cause")
	base := context.WithValue(context.Background(), key{}, "payload")
	parent, cancel := context.WithCancelCause(base)
	deadlineParent, stop := context.WithDeadline(parent, time.Now().Add(time.Hour))
	defer stop()

	ctx, e := Begin(deadlineParent)
	defer e.Abort()

	if ctx.Value(key{}) != "payload" {
		t.Fatal("parent value lost")
	}

	want, _ := deadlineParent.Deadline()
	if got, ok := ctx.Deadline(); !ok || !got.Equal(want) {
		t.Fatal("deadline lost")
	}

	if ctx.Done() != deadlineParent.Done() {
		t.Fatal("Done channel differs from the parent's")
	}

	fired := make(chan struct{})
	stopAfter := context.AfterFunc(ctx, func() { close(fired) })
	defer stopAfter()

	child, childCancel := context.WithCancel(ctx)
	defer childCancel()

	scoped, h := OpenScope(child)
	defer h.End()

	cancel(cause)

	select {
	case <-fired:
	case <-time.After(5 * time.Second):
		t.Fatal("AfterFunc did not fire")
	}

	for name, c := range map[string]context.Context{"exec": ctx, "child": child, "scope": scoped} {
		select {
		case <-c.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("%s not canceled", name)
		}

		if !errors.Is(c.Err(), context.Canceled) || context.Cause(c) != cause {
			t.Fatalf("%s: err %v cause %v", name, c.Err(), context.Cause(c))
		}
	}
}

func TestNestedExecutionHasIndependentCustody(t *testing.T) {
	w := &world{}
	outer, eo := Begin(context.Background(), WithLimit(1))
	mustAcquire(t, outer, w, "outer")

	inner, ei := Begin(outer, WithLimit(1))
	mustAcquire(t, inner, w, "inner") // innermost wins; outer is full

	ri, err := ei.Handoff()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Acquire(inner, w.open("late")); !errors.Is(err, ErrExpired) {
		t.Fatalf("sealed inner fell through to outer: %v", err)
	}

	if err := eo.Abort(); err != nil || w.active() != 1 {
		t.Fatalf("outer abort: %v active %d", err, w.active())
	}

	if err := ri.Close(); err != nil || w.active() != 0 {
		t.Fatalf("inner close: %v active %d", err, w.active())
	}
}

func TestScopeKeepsWorkPrivateUntilPublished(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())

	var (
		kept     *res
		retained context.Context
	)

	err := Scope(ctx, func(sctx context.Context) error {
		retained = sctx
		mustAcquire(t, sctx, w, "temp1")

		var g Grant
		kept, g = mustAcquire(t, sctx, w, "kept")
		mustAcquire(t, sctx, w, "temp2")

		return g.Publish()
	})
	if err != nil {
		t.Fatal(err)
	}

	if kept.closed.Load() != 0 || w.active() != 1 {
		t.Fatalf("published duty closed or temps leaked: active %d", w.active())
	}

	if got := fmt.Sprint(w.order); got != "[temp2 temp1]" {
		t.Fatalf("private release order %s", got)
	}

	if _, err := Acquire(retained, w.open("late")); !errors.Is(err, ErrExpired) {
		t.Fatalf("retained scope context: %v", err)
	}

	// The enclosing execution context is still valid.
	mustAcquire(t, ctx, w, "after")

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatalf("abort: %v", err)
	}
}

func TestScopeEndsOnErrorAndPanic(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())
	boom := errors.New("boom")

	err := Scope(ctx, func(sctx context.Context) error {
		mustAcquire(t, sctx, w, "a")

		return boom
	})
	if err != boom || w.active() != 0 {
		t.Fatalf("error exit: %#v active %d", err, w.active())
	}

	func() {
		defer func() { _ = recover() }()

		_ = Scope(ctx, func(sctx context.Context) error {
			mustAcquire(t, sctx, w, "b")
			panic("op")
		})
	}()

	if w.active() != 0 {
		t.Fatalf("panic exit leaked %d", w.active())
	}

	// Publication survives a later failure of the same operation.
	err = Scope(ctx, func(sctx context.Context) error {
		_, g := mustAcquire(t, sctx, w, "published")
		if err := g.Publish(); err != nil {
			return err
		}

		return boom
	})
	if err != boom || w.active() != 1 {
		t.Fatalf("publication lost on failure: %v active %d", err, w.active())
	}

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatal(err)
	}
}

func TestUnmanagedScopeIsInert(t *testing.T) {
	w := &world{}

	err := Scope(context.Background(), func(sctx context.Context) error {
		if sctx != context.Background() {
			t.Fatal("unmanaged scope changed the context")
		}

		_, err := Acquire(sctx, w.open("x"))

		return err
	})
	if !errors.Is(err, ErrUnmanaged) || w.opens.Load() != 0 {
		t.Fatalf("got %v opens %d", err, w.opens.Load())
	}
}

func TestBracketCapturesOnlyWhatTheCallAccepted(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())

	if h := e.Enter().Capture(); h.set != nil {
		t.Fatal("empty bracket allocated a set")
	}

	before, _ := mustAcquire(t, ctx, w, "before")

	b := Enter(ctx)
	cursor, _ := mustAcquire(t, ctx, w, "cursor")
	pinned, g := mustAcquire(t, ctx, w, "pinned")

	if err := g.Publish(); err != nil {
		t.Fatal(err)
	}

	h := b.Capture()
	row, _ := mustAcquire(t, ctx, w, "row") // after the bracket: published

	if err := h.End(); err != nil {
		t.Fatal(err)
	}

	if cursor.closed.Load() != 1 || before.closed.Load()+pinned.closed.Load()+row.closed.Load() != 0 {
		t.Fatalf("capture released the wrong duties: %v", w.order)
	}

	if err := h.End(); err != nil || cursor.closed.Load() != 1 {
		t.Fatal("second End was not inert")
	}

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatal(err)
	}

	if got := fmt.Sprint(w.order); got != "[cursor row pinned before]" {
		t.Fatalf("drain order %s", got)
	}
}

func TestReleaseIsIdempotentAndPanicsAreIsolated(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())
	closeErr := errors.New("close failed")

	first, g := mustAcquire(t, ctx, w, "first")
	failing, _ := mustAcquire(t, ctx, w, "failing")
	failing.closeErr = closeErr
	panicking, _ := mustAcquire(t, ctx, w, "panicking")
	panicking.panics = true

	if err := g.Release(); err != nil {
		t.Fatal(err)
	}

	if err := g.Release(); err != nil || first.closed.Load() != 1 || g.Live() {
		t.Fatal("repeated release")
	}

	if err := g.Publish(); !errors.Is(err, ErrSettled) {
		t.Fatalf("publish settled: %v", err)
	}

	err := e.Abort()

	var cp *CleanupPanic

	if !errors.Is(err, closeErr) || !errors.As(err, &cp) || len(cp.Stack) == 0 {
		t.Fatalf("abort error %v", err)
	}

	if failing.closed.Load() != 1 || panicking.closed.Load() != 1 {
		t.Fatal("a failing release stopped its siblings")
	}

	if st := e.Stats(); st != (Stats{}) {
		t.Fatalf("sealed execution still reaches its account: %+v", st)
	}
}

func TestAdoptLeavesCustodyOnRefusal(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background(), WithLimit(1))
	open := &res{w: w, name: "open"}

	g, err := Adopt(ctx, open)
	if err != nil || !g.Live() {
		t.Fatal(err)
	}

	second := &res{w: w, name: "second"}
	if _, err := Adopt(ctx, second); !errors.Is(err, ErrLimit) || second.closed.Load() != 0 {
		t.Fatalf("refused adopt: %v closed %d", err, second.closed.Load())
	}

	if err := e.Abort(); err != nil || open.closed.Load() != 1 || second.closed.Load() != 0 {
		t.Fatal("abort")
	}

	if _, err := Adopt(ctx, second); !errors.Is(err, ErrExpired) || second.closed.Load() != 0 {
		t.Fatalf("adopt after seal: %v", err)
	}
}

func TestResultsAreIndependentAndConversionInheritsTheAccount(t *testing.T) {
	w := &world{}
	ctx1, e1 := Begin(context.Background(), WithLimit(2))
	ctx2, e2 := Begin(context.Background(), WithLimit(2))
	a, _ := mustAcquire(t, ctx1, w, "a")
	b, _ := mustAcquire(t, ctx2, w, "b")
	r1, _ := e1.Handoff()
	r2, _ := e2.Handoff()

	// The old execution context has no rights; the conversion context does.
	if _, err := Acquire(ctx1, w.open("stale")); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}

	cctx, end, err := r1.Conversion(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	conv, _ := mustAcquire(t, cctx, w, "conv")

	if _, err := Acquire(cctx, w.open("over")); !errors.Is(err, ErrLimit) {
		t.Fatalf("conversion ignored the inherited limit: %v", err)
	}

	if err := r1.Close(); !errors.Is(err, ErrBusy) {
		t.Fatalf("close during conversion: %v", err)
	}

	if _, _, err := r1.Conversion(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("second conversion: %v", err)
	}

	end()

	if _, err := Acquire(cctx, w.open("late")); !errors.Is(err, ErrExpired) {
		t.Fatalf("conversion context after end: %v", err)
	}

	if conv.closed.Load() != 0 {
		t.Fatal("conversion duty ended before raw close")
	}

	// Disposing result 2 first leaves result 1 untouched, and the reverse.
	if err := r2.Close(); err != nil || b.closed.Load() != 1 || a.closed.Load() != 0 {
		t.Fatal("r2 close touched r1")
	}

	if err := r1.Close(); err != nil || a.closed.Load() != 1 || conv.closed.Load() != 1 {
		t.Fatal("r1 close")
	}

	if err := r1.Close(); err != nil || a.closed.Load() != 1 {
		t.Fatal("repeated close")
	}
}

func TestEmptyResultCanAcquireItsFirstRecordDuringConversion(t *testing.T) {
	w := &world{}
	_, e := Begin(context.Background(), WithLimit(1))
	r, err := e.Handoff()
	if err != nil {
		t.Fatal(err)
	}

	cctx, end, _ := r.Conversion(context.Background())
	mustAcquire(t, cctx, w, "first")

	if _, err := Acquire(cctx, w.open("second")); !errors.Is(err, ErrLimit) {
		t.Fatalf("limit lost on lazy account: %v", err)
	}

	func() {
		defer func() { _ = recover() }()
		defer end()
		panic("codec")
	}()

	if w.active() != 1 {
		t.Fatal("conversion duty lost on panic")
	}

	if err := r.Close(); err != nil || w.active() != 0 {
		t.Fatal(err)
	}
}

func TestInvocationControlsRevokeAtReturn(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())

	ictx, inv := WithInvocation(ctx)
	mustAcquire(t, ictx, w, "during")
	inv.End()

	if _, err := Acquire(ictx, w.open("late")); !errors.Is(err, ErrExpired) {
		t.Fatalf("C1 retained context: %v", err)
	}

	arena := NewArena(ctx)

	var retained []context.Context

	for i := 0; i < ArenaChunk+3; i++ {
		actx, ainv := arena.Next(ctx)
		mustAcquire(t, actx, w, "call")
		ainv.End()
		retained = append(retained, actx)
	}

	for i, c := range retained {
		if _, err := Acquire(c, w.open("late")); !errors.Is(err, ErrExpired) {
			t.Fatalf("C2 retained context %d: %v", i, err)
		}
	}

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatal(err)
	}
}

func TestHandoffEndsPrivateWorkLeftOpen(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())
	sctx, h := OpenScope(ctx)
	leaked, g := mustAcquire(t, sctx, w, "leaked")
	mustAcquire(t, ctx, w, "published")

	r, err := e.Handoff()
	if err != nil || leaked.closed.Load() != 1 {
		t.Fatalf("handoff: %v closed %d", err, leaked.closed.Load())
	}

	if err := g.Publish(); !errors.Is(err, ErrSettled) {
		t.Fatalf("late publish: %v", err)
	}

	if err := h.End(); err != nil || leaked.closed.Load() != 1 {
		t.Fatal("late scope end released twice")
	}

	if err := r.Close(); err != nil || w.active() != 0 {
		t.Fatal(err)
	}
}

// A dependent factory blocked while its parent's custodian is disposed.
func TestBlockedFactoryAtTerminal(t *testing.T) {
	for _, joinPolicy := range []bool{true, false} {
		t.Run(fmt.Sprintf("join=%v", joinPolicy), func(t *testing.T) {
			w := &world{}
			parentCtx, cancel := context.WithCancel(context.Background())
			ctx, e := Begin(parentCtx, WithLimit(2), WithJoin(joinPolicy))
			parent, _ := mustAcquire(t, ctx, w, "parent")

			entered := make(chan struct{})
			release := make(chan struct{})
			result := make(chan error, 1)

			var parentOpenAtRollback atomic.Bool

			go func() {
				_, err := Acquire(ctx, func(fctx context.Context) (*res, error) {
					w.opens.Add(1)
					close(entered)

					// A compliant factory observes cancellation.
					select {
					case <-fctx.Done():
					case <-release:
					}

					child := &res{w: w, name: "child"}
					parentOpenAtRollback.Store(parent.closed.Load() == 0)

					return child, nil
				})
				result <- err
			}()

			<-entered

			if st := e.Stats(); st.Charged != 2 {
				t.Fatalf("in-flight slot not charged: %+v", st)
			}

			done := make(chan error, 1)
			go func() { done <- e.Abort() }()

			if joinPolicy {
				select {
				case <-done:
					t.Fatal("drain did not wait for the in-flight factory")
				case <-time.After(50 * time.Millisecond):
				}

				cancel()
			} else {
				if err := <-done; err != nil || parent.closed.Load() != 1 {
					t.Fatalf("no-join drain: %v", err)
				}

				close(release)
			}

			err := <-result
			if joinPolicy {
				if !errors.Is(err, context.Canceled) && !errors.Is(err, ErrExpired) {
					t.Fatalf("worker: %v", err)
				}

				if derr := <-done; derr != nil {
					t.Fatal(derr)
				}

				if !parentOpenAtRollback.Load() {
					t.Fatal("parent was disposed under a compliant dependent factory")
				}
			} else {
				if !errors.Is(err, ErrExpired) {
					t.Fatalf("late worker: %v", err)
				}

				if parentOpenAtRollback.Load() {
					t.Fatal("expected the no-join policy to expose the dependency violation")
				}
			}

			if w.active() != 0 {
				t.Fatalf("leaked %d", w.active())
			}

			cancel()
		})
	}
}

func TestLateFactoryKeepsItsSlotThroughHandoff(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background(), WithLimit(1), WithJoin(false))
	entered := make(chan struct{})
	release := make(chan struct{})
	result := make(chan error, 1)

	go func() {
		_, err := Acquire(ctx, func(context.Context) (*res, error) {
			w.opens.Add(1)
			close(entered)
			<-release

			return &res{w: w, name: "late"}, nil
		})
		result <- err
	}()

	<-entered

	r, err := e.Handoff()
	if err != nil {
		t.Fatal(err)
	}

	cctx, end, _ := r.Conversion(context.Background())

	if _, err := Acquire(cctx, w.open("conv")); !errors.Is(err, ErrLimit) {
		t.Fatalf("conversion spent the late factory's slot: %v", err)
	}

	end()
	close(release)

	if err := <-result; !errors.Is(err, ErrExpired) {
		t.Fatalf("late worker published: %v", err)
	}

	if st := r.Stats(); st.Charged != 0 || st.Rollbacks != 1 || st.Accepted != 0 {
		t.Fatalf("stats %+v", st)
	}

	if err := r.Close(); err != nil || w.active() != 0 {
		t.Fatal(err)
	}
}

func TestConcurrentAcquireAndSeal(t *testing.T) {
	for round := 0; round < 3000; round++ {
		w := &world{}
		ctx, e := Begin(context.Background(), WithLimit(64))

		var wg sync.WaitGroup

		for i := 0; i < 8; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				for j := 0; j < 8; j++ {
					_ = Scope(ctx, func(sctx context.Context) error {
						_, _ = Acquire(sctx, w.open("p"))
						_, g, err := AcquireGrant(sctx, w.open("q"))

						if err == nil {
							_ = g.Publish()
						}

						return nil
					})
				}
			}()
		}

		r, err := e.Handoff()
		if err != nil {
			t.Fatal(err)
		}

		wg.Wait()

		if err := r.Close(); err != nil {
			t.Fatal(err)
		}

		if w.active() != 0 {
			t.Fatalf("round %d leaked %d of %d", round, w.active(), w.opens.Load())
		}

		if st := r.Stats(); st.Charged != 0 || st.Live != 0 {
			t.Fatalf("round %d stats %+v", round, st)
		}
	}
}

func TestBookkeepingFollowsLiveDuties(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())
	_, long := mustAcquire(t, ctx, w, "long")

	for i := 0; i < 100000; i++ {
		_, g := mustAcquire(t, ctx, w, "short")
		if err := g.Release(); err != nil {
			t.Fatal(err)
		}
	}

	a := e.c.acct.Load()
	n := 0

	for g := a.head; g != nil; g = g.next {
		n++
	}

	if n != 1 || !long.Live() {
		t.Fatalf("ledger holds %d records for one live duty", n)
	}

	if st := e.Stats(); st.Live != 1 || st.Charged != 1 || st.Released != 100000 {
		t.Fatalf("stats %+v", st)
	}

	_ = e.Abort()
}

// The weakness of region marks (B2): they capture whatever the execution
// accepted during the bracket, including an acquisition that another
// goroutine of the same execution made. A derived scope (B1) is exact.
func TestBracketMisattributesConcurrentAcquisition(t *testing.T) {
	w := &world{}
	ctx, e := Begin(context.Background())

	concurrent := func() *res {
		done := make(chan *res)

		go func() {
			r, _ := mustAcquire(t, ctx, w, "payload") // e.g. a stream goroutine
			done <- r
		}()

		return <-done
	}

	// B2: the payload is taken for traversal-local work and released early.
	b := Enter(ctx)
	_, _ = mustAcquire(t, ctx, w, "cursor")
	payload := concurrent()

	if err := b.Capture().End(); err != nil {
		t.Fatal(err)
	}

	if payload.closed.Load() != 1 {
		t.Fatal("expected the region marks to capture the concurrent acquisition")
	}

	// B1: only what went through the scope's own context is private.
	sctx, h := OpenScope(ctx)
	cursor, _ := mustAcquire(t, sctx, w, "cursor2")
	payload = concurrent()

	if err := h.End(); err != nil {
		t.Fatal(err)
	}

	if cursor.closed.Load() != 1 || payload.closed.Load() != 0 {
		t.Fatal("derived scope was not exact")
	}

	if err := e.Abort(); err != nil || w.active() != 0 {
		t.Fatal(err)
	}
}

// The execution context shares its parent's Done channel, so deriving a
// cancelable child from it starts no propagation goroutine.
func TestDerivationStartsNoGoroutine(t *testing.T) {
	parent, cancelParent := context.WithCancel(context.Background())
	defer cancelParent()

	ctx, e := Begin(parent)

	if ctx.Done() != parent.Done() {
		t.Fatal("the execution context has its own Done channel")
	}

	before := goroutines()
	children := make([]context.CancelFunc, 64)

	for i := range children {
		_, children[i] = context.WithCancel(ctx)
	}

	if after := goroutines(); after != before {
		t.Fatalf("%d goroutines before, %d after deriving 64 children", before, after)
	}

	for _, cancel := range children {
		cancel()
	}

	_ = e.Abort()
}
