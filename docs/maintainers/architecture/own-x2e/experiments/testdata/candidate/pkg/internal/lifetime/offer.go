package lifetime

import (
	"context"
	"log"
)

type (
	// Offer is embedded in an operation-specific return view. Copying that
	// view copies one pending offer, never a release action.
	Offer   struct{ t *ticket }
	ticket  struct{ scope *Boundary }
	carrier interface{ privateReturn() Offer }
	// Settlement is held internally by a consumer or a cooperating forwarder.
	Settlement struct {
		scope *Boundary
		ended bool
	}
	// ioContext preserves the incoming read's normal Go semantics.
	ioContext struct {
		context.Context
		scope *Boundary
	}
)

func (o Offer) privateReturn() Offer { return o }
func (c ioContext) Value(k any) any {
	if _, ok := k.(key); ok {
		return c.scope
	}
	return c.Context.Value(k)
}

func start(ctx context.Context, mode Mode) (*Settlement, error) {
	p := Lookup(ctx)
	if p == nil {
		return nil, ErrMissing
	}
	if mode != Private && mode != Destination {
		return nil, ErrClaim
	}
	s, e := p.child(ctx, mode == Destination)
	if e != nil {
		return nil, e
	}
	return &Settlement{scope: s}, nil
}

// Declare installs rollback before invoking the producer.
func Declare[T any](ctx context.Context, mode Mode, init func(context.Context, Offer) (T, error)) (value T, err error) {
	h, err := start(ctx, mode)
	if err != nil {
		return value, err
	}
	return produce(ctx, h, init)
}

// Forward must be the first fallible operation after receiving the inner
// return. The old ticket cannot be reused even when the new view is copied.
func Forward[T any](ctx context.Context, mode Mode, inner any, wrap func(context.Context, Offer) (T, error)) (value T, err error) {
	h, err := Receive(ctx, inner, mode)
	if err != nil {
		return value, err
	}
	if h == nil {
		return value, ErrClaim
	}
	return produce(ReadContext(h.scope, ctx), h, wrap)
}

func produce[T any](ctx context.Context, h *Settlement, init func(context.Context, Offer) (T, error)) (value T, err error) {
	defer h.Finish(&err)
	s := h.scope
	t := &ticket{scope: s}
	op := ioContext{ctx, s}
	cs := signals(op, s)
	s.lock()
	err = s.check(cs)
	s.unlock()
	if err != nil {
		return value, err
	}
	value, err = init(op, Offer{t})
	if err == nil {
		c, ok := any(value).(carrier)
		if !ok || c.privateReturn().t != t {
			err = ErrClaim
		}
	}
	if err == nil {
		s.lock()
		defer s.unlock()
		if err = s.check(cs); err == nil {
			s.offer = t
			h.ended = true
			s.leave()
			return
		}
	}
	var zero T
	return zero, err
}

// Receive checks only the optional method on ordinary returns. A canceled
// recipient can still take responsibility for cleanup, never new admission.
func Receive(ctx context.Context, returned any, mode Mode) (*Settlement, error) {
	c, ok := returned.(carrier)
	if !ok {
		return nil, nil
	}
	t := c.privateReturn().t
	if t == nil {
		return nil, ErrClaim
	}
	s := t.scope
	if Lookup(ctx) != s.up {
		return nil, ErrClaim
	}
	s.lock()
	defer s.unlock()
	if s.offer != t || s.check(nil) != nil || (mode != Private && mode != Destination) || s.build != (mode == Destination) {
		return nil, ErrClaim
	}
	s.offer = nil
	s.pending++
	return &Settlement{scope: s}, nil
}

func (h *Settlement) End() error {
	if h == nil {
		return nil
	}
	s := h.scope
	s.lock()
	if h.ended {
		s.unlock()
		return nil
	}
	h.ended = true
	s.stopped = true
	s.leave()
	s.unlock()
	return s.End()
}
func (h *Settlement) Finish(err *error) {
	if p := recover(); p != nil {
		if e := h.End(); e != nil {
			log.Printf("private cleanup during panic: %v", e)
		}
		panic(p)
	}
	*err = Join(*err, h.End())
}
func (h *Settlement) Complete() error {
	if h == nil {
		return nil
	}
	return h.scope.Complete()
}

func Scope(ctx context.Context, fn func(context.Context) error) (err error) {
	h, e := start(ctx, Private)
	if e != nil {
		return e
	}
	defer h.Finish(&err)
	return fn(ioContext{h.scope, h.scope})
}
