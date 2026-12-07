package vm

import (
	"context"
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
	// A run reuses the scope its context already carries, as an engine session
	// provides. Otherwise it owns one, held by ownedRoute. A program that
	// cannot reach host code never resolves a route.
	cleanupRoute struct {
		scope *cleanup.Scope
		owned *ownedRoute
		host  runtime.CallContext
		mark  int
	}

	// ownedRoute is the single allocation of a run that owns its route. The
	// VM hands out typed views of it instead of wrapping the run context in
	// further contexts.
	ownedRoute struct {
		parent context.Context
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

	afterFuncHook interface {
		AfterFunc(func()) func() bool
	}

	permitHolder interface {
		OwnershipPermit() ownership.Permit
	}
)

// resolve binds the route for one run and returns the context its operations
// use. It performs the run's only context lookup and, when the run must own
// its route, its only allocation.
func (r *cleanupRoute) resolve(ctx context.Context, reporter func(error)) context.Context {
	if scope := cleanup.ScopeOf(ctx); scope != nil {
		r.scope = scope
		r.mark = scope.Len()

		return ctx
	}

	owned := &ownedRoute{parent: ctx}
	owned.scope.Init(reporter)

	r.owned = owned
	r.scope = &owned.scope

	if _, ok := ctx.(runtime.CallContext); ok {
		return (*routedCallContext)(owned)
	}

	return (*routedContext)(owned)
}

// hostContext returns the call context of the run's host functions.
func (r *cleanupRoute) hostContext(ctx context.Context) runtime.CallContext {
	if r.host != nil {
		return r.host
	}

	if r.owned != nil {
		r.host = (*hostCallContext)(r.owned)
	} else {
		r.host = runtime.NewDirectCallContext(ctx)
	}

	return r.host
}

// take ends the run's use of the route and returns the failures recorded
// during it. An owned scope is sealed, so a context retained past the run
// reports directly instead of reaching a later run. A reused scope keeps the
// entries that precede this run for the boundary that owns them.
func (r *cleanupRoute) take() error {
	if r.scope == nil {
		return nil
	}

	var err error
	if r.owned != nil {
		err = r.owned.scope.Seal()
	} else {
		err = r.scope.TakeSince(r.mark)
	}

	*r = cleanupRoute{}

	return err
}

// settle ends the route of a run that succeeded and returns the failures the
// run itself must report. A run that owns its route has no later boundary, so
// whatever a recovered panic left there is returned for the reporter. A
// reused scope keeps its entries: its owner settles them with the result.
func (r *cleanupRoute) settle() error {
	if r.scope == nil {
		return nil
	}

	var err error
	if r.owned != nil {
		err = r.owned.scope.Seal()
	}

	*r = cleanupRoute{}

	return err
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
