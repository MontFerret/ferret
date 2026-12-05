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
