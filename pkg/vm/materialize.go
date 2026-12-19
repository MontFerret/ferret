package vm

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// Materialized holds the output of a pure conversion.
	Materialized[T any] struct {
		Value T
	}

	// Materializer converts a borrowed root without publishing resources.
	Materializer[T any] func(runtime.Value) (Materialized[T], error)
)

// Materialize converts an open Result into a typed value using materializer.
// It is a terminal, ownership-aware conversion: each Result may be
// materialized at most once, even if materializer returns an error. Callers
// remain responsible for closing the Result after materialization.
func Materialize[T any](r *Result, materializer Materializer[T]) (T, error) {
	var zero T

	if r == nil {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "result is nil")
	}

	if r.closed {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "result is closed")
	}

	if materializer == nil {
		return zero, runtime.ErrInvalidArgument
	}

	if r.managed.Bound() {
		return materialization.Pure(&r.managed, func(root runtime.Value) (T, error) {
			m, err := materializer(root)

			return m.Value, err
		})
	}

	if r.materialized {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "result is already materialized")
	}

	r.materialized = true

	m, err := materializer(r.root)
	if err != nil {
		return zero, err
	}

	return m.Value, nil
}

// MaterializeContext converts a managed result with fresh admission on its
// remaining budget. Both conversion entry points share one terminal attempt.
// On failure the output is zero and Close still owns accepted publications.
func MaterializeContext[T any](ctx context.Context, r *Result, fn func(context.Context, runtime.Value) (T, error)) (T, error) {
	if r == nil || !r.managed.Bound() {
		var zero T

		return zero, runtime.Error(runtime.ErrInvalidOperation, "managed result required")
	}

	return materialization.MaterializeContext(ctx, &r.managed, fn)
}

// TransferToResult offers an existing canonical acquisition before conversion.
// A rejected offer stays with its current owner. Reoffering a live claim
// already accepted by this result uses no additional capacity.
func TransferToResult(ctx context.Context, r *Result, resource runtime.ManagedResource) error {
	if r == nil || !r.managed.Bound() {
		return runtime.Error(runtime.ErrInvalidOperation, "managed result required")
	}

	return r.managed.Transfer(ctx, resource)
}

// TrackLegacy preserves the default engine and test harness cleanup policy.
// It reports whether a new direct closer was recorded. Managed results always
// refuse this operation. Their producers must use explicit admission instead.
func TrackLegacy(r *Result, v any) bool {
	if r == nil || r.closed || r.managed.Bound() {
		return false
	}

	closer, ok := v.(io.Closer)

	return ok && r.set.Add(closer)
}
