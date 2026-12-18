package runtime

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// CallContext is the isolated invocation and traversal capability. Native
	// function signatures use context.Context. Managed host producers use
	// sdk.Acquire or sdk.Transfer with the supplied request instead of Adopt.
	CallContext interface {
		context.Context
		Adopt(resource ManagedResource) error
	}

	// Expose the parent's Go context methods without promoting its authority.
	parentContext = context.Context

	directCallContext struct {
		ownership.StandaloneBoundary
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
var directBackground CallContext = directCallContext{parentContext: context.Background()}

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
		return directCallContextWithAfterFunc{directCallContext{parentContext: parent}, ctx}
	default:
		return directCallContext{parentContext: parent}
	}
}

func (directCallContext) Adopt(ManagedResource) error {
	return ErrOwnershipUnavailable
}

// Value declares a standalone boundary, including for calls nested in an
// execution that admits managed acquisitions.
func (c directCallContext) Value(key any) any {
	if _, admission := key.(ownership.AdmissionKey); admission || ownership.IsManagedOriginKey(key) {
		return nil
	}

	return c.parentContext.Value(key)
}
