package vm

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// WithResourceLimit selects a laboratory cap per VM, copied to each result.
func WithResourceLimit(n int) Option {
	return func(c *config) error {
		if n < 1 {
			return lifetime.ErrLimit
		}
		c.limit = n
		return nil
	}
}

// TransferToResult offers an unattached producer duty before materialization.
// Like Root, this requires serialized access to the raw result.
func TransferToResult(ctx context.Context, r *Result, g runtime.Grant) error {
	if r == nil || r.closed || r.materialized || ctx == nil {
		return lifetime.ErrExpired
	}
	b := lifetime.Begin(ctx, r.policy)
	defer func() { r.policy = b.Handoff() }()
	return lifetime.Transfer(b, g)
}

// MaterializeContext consumes the same one conversion as Materialize.
// Published obligations survive a failed conversion, including a panic.
func MaterializeContext[T any](ctx context.Context, r *Result, fn func(context.Context, runtime.Value) (T, error)) (T, error) {
	var zero T
	if ctx == nil || r == nil || r.closed || r.materialized || fn == nil {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "invalid conversion")
	}
	r.materialized = true
	r.converting = true
	b := lifetime.Begin(ctx, r.policy)
	defer func() { r.policy = b.Handoff(); r.converting = false }()
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	out, err := fn(b, r.root)
	if err != nil {
		return zero, err
	}
	return out, nil
}
