package sdk

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
)

type (
	Grant   = lifetime.Grant
	Custody = lifetime.Mode
)

const (
	Published   = lifetime.Published
	Private     = lifetime.Private
	Destination = lifetime.Destination
)

var (
	ErrResourceLimit    = lifetime.ErrLimit
	ErrMissingAuthority = lifetime.ErrMissing
	ErrExpiredAuthority = lifetime.ErrExpired
	ErrInvalidGrant     = lifetime.ErrClaim
	ErrResourceBusy     = lifetime.ErrBusy
)

// Acquire publishes the independent release action before returning the view.
func Acquire[T any](ctx context.Context, open func(context.Context) (T, func() error, error)) (T, error) {
	v, _, err := lifetime.Acquire(ctx, Published, open)
	return v, err
}

// AcquireGrant gives the producer an exclusive settlement or publication right.
func AcquireGrant[T any](ctx context.Context, mode Custody, open func(context.Context) (T, func() error, error)) (T, Grant, error) {
	return lifetime.Acquire(ctx, mode, open)
}

// NewGrant creates a single transferable obligation. Copies share the claim.
func NewGrant(release func() error) Grant { return lifetime.NewGrant(release) }

// Transfer moves custody only on success.
func Transfer(ctx context.Context, g Grant) error { return lifetime.Transfer(ctx, g) }

// Scope brackets the caller's complete operation, including exceptional exits.
func Scope(ctx context.Context, fn func(context.Context) error) (err error) {
	ctx, h := lifetime.Open(ctx, false)
	if h == nil {
		return lifetime.ErrMissing
	}
	defer h.Finish(&err)
	return fn(ctx)
}

// Standalone explicitly starts an independent owner with a test limit.
func Standalone(ctx context.Context, limit int) (context.Context, func() error) {
	root := lifetime.Begin(ctx, lifetime.Policy{Limit: limit})
	return root, root.End
}
