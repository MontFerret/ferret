package vm

import (
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	Result struct {
		root                             runtime.Value
		policy                           lifetime.Policy
		fault                            error
		closed, materialized, converting bool
	}
	Materialized[T any] struct{ Value T }
	Materializer[T any] func(runtime.Value) (Materialized[T], error)
)

func newResult(root runtime.Value) *Result {
	r := new(Result)
	r.reset(root)
	return r
}

func (r *Result) reset(root runtime.Value) {
	*r = Result{root: normalizeValue(root), policy: lifetime.Policy{Limit: 256}}
}

// Materialize retains the ordinary value-only conversion.
func Materialize[T any](r *Result, materializer Materializer[T]) (T, error) {
	var zero T
	if r == nil {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "result is nil")
	}
	if r.closed {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "result is closed")
	}
	if r.materialized {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "result is already materialized")
	}
	r.materialized = true
	r.converting = true
	defer func() { r.converting = false }()
	v, err := materializer(r.root)
	if err != nil {
		return zero, err
	}
	return v.Value, nil
}

func (r *Result) Root() runtime.Value {
	if r == nil || r.closed {
		return runtime.None
	}
	return r.root
}

func (r *Result) Close() error {
	if r == nil || r.closed {
		return nil
	}
	if r.converting {
		return lifetime.ErrBusy
	}
	p, fault := r.policy, r.fault
	*r = Result{closed: true}
	return lifetime.Join(fault, p.Close())
}
