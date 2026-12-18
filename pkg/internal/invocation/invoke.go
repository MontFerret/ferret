package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Isolate gives VM callbacks the request lifetime and managed borrowing
// rules without exposing the enclosing execution's admission rights.
func Isolate(parent context.Context) context.Context {
	ctx := isolatedRequest{managedContext{parent}}
	if hook, ok := parent.(afterFuncHook); ok {
		return isolatedRequestWithAfterFunc{ctx, hook}
	}

	return ctx
}

// Invoke runs one callback attempt. Its caller owns the enclosing execution
// and must explicitly drain it. Revocation precedes any outer recovery.
func Invoke[T any](parent context.Context, owner ownership.Owner, callback func(runtime.CallContext) (T, error)) (T, error) {
	permit := owner.PermitContext(parent)
	defer permit.Revoke()

	ctx := callContext{managedContext{parent}, permit}
	if hook, ok := parent.(afterFuncHook); ok {
		return callback(callContextWithAfterFunc{ctx, hook})
	}

	return callback(ctx)
}

// Authority recognizes issued contexts and ordinary Go contexts derived from
// an execution. The older isolated scope requires its original capability.
func Authority(ctx context.Context) (ownership.Permit, Reporter, error) {
	if ctx != nil {
		if bound, ok := ctx.Value(ownership.HostAdmission).(*boundContext); ok {
			return bound.permit, bound.reporter, nil
		}

		if permit := issuedPermit(ctx); permit != (ownership.Permit{}) {
			return permit, nil, nil
		}
	}

	return ownership.Permit{}, nil, ownership.ErrMissing
}

// Reserve authorizes factory work only through the original issued capability.
func Reserve(ctx context.Context) (ownership.Reservation, error) {
	return issuedPermit(ctx).Reserve()
}

// SameAuthority reports whether both contexts carry the same issued capability.
// A derived or host-supplied Go context cannot acquire authority by embedding it.
func SameAuthority(a, b context.Context) bool {
	permit := issuedPermit(a)
	return permit != (ownership.Permit{}) && permit == issuedPermit(b)
}

// permitHolder is satisfied only by the issued context types above.
type permitHolder interface {
	OwnershipPermit() ownership.Permit
}

func issuedPermit(ctx context.Context) ownership.Permit {
	if holder, ok := ctx.(permitHolder); ok {
		return holder.OwnershipPermit()
	}

	return ownership.Permit{}
}

// An exact private binding adds only SDK authority. Project its parent to
// reuse the run request. Keep any Go wrapper around either binding intact
// so its values, deadline and cancellation still reach the callback.
func traversalRequest(request context.Context) context.Context {
	switch ctx := request.(type) {
	case *executionContext:
		return ctx.parentContext
	case executionContextWithAfterFunc:
		return ctx.parentContext
	case *traversalContext:
		return traversalRequest(ctx.parentContext)
	case traversalContextWithAfterFunc:
		return traversalRequest(ctx.parentContext)
	case isolatedRequest, isolatedRequestWithAfterFunc:
		return request
	default:
		return Isolate(request)
	}
}
