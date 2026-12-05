// Package invocation binds a host callback to an isolated execution owner.
package invocation

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	parentContext = context.Context
	callContext   struct {
		parentContext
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
