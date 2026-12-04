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

	// Embed through a private name so the wrapper exposes only Go context methods.
	parentContext = context.Context

	directCallContext struct {
		parentContext
	}
)

// The immutable background context can be shared across independent calls.
var directBackground CallContext = directCallContext{context.Background()}

// NewDirectCallContext wraps a non-nil Go context for scalar and borrowing
// calls. Adopt always returns ErrOwnershipUnavailable, even for a parent
// with active authority. The parent retains its normal cancellation lifetime.
func NewDirectCallContext(parent context.Context) CallContext {
	if parent == nil {
		panic("nil parent context")
	}

	if parent == context.Background() {
		return directBackground
	}

	if direct, ok := parent.(CallContext); ok {
		if _, wrapped := direct.(directCallContext); wrapped {
			return direct
		}
	}

	return directCallContext{parent}
}

func (directCallContext) Adopt(ManagedResource) error {
	return ErrOwnershipUnavailable
}
