// Package invocation binds host contexts to execution and operation owners.
package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	parentContext  = context.Context
	managedContext struct {
		parentContext
	}

	isolatedRequest struct {
		managedContext
	}

	isolatedRequestWithAfterFunc struct {
		isolatedRequest
		afterFuncHook
	}

	callContext struct {
		managedContext
		permit ownership.Permit
	}

	afterFuncHook interface {
		AfterFunc(func()) func() bool
	}

	callContextWithAfterFunc struct {
		callContext
		afterFuncHook
	}
)

func (c callContext) Adopt(resource runtime.ManagedResource) error {
	return c.permit.Adopt(resource)
}

// OwnershipPermit exposes the issued capability to in-module operation scopes.
// Only the concrete issued context carries it: a derived Go context embeds the
// Context interface, which does not promote this method, and no exported type
// can name ownership.Permit outside the module.
func (c callContext) OwnershipPermit() ownership.Permit {
	return c.permit
}

// VM I/O keeps the borrowing rule even when a callback wraps the request.
// Invoke's independent callContext shares the origin but not this rule.
func (c isolatedRequest) Value(key any) any {
	if key == ownership.CursorIsolation {
		return ownership.IsolatedCursorRequest{Isolate: traversalRequest}
	}

	return c.managedContext.Value(key)
}

// Value follows the parent and additionally marks this context, and so every
// Go context derived from it, as descending from managed authority. The marker
// is not a capability: a derived context still cannot adopt or reserve. It
// only keeps a fresh operation that lost the original capability from being
// mistaken for a standalone Go call with a budget of its own.
func (c managedContext) Value(key any) any {
	if _, ok := key.(ownership.AdmissionKey); ok {
		return nil
	}

	if ownership.IsManagedOriginKey(key) {
		return true
	}

	return c.parentContext.Value(key)
}
