package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Invoke runs one callback attempt. Its caller owns the enclosing execution
// and must explicitly drain it. Revocation precedes any outer recovery.
func Invoke[T any](parent context.Context, owner ownership.Owner, callback func(runtime.CallContext) (T, error)) (T, error) {
	permit := owner.PermitContext(parent)
	defer permit.Revoke()

	ctx := callContext{parent, permit}
	if hook, ok := parent.(afterFuncHook); ok {
		return callback(callContextWithAfterFunc{ctx, hook})
	}

	return callback(ctx)
}

// Reserve authorizes factory work only through the original issued capability.
func Reserve(ctx runtime.CallContext) (ownership.Reservation, error) {
	return issuedPermit(ctx).Reserve()
}

// SameAuthority reports whether both contexts carry the same issued capability.
// A derived or host-supplied Go context cannot acquire authority by embedding it.
func SameAuthority(a, b context.Context) bool {
	permit := issuedPermit(a)
	return permit != (ownership.Permit{}) && permit == issuedPermit(b)
}

// permitHolder is satisfied by the issued context types above and by a VM's
// diagnostic view of its run context, which forwards the permit beneath it.
type permitHolder interface {
	OwnershipPermit() ownership.Permit
}

func issuedPermit(ctx context.Context) ownership.Permit {
	if holder, ok := ctx.(permitHolder); ok {
		return holder.OwnershipPermit()
	}

	return ownership.Permit{}
}
