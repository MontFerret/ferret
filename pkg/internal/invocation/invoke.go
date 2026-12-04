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

	return callback(callContext{parent, permit})
}

// Reserve authorizes factory work only through the original issued capability.
func Reserve(ctx runtime.CallContext) (ownership.Reservation, error) {
	c, ok := ctx.(callContext)
	if !ok {
		return ownership.Reservation{}, ownership.ErrUnavailable
	}

	return c.permit.Reserve()
}
