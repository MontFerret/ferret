package ownership

import "context"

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

	return withCause(c.parent, err)
}
