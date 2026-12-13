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
		d.local.tail = d.prev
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

// Transfer only accepts an exclusive, never-transferred producer claim.
func Transfer(ctx context.Context, g Grant) error {
	s := Lookup(ctx)
	if s == nil {
		return ErrMissing
	}
	cs := signals(ctx, s)
	root := s.lock()
	defer s.unlock()
	if err := s.check(cs); err != nil {
		return err
	}
	if g.d == nil || g.d.owner.Load() != nil {
		return ErrClaim
	}
	b, err := root.charge()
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

func (g Grant) Publish(ctx context.Context) error {
	s := Lookup(ctx)
	if s == nil {
		return ErrMissing
	}
	cs := signals(ctx, s)
	root := s.lock()
	defer s.unlock()
	if err := s.check(cs); err != nil {
		return err
	}
	d, b := g.d, root.Policy.book
	if b == nil || d == nil || d.owner.Load() != b || d.local != s {
		return ErrClaim
	}
	d.unlink(b)
	d.link(&b.tail)
	return nil
}

// Release is for exclusive terminal use. A producer still owning a refused
// offer can always settle it, including after cancellation.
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
	root := s.lock()
	if e := s.check(nil); e != nil {
		s.unlock()
		return e
	}
	b := root.Policy.book
	if b == nil || d.owner.Load() != b || d.local != nil && d.local != s {
		s.unlock()
		return ErrClaim
	}
	if b.busy != 0 || d.local != nil && s.pending != 0 || d.local == nil && root.pending != 0 {
		s.unlock()
		return ErrBusy
	}
	fn := d.claim(b)
	b.busy++
	s.pending++
	s.unlock()
	err := invoke(fn)
	s.lock()
	b.used--
	b.busy--
	s.leave()
	s.unlock()
	return err
}

func (s *Boundary) staged() *record {
	for d := s.tail; d != nil; d = d.prev {
		if d.stage {
			return d
		}
	}
	return nil
}

// Complete publishes just the staged destination. Other scratch stays private.
func (s *Boundary) Complete() error {
	if s == nil {
		return nil
	}
	s.lock()
	d := s.staged()
	s.unlock()
	if d == nil {
		return nil
	}
	return (Grant{d}).Publish(s)
}

func Acquire[T any](ctx context.Context, mode Mode, open func(context.Context) (T, func() error, error)) (value T, g Grant, err error) {
	s := Lookup(ctx)
	if s == nil {
		return value, g, ErrMissing
	}
	cs := signals(ctx, s)
	root := s.lock()
	if err = s.check(cs); err != nil {
		s.unlock()
		return
	}
	if mode > Destination || mode != Published && s.up == nil || mode == Destination && !s.build {
		s.unlock()
		return value, g, ErrClaim
	}
	b, err := root.charge()
	if err != nil {
		s.unlock()
		return
	}
	s.pending++
	b.busy++
	s.unlock()
	// A returning factory may supply a rollback even on failure. A panicking
	// factory must protect allocations it has not yet returned with local defer.
	var release func() error
	committed := false
	defer func() {
		p := recover()
		if !committed && release != nil {
			rollback := invoke(release)
			if p != nil && rollback != nil {
				log.Printf("rollback during panic: %v", rollback)
			}
			err = Join(err, rollback)
		}
		s.lock()
		if !committed {
			b.used--
			var zero T
			value = zero
		}
		b.busy--
		s.leave()
		s.unlock()
		if p != nil {
			panic(p)
		}
	}()
	value, release, err = open(ctx)
	if err != nil {
		return
	}
	if release == nil {
		err = ErrClaim
		return
	}
	s.lock()
	defer s.unlock()
	if err = s.check(cs); err != nil {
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
		d.link(&s.tail)
	}
	committed = true
	return
}
