package ownership

import (
	"context"
	"errors"
)

// Capture Done before entering the account. Even a custom parent's Context
// methods may call host code. Only the channel receive belongs under a lock.
type cancellation struct {
	parent context.Context
	done   <-chan struct{}
}

func observe(ctx context.Context) cancellation {
	if ctx == nil {
		return cancellation{}
	}

	return cancellation{parent: ctx, done: ctx.Done()}
}

// Cancellation returns an observed cancellation with its distinct cause.
func Cancellation(ctx context.Context) error {
	c := observe(ctx)
	if c.observed() {
		return c.explain(context.Canceled)
	}

	return nil
}

func (c cancellation) observed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// explain is called after the account and acquisition locks are released. A
// rejection stays an error even when a parent closes Done without reporting
// one.
func (c cancellation) explain(outcome error) error {
	if outcome != context.Canceled {
		return outcome
	}

	err := c.parent.Err()
	if err == nil {
		err = context.Canceled
	}

	cause := context.Cause(c.parent)
	if cause == nil || errors.Is(err, cause) {
		return err
	}

	if errors.Is(cause, err) {
		return cause
	}

	return errors.Join(err, cause)
}
