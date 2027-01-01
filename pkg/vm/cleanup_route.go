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
	// cleanupRoute records failures for one run or debugger command. Work
	// that recovers a private panic and work still unwinding can leave
	// failures here. Each run owns its scope even with a shared parent.
	cleanupRoute struct {
		owned *ownedRoute
		slots []hostAttempt
	}

	// ownedRoute is the single allocation of a run that owns its route. The
	// VM hands out typed views of it instead of wrapping the run context in
	// further contexts.
	ownedRoute struct {
		parent context.Context
		open   hostDescriptor
		closed hostDescriptor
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
		descriptor atomic.Pointer[hostDescriptor]
	}

	// Descriptors are immutable after publication. A private scope alone is mutable.
	hostDescriptor struct {
		host  *hostCallContext
		scope *cleanup.Scope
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
	owned := &ownedRoute{parent: ctx}
	owned.scope.Init(reporter)
	owned.open.host = (*hostCallContext)(owned)
	owned.closed = hostDescriptor{host: (*hostCallContext)(owned), scope: &finishedHostAttempt}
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

// Views are issued once. Batching amortizes allocation on scalar host loops;
// a retained view keeps only its bounded batch and originating run context.
// Static call-site counts do not predict demand in branches or loops.
func (r *cleanupRoute) nextHostAttempt() *hostAttempt {
	if len(r.slots) == 0 {
		size := 16

		r.slots = make([]hostAttempt, size)
	}
	a := &r.slots[0]
	r.slots = r.slots[1:]
	a.descriptor.Store(&r.owned.open)
	return a
}

var finishedHostAttempt cleanup.Scope

func (a *hostAttempt) Deadline() (time.Time, bool)       { return a.descriptor.Load().host.Deadline() }
func (a *hostAttempt) Done() <-chan struct{}             { return a.descriptor.Load().host.Done() }
func (a *hostAttempt) Err() error                        { return a.descriptor.Load().host.Err() }
func (a *hostAttempt) AfterFunc(f func()) func() bool    { return a.descriptor.Load().host.AfterFunc(f) }
func (*hostAttempt) Adopt(runtime.ManagedResource) error { return runtime.ErrOwnershipUnavailable }

func (a *hostAttempt) Value(key any) any {
	d := a.descriptor.Load()
	if !cleanup.IsScopeKey(key) {
		return d.host.Value(key)
	}
	for {
		if d.scope != nil && d.scope != &finishedHostAttempt {
			return d.scope
		}
		scope := cleanup.NewScope(d.host.scope.Reporter())
		if d.scope == &finishedHostAttempt {
			scope.Seal()
		}
		private := &hostDescriptor{host: d.host, scope: scope}
		if a.descriptor.CompareAndSwap(d, private) {
			return scope
		}
		d = a.descriptor.Load()
	}
}

// The CAS linearizes untouched settlement against first lookup. If lookup
// wins, Seal serializes deposition and drains its occurrences. Keep that
// private descriptor attached so every lookup observes the same scope.
func (a *hostAttempt) finish() error {
	d := a.descriptor.Load()
	if d.scope == nil {
		if a.descriptor.CompareAndSwap(d, &(*ownedRoute)(d.host).closed) {
			return nil
		}
		d = a.descriptor.Load()
	}
	if d.scope == &finishedHostAttempt {
		return nil
	}
	return d.scope.Seal()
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
