package materialization

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Materializer is the original isolated materializer used by staged codecs.
type Materializer[T any] func(runtime.CallContext, runtime.Value) (T, error)

// Materialize keeps isolated codec admission scoped to the original callback.
func Materialize[T any](ctx context.Context, r *Result, fn Materializer[T]) (T, error) {
	var zero T

	if ctx == nil || fn == nil {
		return zero, runtime.Error(runtime.ErrInvalidArgument, "context and materializer are required")
	}

	return convert(r, func(s *resultState) (T, error) {
		return invocation.Invoke(ctx, s.owner, func(call runtime.CallContext) (T, error) {
			return fn(call, s.root)
		})
	})
}

// Pure consumes the same single conversion attempt without issuing authority.
func Pure[T any](r *Result, fn func(runtime.Value) (T, error)) (T, error) {
	return convert(r, func(s *resultState) (T, error) { return fn(s.root) })
}

// MaterializeContext binds a fresh permit to the remaining account. A failed
// or canceled conversion consumes the attempt and keeps accepted publications.
func MaterializeContext[T any](ctx context.Context, r *Result, fn func(context.Context, runtime.Value) (T, error)) (T, error) {
	var zero T

	if ctx == nil || fn == nil {
		return zero, runtime.Error(runtime.ErrInvalidArgument, "context and materializer are required")
	}

	return convert(r, func(s *resultState) (T, error) {
		if err := ownership.Cancellation(ctx); err != nil {
			return zero, err
		}

		request, permit := invocation.Bind(ctx, s.owner, s.reporter)
		defer permit.Seal()

		value, err := fn(request, s.root)
		if err != nil {
			return zero, ownership.WithCancellationCause(ctx, err)
		}

		return value, ownership.Cancellation(ctx)
	})
}

func convert[T any](r *Result, fn func(*resultState) (T, error)) (T, error) {
	var zero T

	s, err := r.begin(true)
	if err != nil {
		return zero, err
	}
	defer s.finish()

	value, err := fn(s)
	if err != nil {
		return zero, err
	}

	return value, nil
}
