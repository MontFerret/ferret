package lab

import (
	"context"
	"reflect"
)

// NewGrant records a producer-owned release action for checked transfer.
func NewGrant(release func() error) Grant {
	if release == nil {
		return Grant{}
	}

	return Grant{&duty{release: release}}
}

// Acquire publishes a fresh factory's explicit release before returning its view.
func Acquire[T any](ctx context.Context, open func(context.Context) (T, func() error, error)) (T, error) {
	v, _, err := acquire(ctx, false, open)

	return v, err
}

// Private accepts a fresh duty into the nearest structured scope.
func Private[T any](ctx context.Context, open func(context.Context) (T, func() error, error)) (T, Grant, error) {
	return acquire(ctx, true, open)
}

// Transfer accepts an existing exclusive producer grant. Refusal leaves custody unchanged.
func Transfer(ctx context.Context, g Grant) error {
	r, err := find(ctx)
	if err != nil {
		return err
	}

	if err = locked(r, conditions(ctx, r)); err != nil {
		return err
	}

	x := r.root
	defer x.mu.Unlock()
	b := account(x)
	if g.d == nil {
		return ErrInvalid
	}

	if g.d.owner.Load() != nil {
		if err = check(g, b); err != nil {
			return err
		}

		if g.d.private != nil {
			return ErrForeign
		}

		return nil
	}

	if err = charge(b, x.limit); err != nil {
		return err
	}

	if !g.d.owner.CompareAndSwap(nil, b) {
		b.used--

		return ErrForeign
	}

	insert(g.d, b, nil)

	return nil
}

// Publish moves an explicit private grant before exposure, preserving its charge.
func Publish(ctx context.Context, g Grant) error {
	r, err := find(ctx)
	if err != nil {
		return err
	}

	if err = locked(r, conditions(ctx, r)); err != nil {
		return err
	}

	defer r.root.mu.Unlock()
	b := account(r.root)
	if err = check(g, b); err != nil {
		return err
	}

	if g.d.private != r {
		return ErrForeign
	}

	r.private.Remove(g.d.entry)
	insert(g.d, b, nil)

	return nil
}

// Settle requires exclusive terminal use. The provider must exclude live dependents.
func Settle(ctx context.Context, g Grant) error {
	r, err := find(ctx)
	if err != nil {
		return err
	}

	if err = locked(r, conditions(ctx, r)); err != nil {
		return err
	}

	x := r.root
	b := account(x)
	if err = check(g, b); err != nil {
		x.mu.Unlock()

		return err
	}

	if g.d.private != nil && g.d.private != r {
		x.mu.Unlock()

		return ErrForeign
	}

	if b.pending != 0 {
		x.mu.Unlock()

		return ErrBusy
	}

	f := claim(g.d, b)
	b.pending++
	r.admitted.Add(1)
	x.mu.Unlock()
	err = invoke(f)
	x.mu.Lock()
	b.pending--
	b.used--
	x.mu.Unlock()
	r.admitted.Done()

	return err
}

func account(x *execution) *ledger {
	if x.book == nil {
		x.book = new(ledger)
	}

	return x.book
}

func charge(b *ledger, limit int) error {
	if b.used >= limit {
		return ErrFull
	}

	b.used++
	b.peak = max(b.used, b.peak)

	return nil
}

func insert(d *duty, b *ledger, private *region) {
	d.private = private
	if private != nil {
		d.entry = private.private.PushBack(d)
	} else {
		d.entry = b.live.PushBack(d)
	}
}

func valid(v any) bool {
	if v == nil {
		return false
	}

	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !rv.IsNil()
	}

	return true
}

func acquire[T any](ctx context.Context, private bool, open func(context.Context) (T, func() error, error)) (v T, g Grant, err error) {
	var zero T
	r, err := find(ctx)
	if err != nil {
		return zero, g, err
	}

	all := conditions(ctx, r)
	if err = locked(r, all); err != nil {
		return zero, g, err
	}

	x := r.root
	if open == nil || (private && r.up == nil) {
		x.mu.Unlock()

		return zero, g, ErrInvalid
	}

	b := account(x)
	if err = charge(b, x.limit); err != nil {
		x.mu.Unlock()

		return zero, g, err
	}

	b.pending++
	r.admitted.Add(1)
	x.mu.Unlock()
	var undo func() error
	committed := false
	defer func() {
		if !committed && undo != nil {
			err = combine(err, invoke(undo))
		}

		x.mu.Lock()
		b.pending--
		if !committed {
			b.used--
		}

		x.mu.Unlock()
		r.admitted.Done()
	}()
	// Start and acceptance are separately ordered against sealing.
	if err = locked(r, all); err != nil {
		return zero, g, err
	}

	x.mu.Unlock()
	v, undo, err = open(ctx)
	if err != nil {
		return zero, g, err
	}

	if !valid(v) || undo == nil {
		return zero, g, ErrInvalid
	}

	if err = locked(r, all); err != nil {
		return zero, g, err
	}

	g = NewGrant(undo)
	g.d.owner.Store(b)
	var dst *region
	if private {
		dst = r
	}

	insert(g.d, b, dst)
	committed = true
	x.mu.Unlock()

	return v, g, nil
}

func check(g Grant, b *ledger) error {
	if g.d == nil {
		return ErrInvalid
	}

	switch g.d.owner.Load() {
	case spent:
		return ErrSettled
	case b:
		return nil
	default:
		return ErrForeign
	}
}
