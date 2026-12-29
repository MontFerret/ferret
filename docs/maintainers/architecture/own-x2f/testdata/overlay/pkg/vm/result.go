package vm

import (
	"context"
	"log"
	"sync"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	Result struct {
		mu                         sync.Mutex
		root                       runtime.Value
		policy                     lifetime.Policy
		closed, materialized, busy bool
	}
	Materialized[T any] struct{ Value T }
	Materializer[T any] func(runtime.Value) (Materialized[T], error)
)

func newResult(root runtime.Value) *Result { r := new(Result); r.reset(root); return r }
func (r *Result) reset(root runtime.Value) {
	*r = Result{root: normalizeValue(root), policy: lifetime.Policy{Limit: 256}}
}
func (r *Result) Root() runtime.Value {
	if r == nil {
		return runtime.None
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return runtime.None
	}
	return r.root
}
func (r *Result) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	if r.busy {
		r.mu.Unlock()
		return lifetime.ErrBusy
	}
	p := r.policy
	r.closed, r.root, r.policy = true, nil, lifetime.Policy{}
	r.mu.Unlock()
	return p.Close()
}

// Only the admitted callback may access policy until leave. Never hold
// the result lock over callbacks, admission, barriers or cleanup.
func (r *Result) enter(convert bool) error {
	if r == nil {
		if convert {
			return runtime.Error(runtime.ErrInvalidOperation, "result is nil")
		}
		return lifetime.ErrExpired
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.materialized {
		if convert {
			if r.closed {
				return runtime.Error(runtime.ErrInvalidOperation, "result is closed")
			}
			return runtime.Error(runtime.ErrInvalidOperation, "result is already materialized")
		}
		return lifetime.ErrExpired
	}
	if r.busy {
		return lifetime.ErrBusy
	}
	r.busy = true
	r.materialized = convert
	return nil
}
func (r *Result) leave() { r.mu.Lock(); r.busy = false; r.mu.Unlock() }

func Materialize[T any](r *Result, materializer Materializer[T]) (T, error) {
	var zero T
	if materializer == nil {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "invalid conversion")
	}
	if e := r.enter(true); e != nil {
		return zero, e
	}
	defer r.leave()
	v, e := materializer(r.root)
	if e != nil {
		return zero, e
	}
	return v.Value, nil
}

// MaterializeContext consumes the same attempt as Materialize. Committed
// publications survive conversion failure. Private leftovers end here.
func MaterializeContext[T any](ctx context.Context, r *Result, fn func(context.Context, runtime.Value) (T, error)) (out T, err error) {
	var zero T
	if ctx == nil || fn == nil || r.enter(true) != nil {
		return zero, runtime.Error(runtime.ErrInvalidOperation, "invalid conversion")
	}
	defer r.leave()
	b := lifetime.BeginResult(ctx, r.policy)
	defer func() {
		var fault error
		r.policy, fault = b.Detach()
		err = lifetime.Join(err, fault)
		if err != nil {
			out = zero
		}
		if p := recover(); p != nil {
			if fault != nil {
				log.Printf("conversion cleanup during panic: %v", fault)
			}
			panic(p)
		}
	}()
	if e := ctx.Err(); e != nil {
		return zero, e
	}
	return fn(b, r.root)
}

// TransferToResult admits one unclaimed duty before conversion.
func TransferToResult(ctx context.Context, r *Result, g runtime.Grant) (err error) {
	if ctx == nil {
		return lifetime.ErrMissing
	}
	if err = r.enter(false); err != nil {
		return err
	}
	defer r.leave()
	b := lifetime.BeginResult(ctx, r.policy)
	defer func() {
		var fault error
		r.policy, fault = b.Detach()
		err = lifetime.Join(err, fault)
	}()
	return lifetime.Transfer(b, g)
}
