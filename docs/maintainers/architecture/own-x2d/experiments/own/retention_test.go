package own

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// A retained context, scope or grant may keep its own 48 bytes and its Go
// parent alive. It must not keep the ledger, a resource, or unrelated state of
// the operation that created it.

type payload struct {
	data []byte
}

func newPayload(collected *atomic.Bool) *payload {
	p := &payload{data: make([]byte, 1<<20)}
	runtime.SetFinalizer(p, func(*payload) { collected.Store(true) })

	return p
}

func collects(flag *atomic.Bool) bool {
	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) {
		runtime.GC()

		if flag.Load() {
			return true
		}

		time.Sleep(time.Millisecond)
	}

	return false
}

func acquirePayload(t *testing.T, ctx context.Context, collected *atomic.Bool) Grant {
	t.Helper()

	p := newPayload(collected)

	_, g, err := AcquireGrant(ctx, func(context.Context) (*payload, func() error, error) {
		return p, func() error { p.data[0] = 1; return nil }, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func TestExpiredExecutionContextRetainsNoLedger(t *testing.T) {
	var collected atomic.Bool

	ctx, e := Begin(bg())
	g := acquirePayload(t, ctx, &collected)

	r, err := e.Handoff()
	if err != nil {
		t.Fatal(err)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	if !collects(&collected) {
		t.Fatal("a retained expired execution context, or a settled grant, pins a released resource")
	}

	runtime.KeepAlive(ctx)
	runtime.KeepAlive(g)
	runtime.KeepAlive(r)
}

func TestExpiredExecutionContextDoesNotRetainLiveResult(t *testing.T) {
	// The result is still open and owns the resource. Dropping the result
	// while keeping only the expired context must free everything.
	var collected atomic.Bool

	ctx, e := Begin(bg())
	_ = acquirePayload(t, ctx, &collected)

	r, _ := e.Handoff()
	r = nil
	_ = r

	if !collects(&collected) {
		t.Fatal("an expired execution context reaches the result's account")
	}

	runtime.KeepAlive(ctx)
}

func TestEndedScopeContextRetainsNoLedger(t *testing.T) {
	var collected, other atomic.Bool

	ctx, e := Begin(bg())
	keep := acquirePayload(t, ctx, &other) // the execution stays busy

	type holder struct {
		src   any // stands for the iterator and current row of a traversal
		scope Scope
	}

	h := &holder{src: make([]byte, 16)}
	sctx := h.scope.Open(ctx)
	_ = acquirePayload(t, sctx, &collected)

	if err := h.scope.End(); err != nil {
		t.Fatal(err)
	}

	h.src = nil // what a consumer does when the traversal closes

	if !collects(&collected) {
		t.Fatal("an ended scope's retained context pins a released private resource")
	}

	if other.Load() {
		t.Fatal("live publication was collected")
	}

	if c := sctx.(*authority); c.set.Load() != nil {
		t.Fatal("ended scope still links its private set")
	}

	runtime.KeepAlive(sctx)
	runtime.KeepAlive(keep)
	_ = e.Abort()
}

func TestSettledGrantRetainsNothing(t *testing.T) {
	var collected atomic.Bool

	ctx, e := Begin(bg())

	defer e.Abort()

	g := acquirePayload(t, ctx, &collected)
	if err := g.Release(); err != nil {
		t.Fatal(err)
	}

	if !collects(&collected) {
		t.Fatal("a settled grant pins its resource")
	}

	runtime.KeepAlive(g)
	runtime.KeepAlive(ctx)
}
