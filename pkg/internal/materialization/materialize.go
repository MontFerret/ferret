package materialization

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Materializer converts a borrowed root. Register fresh obligations before publication.
type Materializer[T any] func(runtime.CallContext, runtime.Value) (T, error)

// Materialize consumes the result's single conversion attempt. The caller owns
// Close, including when conversion returns an error or propagates a panic.
func Materialize[T any](ctx context.Context, r *Result, fn Materializer[T]) (T, error) {
	var zero T
	if !r.open() || r.state.materialized {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "result is unavailable for materialization")
	}
	if ctx == nil || fn == nil {
		return zero, runtime.Error(runtime.ErrInvalidArgument, "context and materializer are required")
	}
	r.state.materialized = true
	outer := cleanup.ScopeOf(ctx)
	var reporter func(error)
	if outer != nil {
		reporter = outer.Reporter()
	}
	scope := cleanup.NewScope(reporter)
	returned := false
	defer func() {
		if !returned {
			outer.Defer(scope.Seal())
		}
	}()
	value, err := invocation.Invoke(cleanup.WithScope(ctx, scope), r.state.owner, func(call runtime.CallContext) (T, error) { return fn(call, r.state.root) })
	returned = true
	err = cleanup.WithFailures(err, scope.Seal())
	if err != nil {
		return zero, err
	}
	return value, nil
}
