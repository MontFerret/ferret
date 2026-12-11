// Package author sketches capabilities outside the VM. Only explicit control
// channels carry Step. A zero Step holds the zero value of T.
package author

import (
	"context"

	host "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	Step[T any] struct {
		value T
		run   func(context.Context, host.Scope) (T, error)
	}

	Lookup struct {
		Value runtime.Value
		Found bool
	}

	Row         struct{ Value, Key runtime.Value }
	KeyProducer interface {
		GetStep(context.Context, runtime.Value) (Step[runtime.Value], error)
	}

	IndexProducer interface {
		AtStep(context.Context, runtime.Int) (Step[runtime.Value], error)
	}

	LookupProducer interface {
		LookupStep(context.Context, runtime.Value) (Step[Lookup], error)
	}

	QueryProducer interface {
		QueryStep(context.Context, runtime.Query) (Step[runtime.List], error)
	}

	CursorProducer interface {
		IterateStep(context.Context) (Step[runtime.Iterator], error)
	}

	RowProducer interface {
		NextStep(context.Context) (Step[Row], error)
	}

	StreamProducer interface {
		SubscribeStep(context.Context, runtime.Subscription) (Step[runtime.Stream], error)
	}
)

// Immediate returns the answer only when no work is pending.
func (s Step[T]) Immediate() (T, bool) { return s.value, s.run == nil }

// Within composes helpers in one operation, without creating a new owner.
// Only the executor or an already-running producer can supply a live scope.
func (s Step[T]) Within(ctx context.Context, scope host.Scope) (T, error) {
	if s.run == nil {
		return s.value, nil
	}

	var zero T

	if scope == nil {
		return zero, runtime.ErrOwnershipUnavailable
	}

	if err := context.Cause(ctx); err != nil {
		return zero, err
	}

	return s.run(ctx, scope)
}
