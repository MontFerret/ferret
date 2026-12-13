package lab

import (
	"context"
	"sync/atomic"
)

type (
	buildKey    struct{}
	destination struct {
		scope *link
		grant atomic.Pointer[duty]
	}
)

// A retained construction context may keep its original Go parent but
// must not pin a transferred duty and every sibling of its result.
var detachedDestination = new(duty)

// Build publishes a single staged destination on successful population.
// Other private work always ends here. Nested construction uses another Build.
func Build(ctx context.Context, body func(context.Context) error) error {
	return WithScope(ctx, func(op context.Context) error {
		slot := &destination{scope: op.Value(key{}).(*link)}
		defer slot.grant.Store(detachedDestination)
		if err := body(context.WithValue(op, buildKey{}, slot)); err != nil {
			return err
		}

		if d := slot.grant.Load(); d != nil {
			return Publish(op, Grant{d})
		}

		return nil
	})
}

// Stage is the one-destination specialization of Private for Factory.New.
func Stage[T any](ctx context.Context, open func(context.Context) (T, func() error, error)) (T, error) {
	var zero T
	if _, err := find(ctx); err != nil {
		return zero, err
	}

	slot, _ := ctx.Value(buildKey{}).(*destination)
	if slot == nil || slot.scope != ctx.Value(key{}) {
		return zero, ErrInvalid
	}

	v, g, err := Private(ctx, open)
	if err != nil {
		return zero, err
	}

	if !slot.grant.CompareAndSwap(nil, g.d) {
		return zero, ErrInvalid
	}

	return v, nil
}
