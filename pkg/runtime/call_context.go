package runtime

import "context"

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
// lifetime and forwards its optional AfterFunc hook.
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
