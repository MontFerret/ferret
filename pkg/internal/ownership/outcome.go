package ownership

import (
	"context"
	"errors"
)

// Join preserves a single occurrence exactly, including an aggregate supplied
// by the caller. Multiple occurrences retain their order and multiplicity.
func Join(errs ...error) error {
	var first error

	for _, err := range errs {
		if err == nil {
			continue
		}

		if first != nil {
			return errors.Join(errs...)
		}

		first = err
	}

	return first
}

// Cancellation returns an observed cancellation with its distinct cause.
func Cancellation(ctx context.Context) error {
	c := observe(ctx)
	if c.observed() {
		return c.explain(context.Canceled)
	}

	return nil
}

// WithCancellationCause keeps a distinct request cause when a callback or VM
// returns the Go cancellation error itself, including a wrapped sentinel.
func WithCancellationCause(ctx context.Context, err error) error {
	if err == nil || ctx == nil {
		return err
	}

	if canceled := ctx.Err(); canceled == nil || !errors.Is(err, canceled) {
		return err
	}

	return withCause(ctx, err)
}

func withCause(ctx context.Context, err error) error {
	cause := context.Cause(ctx)
	if cause == nil || errors.Is(err, cause) {
		return err
	}

	if errors.Is(cause, err) {
		return cause
	}

	return errors.Join(err, cause)
}
