// Package lab is an isolated OWN.X2c experiment. It changes no Ferret packages.
package lab

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
)

var (
	ErrMissing = errors.New("unmanaged")
	ErrExpired = errors.New("expired")
	ErrFull    = errors.New("limit")
	ErrInvalid = errors.New("invalid grant or private boundary")
	ErrForeign = errors.New("wrong custodian")
	ErrSettled = errors.New("settled")
	ErrBusy    = errors.New("work pending")
)

type (
	key    struct{}
	signal struct {
		ch  <-chan struct{}
		ctx context.Context
	}
	// Only this revocable link is exposed via Context.Value.
	link   struct{ target atomic.Pointer[region] }
	region struct {
		parent   context.Context
		up       *region
		root     *execution
		private  list.List
		admitted sync.WaitGroup
		sealed   bool
	}
	execution struct {
		mu     sync.Mutex
		limit  int
		book   *ledger
		report func(error)
	}
	ledger struct {
		live                list.List
		used, peak, pending int
	}
	// Result models the account beside a raw root. Serialize use and never copy it.
	Result struct {
		book                          *ledger
		report                        func(error)
		limit                         int
		closed, converting, attempted bool
	}
	// Grant identifies one release obligation. Its zero value is invalid.
	Grant struct{ d *duty }
	duty  struct {
		owner   atomic.Pointer[ledger]
		private *region
		entry   *list.Element
		release func() error
	}
)

var spent = new(ledger)

// WithScope protects work that cannot outlive its consumer.
func WithScope(ctx context.Context, fn func(context.Context) error) (err error) {
	r, err := find(ctx)
	if err != nil {
		return err
	}

	if err = locked(r, conditions(ctx, r)); err != nil {
		return err
	}

	r.admitted.Add(1)
	r.root.mu.Unlock()
	defer r.admitted.Done()
	child := &region{parent: ctx, root: r.root, up: r}
	scoped := bind(ctx, child)
	defer func() {
		cleanup := finish(scoped, child)
		if p := recover(); p != nil {
			reportFault(r.root.report, cleanup)
			panic(p)
		}

		err = combine(err, cleanup)
	}()

	return fn(scoped)
}

// Run explicitly starts an independent execution. The caller disposes its result.
func Run(parent context.Context, limit int, report func(error), fn func(context.Context) error) (out *Result, err error) {
	ctx, r := begin(parent, limit, nil, report)
	defer func() {
		err = combine(err, finish(ctx, r))
		out = &Result{book: r.root.book, limit: limit, report: report}
		if p := recover(); p != nil {
			reportFault(report, out.Close())
			panic(p)
		}

		if err != nil {
			err = combine(err, out.Close())
			out = nil
		}
	}()
	err = fn(ctx)
	if err == nil && parent.Err() != nil {
		err = combine(parent.Err(), context.Cause(parent))
	}

	return
}

func begin(parent context.Context, limit int, book *ledger, report func(error)) (context.Context, *region) {
	if parent == nil || limit < 1 {
		panic("invalid fixture")
	}

	state := new(struct {
		execution
		region
	})
	state.execution = execution{limit: limit, book: book, report: report}
	r := &state.region
	r.parent, r.root = parent, &state.execution

	return bind(parent, r), r
}

func bind(parent context.Context, r *region) context.Context {
	l := new(link)
	l.target.Store(r)

	return context.WithValue(parent, key{}, l)
}

func find(ctx context.Context) (*region, error) {
	if ctx == nil {
		return nil, ErrMissing
	}

	l, _ := ctx.Value(key{}).(*link)
	if l == nil {
		return nil, ErrMissing
	}

	r := l.target.Load()
	if r == nil {
		return nil, ErrExpired
	}

	return r, nil
}

// Capture Done outside the lock. Each managed boundary preserves its own
// cancellation condition even if a descendant uses WithoutCancel.
func conditions(ctx context.Context, r *region) []signal {
	var all []signal
	for ; r != nil; r = r.up {
		if ch := r.parent.Done(); ch != nil {
			all = append(all, signal{ch, r.parent})
		}
	}

	if ch := ctx.Done(); ch != nil {
		all = append(all, signal{ch, ctx})
	}

	return all
}

// locked returns with the execution lock held only on success.
func locked(r *region, all []signal) error {
	x := r.root
	x.mu.Lock()
	for p := r; p != nil; p = p.up {
		if p.sealed {
			x.mu.Unlock()

			return ErrExpired
		}
	}

	for _, s := range all {
		select {
		case <-s.ch:
			x.mu.Unlock()

			return combine(s.ctx.Err(), context.Cause(s.ctx))
		default:
		}
	}

	return nil
}

func combine(primary, other error) error {
	if other == nil {
		return primary
	}

	if primary == nil {
		return other
	}

	return errors.Join(primary, other)
}

func invoke(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if cause, ok := v.(error); ok {
				err = fmt.Errorf("cleanup panic: %w", cause)
			} else {
				err = fmt.Errorf("cleanup panic: %v", v)
			}
		}
	}()

	return f()
}

func reportFault(sink func(error), err error) {
	if err == nil {
		return
	}

	if sink != nil && invoke(func() error { sink(err); return nil }) == nil {
		return
	}

	log.Print("undelivered cleanup failure: ", err)
}

// No provider, reporter or context method runs under the account lock.
func claim(d *duty, b *ledger) func() error {
	entries := &b.live
	if d.private != nil {
		entries = &d.private.private
	}

	entries.Remove(d.entry)
	f := d.release
	d.release, d.private, d.entry = nil, nil, nil
	d.owner.Store(spent)

	return f
}

func drain(x *execution, entries *list.List) error {
	var err error
	for {
		x.mu.Lock()
		e := entries.Back()
		if e == nil {
			x.mu.Unlock()

			return err
		}

		f := claim(e.Value.(*duty), x.book)
		x.book.pending++
		x.mu.Unlock()
		err = combine(err, invoke(f))
		x.mu.Lock()
		x.book.pending--
		x.book.used--
		x.mu.Unlock()
	}
}

func finish(ctx context.Context, r *region) error {
	l := ctx.Value(key{}).(*link)
	x := r.root
	x.mu.Lock()
	r.sealed = true
	l.target.Store(nil)
	x.mu.Unlock()
	r.admitted.Wait()
	if r.private.Len() == 0 {
		return nil
	}

	return drain(x, &r.private)
}
