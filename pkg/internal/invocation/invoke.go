package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Isolate preserves the request lifetime and managed origin without forwarding
// an enclosing execution's admission or exposing an isolated call's permit.
func Isolate(parent context.Context) context.Context {
	ctx := managedContext{parent}
	if hook, ok := parent.(afterFuncHook); ok {
		return managedContextWithAfterFunc{ctx, hook}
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
		if bound, ok := ctx.Value(ownership.AdmissionKey{}).(*boundContext); ok {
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
