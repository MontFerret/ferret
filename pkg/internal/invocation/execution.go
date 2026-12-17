package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	executionContext struct {
		boundContext
	}

	executionContextWithAfterFunc struct {
		*executionContext
		afterFuncHook
	}
)

// BindExecution enables cursor admission on the original managed VM callback.
// The parent is the isolated run request. Private scopes, standalone SDK calls
// and conversions retain their own admission contracts.
func BindExecution(parent context.Context, permit ownership.Permit, reporter Reporter) context.Context {
	ctx := &executionContext{boundContext{parent, permit, reporter}}
	if hook, ok := parent.(afterFuncHook); ok {
		return executionContextWithAfterFunc{ctx, hook}
	}

	return ctx
}

// A derived host request can still isolate traversal callbacks. Never pass
// the issuer or its permit through this lookup.
func (c *executionContext) Value(key any) any {
	if key == ownership.CursorIsolation {
		return ownership.CursorIsolator(Isolate)
	}

	return c.boundContext.Value(key)
}

func (c *executionContext) CursorScope(request context.Context) ownership.CursorScope {
	// Cursor providers are I/O callbacks. They must not inherit the registered
	// function's SDK authority, even when it supplies a derived request.
	switch ctx := request.(type) {
	case *executionContext:
		request = ctx.parentContext
	case executionContextWithAfterFunc:
		request = ctx.parentContext
	case managedContext, managedContextWithAfterFunc:
	default:
		request = Isolate(request)
	}

	return ownership.CursorScope{Context: request, Permit: c.permit}
}
