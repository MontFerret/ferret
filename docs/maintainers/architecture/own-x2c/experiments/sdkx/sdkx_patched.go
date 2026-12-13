//go:build ownx2c_patched

// Package sdkx is the additive public surface the research proposes for
// pkg/sdk. Fixtures and the external module import only this package. Two
// build variants bind it to the experiment module's owner or, here, to the
// additive pkg/sdk file of the patched baseline export, so the fixtures stay
// identical.
package sdkx

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/own"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	// Grant is the handle of one accepted release duty.
	Grant = own.Grant

	// ScopeHandle ends an operation scope opened with OpenScope.
	ScopeHandle = own.ScopeHandle
)

var (
	ErrUnmanaged = own.ErrUnmanaged
	ErrExpired   = own.ErrExpired
	ErrLimit     = own.ErrLimit
	ErrSettled   = own.ErrSettled
	ErrInvalid   = own.ErrInvalid
)

// Patched reports whether this build targets the patched baseline export.
const Patched = true

// Acquire admits, opens and commits one fresh resource.
func Acquire[T io.Closer](ctx context.Context, open func(context.Context) (T, error)) (T, error) {
	return sdk.Acquire(ctx, open)
}

// AcquireGrant is Acquire returning the duty's handle.
func AcquireGrant[T io.Closer](ctx context.Context, open func(context.Context) (T, error)) (T, Grant, error) {
	return sdk.AcquireGrant(ctx, open)
}

// Adopt transfers an already open resource; custody stays with the caller on
// refusal.
func Adopt(ctx context.Context, resource io.Closer) (Grant, error) {
	return sdk.Adopt(ctx, resource)
}

// Scope runs fn in an operation scope whose private duties end with it.
func Scope(ctx context.Context, fn func(context.Context) error) error {
	return sdk.Scope(ctx, fn)
}

// OpenScope is Scope for operations that span several calls.
func OpenScope(ctx context.Context) (context.Context, ScopeHandle) {
	return sdk.OpenScope(ctx)
}

// Standalone creates an explicit caller-owned authority for direct Go use.
func Standalone(ctx context.Context) (context.Context, func() error) {
	return sdk.Standalone(ctx)
}

// Managed reports whether ctx carries a live authority.
func Managed(ctx context.Context) bool {
	return own.Managed(ctx)
}

// SetDefaultLimit sets the research default limit of new executions.
func SetDefaultLimit(limit int) {
	own.DefaultLimit = limit
}
