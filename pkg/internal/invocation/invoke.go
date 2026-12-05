package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Invoke runs one callback attempt. Its caller owns the enclosing execution
// and must explicitly drain it. Revocation precedes any outer recovery.
func Invoke(parent context.Context, owner ownership.Owner, callback runtime.Function0) (runtime.Value, error) {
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
	switch c := ctx.(type) {
	case callContext:
		return c.permit.Reserve()
	case callContextWithAfterFunc:
		return c.permit.Reserve()
	default:
		return ownership.Reservation{}, ownership.ErrUnavailable
	}
}
