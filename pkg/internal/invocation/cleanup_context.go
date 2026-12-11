package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	cleanupContext struct {
		context.Context
		scope *cleanup.Scope
	}

	cleanupCallContext struct {
		cleanupContext
		call runtime.CallContext
	}

	cleanupCallContextWithAfterFunc struct {
		cleanupCallContext
		afterFuncHook
	}
)

// WithCleanupScope overlays a diagnostic scope on a hook's effective context.
// The view preserves the parent's cancellation and optional capabilities.
// Admission still belongs to the original permit, including its revocation.
func WithCleanupScope(ctx context.Context, scope *cleanup.Scope) context.Context {
	if ctx == nil || scope == nil || cleanup.ScopeOf(ctx) == scope {
		return ctx
	}

	call, ok := ctx.(runtime.CallContext)
	if !ok {
		return cleanup.WithScope(ctx, scope)
	}

	base := cleanupContext{Context: ctx, scope: scope}
	scoped := cleanupCallContext{cleanupContext: base, call: call}
	if hook, ok := ctx.(afterFuncHook); ok {
		return &cleanupCallContextWithAfterFunc{scoped, hook}
	}

	return &scoped
}

func (c *cleanupContext) Value(key any) any {
	if cleanup.IsScopeKey(key) {
		return c.scope
	}
	return c.Context.Value(key)
}

func (c *cleanupCallContext) Adopt(resource runtime.ManagedResource) error {
	return c.call.Adopt(resource)
}

func (c *cleanupCallContext) OwnershipPermit() ownership.Permit {
	return issuedPermit(c.call)
}
