package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	boundContext struct {
		parentContext
		permit   ownership.Permit
		reporter Reporter
	}

	boundContextWithAfterFunc struct {
		*boundContext
		afterFuncHook
	}
)

// Bind issues one authority for the entire execution, private operation or
// conversion. The issuer must seal the permit before handing off or draining.
func Bind(parent context.Context, owner ownership.Owner, reporter Reporter) (context.Context, ownership.Permit) {
	ctx := &boundContext{parent, owner.PermitContext(parent), reporter}
	if hook, ok := parent.(afterFuncHook); ok {
		return boundContextWithAfterFunc{ctx, hook}, ctx.permit
	}

	return ctx, ctx.permit
}

// Authority recognizes issued contexts and ordinary Go contexts derived from
// an execution. The older isolated scope requires its original capability.
func Authority(ctx context.Context) (ownership.Permit, Reporter, error) {
	if ctx != nil {
		if bound, ok := ctx.Value(ownership.AdmissionKey{}).(*boundContext); ok {
			return bound.permit, bound.reporter, nil
		}

		if permit := issuedPermit(ctx); permit != (ownership.Permit{}) {
			return permit, Reporter{}, nil
		}
	}

	return ownership.Permit{}, Reporter{}, ownership.ErrMissing
}

func (c *boundContext) Value(key any) any {
	if _, ok := key.(ownership.AdmissionKey); ok {
		return c
	}

	if ownership.IsManagedOriginKey(key) {
		return true
	}

	return c.parentContext.Value(key)
}
