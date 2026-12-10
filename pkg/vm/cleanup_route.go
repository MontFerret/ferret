package vm

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// cleanupRoute is the diagnostic route of one run: where a private
	// operation started by the run records a cleanup failure it cannot return
	// because a panic is unwinding through it. The run's boundary takes those
	// failures when it applies its panic policy.
	//
	// A run owns its scope even when nested runs share a parent context.
	cleanupRoute struct {
		owned *ownedRoute
		outer *cleanup.Scope
		slots []hostAttempt
	}

	// ownedRoute is the single allocation of a run that owns its route. The
	// VM hands out typed views of it instead of wrapping the run context in
	// further contexts.
	ownedRoute struct {
		parent context.Context
		first  [1]hostAttempt
		scope  cleanup.Scope
	}

	// routedContext is the run context as VM-internal operations see it. It
	// adds the scope and is otherwise the parent: deadline, cancellation,
	// cause and values are the parent's.
	routedContext ownedRoute

	// routedCallContext is routedContext over a parent that is a call
	// context. It forwards the parent's admission unchanged, so the route
	// neither grants authority nor takes it away: an issued parent stays
	// issued, with its own revocation, and any other parent keeps rejecting.
	routedCallContext ownedRoute

	// hostCallContext is the run context as a host function sees it. Like
	// runtime.NewDirectCallContext it declares a standalone boundary: it hides
	// the managed-origin marker and its Adopt is unavailable.
	hostCallContext ownedRoute

	// A host can retain its context. A distinct view keeps a late operation
	// from depositing into a later call. Most calls never look up the scope.
	hostAttempt struct {
		*hostCallContext
		pending atomic.Pointer[cleanup.Scope]
	}

	afterFuncHook interface {
		AfterFunc(func()) func() bool
	}

	permitHolder interface {
		OwnershipPermit() ownership.Permit
	}
)

// resolve binds the route for one run and returns the context its operations
// use. Each nested run gets its own scope.
func (r *cleanupRoute) resolve(ctx context.Context, reporter func(error)) context.Context {
	r.outer = cleanup.ScopeOf(ctx)
	owned := &ownedRoute{parent: ctx}
	owned.scope.Init(reporter)
	r.owned = owned
	r.slots = owned.first[:]

	if _, ok := ctx.(runtime.CallContext); ok {
		return (*routedCallContext)(owned)
	}

	return (*routedContext)(owned)
}

// Each run owns its deposits. Detach the route before returning to embedder code.
func (r *cleanupRoute) take() error {
	if r.owned == nil {
		return nil
	}
	scope := &r.owned.scope
	*r = cleanupRoute{}
	return scope.Seal()
}

// A successful nested run transfers remaining diagnostics to the enclosing
// output boundary. A raw run delivers them to its reporter.
func (r *cleanupRoute) settle() error {
	outer := r.outer
	err := r.take()
	if err != nil && outer != nil {
		outer.Defer(err)
		return nil
	}
	return err
}

// Views are issued once. Batching amortizes allocation on scalar host loops;
// a retained view keeps only its batch and the immutable run context.
func (r *cleanupRoute) nextHostAttempt() *hostAttempt {
	if len(r.slots) == 0 {
		r.slots = make([]hostAttempt, 32)
	}
	a := &r.slots[0]
	r.slots = r.slots[1:]
	a.hostCallContext = (*hostCallContext)(r.owned)
	return a
}

var finishedHostAttempt cleanup.Scope

func (a *hostAttempt) Value(key any) any {
	if !cleanup.IsScopeKey(key) {
		return a.hostCallContext.Value(key)
	}
	scope := a.pending.Load()
	if scope == nil {
		scope = cleanup.NewScope(a.hostCallContext.scope.Reporter())
		if !a.pending.CompareAndSwap(nil, scope) {
			scope = a.pending.Load()
		}
	}
	if scope == &finishedHostAttempt {
		// No live invocation can consume a diagnostic from this view.
		scope = cleanup.NewScope(a.hostCallContext.scope.Reporter())
		scope.Seal()
	}
	return scope
}

// finish races safely with first lookup by a late worker. A scope already
// handed out is sealed, so even that worker cannot reach a future call.
func (a *hostAttempt) finish() error {
	scope := a.pending.Swap(&finishedHostAttempt)
	if scope == nil {
		return nil
	}
	return scope.Seal()
}

func (c *routedContext) Deadline() (time.Time, bool) { return c.parent.Deadline() }
func (c *routedContext) Done() <-chan struct{}       { return c.parent.Done() }
func (c *routedContext) Err() error                  { return c.parent.Err() }

func (c *routedContext) Value(key any) any {
	return (*ownedRoute)(c).value(key)
}

func (c *routedContext) AfterFunc(f func()) func() bool {
	return (*ownedRoute)(c).afterFunc(f)
}

func (c *routedCallContext) Deadline() (time.Time, bool) { return c.parent.Deadline() }
func (c *routedCallContext) Done() <-chan struct{}       { return c.parent.Done() }
func (c *routedCallContext) Err() error                  { return c.parent.Err() }

func (c *routedCallContext) Value(key any) any {
	return (*ownedRoute)(c).value(key)
}

func (c *routedCallContext) AfterFunc(f func()) func() bool {
	return (*ownedRoute)(c).afterFunc(f)
}

// Adopt is the parent's admission. A parent without it cannot be reached
// here: resolve selects this view only for a call context.
func (c *routedCallContext) Adopt(resource runtime.ManagedResource) error {
	if call, ok := c.parent.(runtime.CallContext); ok {
		return call.Adopt(resource)
	}

	return runtime.ErrOwnershipUnavailable
}

// OwnershipPermit forwards the parent's issued capability, or the zero permit
// when the parent holds none. Admission treats the zero permit as no
// capability and classifies the context by its origin instead. No type
// outside the module can name ownership.Permit, so this cannot be forged.
func (c *routedCallContext) OwnershipPermit() ownership.Permit {
	if holder, ok := c.parent.(permitHolder); ok {
		return holder.OwnershipPermit()
	}

	return ownership.Permit{}
}

func (c *hostCallContext) Deadline() (time.Time, bool) { return c.parent.Deadline() }
func (c *hostCallContext) Done() <-chan struct{}       { return c.parent.Done() }
func (c *hostCallContext) Err() error                  { return c.parent.Err() }

func (c *hostCallContext) Value(key any) any {
	if ownership.IsManagedOriginKey(key) {
		return nil
	}

	return (*ownedRoute)(c).value(key)
}

func (c *hostCallContext) AfterFunc(f func()) func() bool {
	return (*ownedRoute)(c).afterFunc(f)
}

func (*hostCallContext) Adopt(runtime.ManagedResource) error {
	return runtime.ErrOwnershipUnavailable
}

func (o *ownedRoute) value(key any) any {
	if cleanup.IsScopeKey(key) {
		return &o.scope
	}

	return o.parent.Value(key)
}

// afterFunc registers f exactly as the context package would for a context
// derived from the parent: through the parent's own hook when it has one.
func (o *ownedRoute) afterFunc(f func()) func() bool {
	if hook, ok := o.parent.(afterFuncHook); ok {
		return hook.AfterFunc(f)
	}

	return context.AfterFunc(o.parent, f)
}
