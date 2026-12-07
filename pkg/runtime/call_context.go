package runtime

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// CallContext carries a host callback's Go context and invocation-scoped
	// admission authority. Joined workers may Adopt concurrently. On success
	// the enclosing owner takes responsibility for the canonical acquisition.
	CallContext interface {
		context.Context
		Adopt(resource ManagedResource) error
	}

	// Expose the parent's Go context methods without promoting its authority.
	parentContext = context.Context

	directCallContext struct {
		parentContext
	}

	afterFuncHook interface {
		AfterFunc(func()) func() bool
	}

	directCallContextWithAfterFunc struct {
		directCallContext
		afterFuncHook
	}
)

// The immutable background context can be shared across independent calls.
var directBackground CallContext = directCallContext{context.Background()}

// NewDirectCallContext wraps a non-nil Go context for scalar and borrowing
// calls. Adopt always returns ErrOwnershipUnavailable, even for a parent
// with active authority. The wrapper preserves the parent's cancellation
// lifetime and forwards its optional AfterFunc hook. It is also the explicit
// boundary of a standalone operation: a fresh cursor, stream or destination
// opened under it, or under a context derived from it, is owned by that
// operation and never charged to a managed parent.
func NewDirectCallContext(parent context.Context) CallContext {
	if parent == nil {
		panic("nil parent context")
	}

	if parent == context.Background() {
		return directBackground
	}

	switch ctx := parent.(type) {
	case directCallContext, directCallContextWithAfterFunc:
		return parent.(CallContext)
	case afterFuncHook:
		return directCallContextWithAfterFunc{directCallContext{parent}, ctx}
	default:
		return directCallContext{parent}
	}
}

func (directCallContext) Adopt(ManagedResource) error {
	return ErrOwnershipUnavailable
}

// Value follows the parent except for the managed-origin marker, which it
// hides. That makes the standalone boundary a declaration instead of a side
// effect of the wrapper's method set. Until ownership activation in Task 2.7e
// the production VM issues a direct context to every host callback, so its
// operations keep owning themselves even when the VM runs inside a managed
// invocation.
func (c directCallContext) Value(key any) any {
	if ownership.IsManagedOriginKey(key) {
		return nil
	}

	return c.parentContext.Value(key)
}
