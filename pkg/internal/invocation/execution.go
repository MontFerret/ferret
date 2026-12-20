package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	traversalContext struct {
		boundContext
	}

	traversalContextWithAfterFunc struct {
		*traversalContext
		afterFuncHook
	}

	executionContext struct {
		traversalContext
	}

	executionContextWithAfterFunc struct {
		*executionContext
		afterFuncHook
	}

	// A builder uses a distinct view of the immutable binding. The host
	// context itself must never implement OwnershipPermit.
	constructionScope boundContext
)

// BindExecution enables cursor admission on the original managed VM callback.
// The parent is the isolated run request. Private scopes, standalone SDK calls
// and conversions retain their own admission contracts.
func BindExecution(parent context.Context, permit ownership.Permit, reporter Reporter) context.Context {
	ctx := &executionContext{traversalContext{boundContext{parent, permit, reporter}}}
	if hook, ok := parent.(afterFuncHook); ok {
		return executionContextWithAfterFunc{ctx, hook}
	}

	return ctx
}

// BindPrivate gives a VM host's private operation its own SDK binding and
// the same callback isolation, but never the host's cursor issuer. Other
// owners, including Standalone and conversions, keep their ordinary binding.
func BindPrivate(parent context.Context, owner ownership.Owner, reporter Reporter) (context.Context, ownership.Permit) {
	if _, ok := parent.Value(ownership.CursorIsolation).(ownership.CursorIsolator); !ok {
		return Bind(parent, owner, reporter)
	}

	ctx := &traversalContext{boundContext{parent, owner.PermitContext(parent), reporter}}
	if hook, ok := parent.(afterFuncHook); ok {
		return traversalContextWithAfterFunc{ctx, hook}, ctx.permit
	}

	return ctx, ctx.permit
}

// NewConstructionScope projects only an original VM callback for a registered
// builder. Derived requests and private SDK scopes cannot issue this permit.
func NewConstructionScope(ctx context.Context) context.Context {
	switch c := ctx.(type) {
	case *executionContext:
		return (*constructionScope)(&c.boundContext)
	case executionContextWithAfterFunc:
		return (*constructionScope)(&c.boundContext)
	default:
		return ctx
	}
}

func (c *constructionScope) OwnershipPermit() ownership.Permit {
	return c.permit
}

func (c *constructionScope) ConstructionRequest() context.Context {
	return c.parentContext
}

// A derived host or private request can still isolate traversal callbacks.
// Never pass the issuer or its permit through this lookup.
func (c *traversalContext) Value(key any) any {
	if key == ownership.CursorIsolation {
		return ownership.CursorIsolator(traversalRequest)
	}

	return c.boundContext.Value(key)
}

func (c *executionContext) CursorScope(request context.Context) ownership.CursorScope {
	return ownership.CursorScope{Context: traversalRequest(request), Permit: c.permit}
}
