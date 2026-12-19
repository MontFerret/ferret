package lifetime

import (
	"context"
	"log"
)

func NewGrant(release func() error) Grant {
	if release == nil {
		return Grant{}
	}
	return Grant{&record{release: release}}
}

func (d *record) link(tail **record) {
	if *tail != nil {
		(*tail).next = d
	}
	d.prev = *tail
	*tail = d
}

func (d *record) unlink(b *account) {
	if d.prev != nil {
		d.prev.next = d.next
	}
	if d.next != nil {
		d.next.prev = d.prev
	} else if d.local != nil {
		d.local.n.tail = d.prev
	} else {
		b.tail = d.prev
	}
	d.prev, d.next, d.local = nil, nil, nil
}

func (d *record) claim(b *account) func() error {
	d.unlink(b)
	d.owner.Store(spent)
	fn := d.release
	d.release = nil
	return fn
}

// Capture provider channels before locking. Only channel observations occur
// in the critical section. Resolve Err (including a deadline) after unlock.
type signal struct {
	ctx  context.Context
	done <-chan struct{}
}

func (s *signal) Error() string { return "request stopped" }
func resolve(err *error) {
	if c, ok := (*err).(*signal); ok {
		*err = c.ctx.Err()
		if *err == nil {
			*err = context.Canceled
		}
	}
}

type request struct {
	owner, read, r *Boundary
	signals        []signal
}

func (q *request) watch(ctx context.Context) {
	if done := ctx.Done(); done != nil {
		q.signals = append(q.signals, signal{ctx, done})
	}
}
func (q *request) chain(ctx context.Context, s *Boundary) {
	q.watch(ctx)
	for ; s != nil; s = s.up {
		q.watch(s.parent)
	}
}
func prepare(saved, read context.Context) (request, error) {
	s := Lookup(saved)
	if s == nil {
		return request{}, ErrMissing
	}
	q := request{owner: s, r: s.root()}
	q.chain(saved, s)
	if read != nil {
		q.read = Lookup(read)
		if q.read == nil {
			return request{}, ErrMissing
		}
		if q.read.root() != q.r {
			return request{}, ErrClaim
		}
		q.chain(read, q.read)
	}
	return q, nil
}
func (q *request) check() error {
	if !q.owner.live() || !q.read.live() {
		return ErrExpired
	}
	for i := range q.signals {
		select {
		case <-q.signals[i].done:
			return &q.signals[i]
		default:
		}
	}
	return nil
}
func (q *request) charge() (*account, error) {
	if e := q.check(); e != nil {
		return nil, e
	}
	if !q.r.engage() {
		return nil, ErrExpired
	}
	b := q.r.ledger()
	if b.used >= q.r.limit {
		return nil, ErrLimit
	}
	if !q.owner.activate() || !q.read.activate() {
		return nil, ErrExpired
	}
	b.used++
	if b.used > b.peak {
		b.peak = b.used
	}
	return b, nil
}

// Transfer accepts the source-created claim only once, across all accounts.
func Transfer(ctx context.Context, g Grant) (err error) {
	q, err := prepare(ctx, nil)
	if err != nil {
		return err
	}
	defer resolve(&err)
	q.r.mu.Lock()
	defer q.r.mu.Unlock()
	if g.d == nil || g.d.owner.Load() != nil {
		return ErrClaim
	}
	b, err := q.charge()
	if err != nil {
		return err
	}
	if !g.d.owner.CompareAndSwap(nil, b) {
		b.used--
		return ErrClaim
	}
	g.d.link(&b.tail)
	return nil
}
func (g Grant) Publish(ctx context.Context) (err error) {
	q, err := prepare(ctx, nil)
	if err != nil {
		return err
	}
	defer resolve(&err)
	q.r.mu.Lock()
	defer q.r.mu.Unlock()
	if e := q.check(); e != nil {
		return e
	}
	d, s := g.d, q.owner
	if s.up == nil || s.n == nil || d == nil || d.owner.Load() != s.n.b || d.local != s {
		return ErrClaim
	}
	b := s.n.b
	d.unlink(b)
	d.link(&b.tail)
	return nil
}

// Release permits a refused source to settle its own grant. Once accepted,
// require the current owner and refuse while a dependency could be active.
func (g Grant) Release(ctx context.Context) error {
	d := g.d
	if d == nil {
		return ErrClaim
	}
	if d.owner.CompareAndSwap(nil, spent) {
		fn := d.release
		d.release = nil
		return invoke(fn)
	}
	s := Lookup(ctx)
	if s == nil {
		return ErrMissing
	}
	r := s.root()
	r.mu.Lock()
	if !s.live() {
		r.mu.Unlock()
		return ErrExpired
	}
	if r.n == nil || d.owner.Load() != r.n.b {
		r.mu.Unlock()
		return ErrClaim
	}
	b := r.n.b
	if d.local != s && (d.local != nil || s != r || r.result) {
		r.mu.Unlock()
		return ErrClaim
	}
	if b.busy != 0 || s.n.first != nil {
		r.mu.Unlock()
		return ErrBusy
	}
	fn := d.claim(b)
	b.busy++
	s.add(1)
	r.mu.Unlock()
	e := invoke(fn)
	r.mu.Lock()
	s.add(-1)
	b.busy--
	b.used--
	b.wake()
	r.mu.Unlock()
	return e
}
func (s *Boundary) staged() *record {
	if s.n != nil {
		for d := s.n.tail; d != nil; d = d.prev {
			if d.stage {
				return d
			}
		}
	}
	return nil
}

// Complete only promotes the designated backing. Use the operation itself
// for final validation, even when New masked the caller's cancellation.
func (s *Boundary) Complete() error {
	if s == nil || s.state.Load() == idle {
		return nil
	}
	r := s.root()
	r.mu.Lock()
	// A terminal may already have drained this destination and unlinked
	// its node. Absence of a stage would then be a false success.
	if !s.live() {
		r.mu.Unlock()
		return ErrExpired
	}
	d := s.staged()
	r.mu.Unlock()
	if d == nil {
		return nil
	}
	return (Grant{d}).Publish(s)
}

func Acquire[T any](ctx context.Context, mode Mode, open func(context.Context) (T, func() error, error)) (T, Grant, error) {
	return acquire(ctx, nil, mode, open)
}
func AcquirePrivate[T any](saved, read context.Context, open func(context.Context) (T, func() error, error)) (T, error) {
	if read == nil {
		var zero T
		return zero, ErrMissing
	}
	v, _, e := acquire(saved, read, Private, open)
	return v, e
}
func acquire[T any](ctx, read context.Context, mode Mode, open func(context.Context) (T, func() error, error)) (value T, g Grant, err error) {
	q, err := prepare(ctx, read)
	if err != nil {
		return
	}
	s, r := q.owner, q.r
	if mode > Destination || mode != Published && s.up == nil || mode == Destination && s.limit != -1 {
		return value, g, ErrClaim
	}
	defer resolve(&err)
	r.mu.Lock()
	b, err := q.charge()
	if err != nil {
		r.mu.Unlock()
		return
	}
	s.add(1)
	q.read.add(1)
	b.busy++
	r.mu.Unlock()
	var release func() error
	committed := false
	defer func() {
		p := recover()
		if !committed && release != nil {
			resolve(&err)
			rollback := invoke(release)
			if p != nil && rollback != nil {
				log.Printf("rollback during panic: %v", rollback)
			}
			err = Join(err, rollback)
		}
		r.mu.Lock()
		if !committed {
			b.used--
			var zero T
			value = zero
		}
		b.busy--
		s.add(-1)
		q.read.add(-1)
		b.wake()
		r.mu.Unlock()
		if p != nil {
			panic(p)
		}
	}()
	if read != nil {
		ctx = read
	}
	value, release, err = open(ctx)
	if err != nil {
		return
	}
	if release == nil {
		err = ErrClaim
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err = q.check(); err != nil {
		return
	}
	if mode == Destination && s.staged() != nil {
		err = ErrClaim
		return
	}
	g = NewGrant(release)
	d := g.d
	d.owner.Store(b)
	if mode == Published {
		d.link(&b.tail)
	} else {
		d.local = s
		d.stage = mode == Destination
		d.link(&s.n.tail)
	}
	committed = true
	return
}
