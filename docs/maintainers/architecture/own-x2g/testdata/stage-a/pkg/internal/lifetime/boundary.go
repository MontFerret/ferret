// Package lifetime keeps physical obligations separate from Go values.
package lifetime

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

// Only changed in the benchmark-only N export.
const Automatic = true

type (
	key struct{}
	// The context chain is immutable. Only the root mutex is used. No
	// registration or waitable state exists merely because a caller saved ctx.
	Boundary struct {
		parent context.Context
		up     *Boundary
		n      *node
		limit  int // on a child -1 marks a destination boundary
		mu     sync.Mutex
		state  atomic.Uint32
		result bool // immutable on the root, including before the first reservation
	}
	// Linked until the last callback returns. A first reservation activates
	// the entire path, even ancestors with no private duties of their own.
	node struct {
		b                 *account
		first, prev, next *Boundary
		tail              *record
		pending           int
	}
	account struct {
		root             node
		tail             *record
		used, peak, busy int
		wait             *sync.Cond
	}
	// Root names the boundary returned by Begin. Stage A keeps one shape.
	Root   = Boundary
	Policy struct {
		Limit int
		book  *account
	}
	Mode   uint8
	Grant  struct{ d *record }
	record struct {
		owner      atomic.Pointer[account]
		local      *Boundary
		prev, next *record
		release    func() error
		stage      bool
	}
)

const (
	Published Mode = iota
	Private
	Destination
)

// A child is idle until its first reservation links it. A root is idle only
// while it has never admitted anything: no account, linked child, pending
// reference or record can exist. charge moves a root to active before the
// account is created, and a resumed account starts there. sealed is a root
// stopped while still idle. It sorts with stopped for live.
const (
	idle uint32 = iota
	active
	stopped
	sealed
	closing
	ended
)

var (
	ErrExpired = errors.New("expired resource authority")
	ErrMissing = errors.New("no resource authority")
	ErrLimit   = errors.New("resource limit")
	ErrClaim   = errors.New("invalid resource claim")
	ErrBusy    = errors.New("pending resource work")
	spent      = new(account)
)

func Begin(ctx context.Context, p Policy) *Boundary {
	s := &Boundary{parent: ctx, limit: p.Limit}
	if p.book != nil {
		s.n = &p.book.root
		s.state.Store(active)
	}
	return s
}

// BeginResult lends the result budget to one conversion or transfer.
// Custody belongs to the result even if there is no account to resume.
func BeginResult(ctx context.Context, p Policy) *Boundary {
	r := Begin(ctx, p)
	r.result = true
	return r
}

func (s *Boundary) Deadline() (time.Time, bool) { return s.parent.Deadline() }
func (s *Boundary) Done() <-chan struct{}       { return s.parent.Done() }
func (s *Boundary) Err() error                  { return s.parent.Err() }
func (s *Boundary) Value(k any) any {
	if _, ok := k.(key); ok {
		return s
	}
	return s.parent.Value(k)
}
func Lookup(ctx context.Context) *Boundary {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(key{}).(*Boundary)
	return s
}
func Open(ctx context.Context, build bool) (context.Context, *Boundary) {
	if p := Lookup(ctx); p != nil {
		s := new(Boundary)
		s.Init(ctx, p, build)
		return s, s
	}
	return ctx, nil
}
func (s *Boundary) Init(ctx context.Context, p *Boundary, build bool) {
	s.parent, s.up = ctx, p
	if build {
		s.limit = -1
	}
}
func (s *Boundary) root() *Boundary {
	for s.up != nil {
		s = s.up
	}
	return s
}
func (s *Boundary) live() bool {
	for ; s != nil; s = s.up {
		if s.state.Load() >= stopped {
			return false
		}
	}
	return true
}

// activate runs under root.mu. A concurrent empty End may win the CAS on
// any level. An activated ancestor remains endable even on refusal.
func (s *Boundary) activate() bool {
	if s == nil {
		return true
	}
	if s.up == nil {
		return s.live()
	}
	if !s.up.activate() {
		return false
	}
	if s.state.CompareAndSwap(idle, active) {
		p := s.up.n
		s.n = &node{b: p.b, next: p.first}
		if p.first != nil {
			p.first.n.prev = s
		}
		p.first = s
	}
	return s.state.Load() == active
}

// engage runs under the root lock, before the account can exist. It loses
// to a Stop or Detach that sealed the root while it had admitted nothing.
func (r *Boundary) engage() bool {
	st := r.state.Load()
	return st == active || st == idle && r.state.CompareAndSwap(idle, active)
}
func (r *Boundary) ledger() *account {
	if r.n == nil {
		b := new(account)
		b.root.b = b
		r.n = &b.root
	}
	return r.n.b
}
func (s *Boundary) add(delta int) {
	for ; s != nil; s = s.up {
		s.n.pending += delta
	}
}
func (b *account) wake() {
	if b.wait != nil {
		b.wait.Broadcast()
	}
}
func (b *account) join(r *Boundary) {
	if b.wait == nil {
		b.wait = sync.NewCond(&r.mu)
	}
	b.wait.Wait()
}

// Stop is the VM terminal's admission barrier, before guard unwind. A root
// that never admitted is sealed on its state word alone.
func (s *Boundary) Stop() {
	if s.state.CompareAndSwap(idle, sealed) {
		return
	}
	s.stop()
}
func (s *Boundary) stop() {
	s.mu.Lock()
	if s.state.Load() < stopped {
		s.state.Store(stopped)
	}
	s.mu.Unlock()
}

// drain is entered and left with the root lock held. A competing end
// remains linked until all its physical work has finished.
func (s *Boundary) drain(r *Boundary) (err error) {
	if s.state.Load() == ended {
		return nil
	}
	n := s.n
	if s.state.Load() == closing {
		for s.state.Load() != ended {
			n.b.join(r)
		}
		return nil
	}
	s.state.Store(closing)
	if n != nil {
		b := n.b
		for n.pending != 0 {
			b.join(r)
		}
		for n.first != nil {
			err = Join(err, n.first.drain(r))
		}
		for n.tail != nil {
			fn := n.tail.claim(b)
			b.busy++
			r.mu.Unlock()
			e := invoke(fn)
			r.mu.Lock()
			err = Join(err, e)
			b.used--
			b.busy--
		}
		if s.up != nil {
			if n.prev == nil {
				s.up.n.first = n.next
			} else {
				n.prev.n.next = n.next
			}
			if n.next != nil {
				n.next.n.prev = n.prev
			}
			s.n = nil
		}
		b.wake()
	}
	s.state.Store(ended)
	return err
}

func (s *Boundary) End() error {
	if s == nil {
		return nil
	}
	if s.up == nil {
		p, err := s.Detach()
		return Join(err, p.Close())
	}
	if s.state.CompareAndSwap(idle, ended) {
		return nil
	}
	r := s.root()
	r.mu.Lock()
	defer r.mu.Unlock()
	return s.drain(r)
}
func (s *Boundary) Finish(err *error) {
	if p := recover(); p != nil {
		if e := s.End(); e != nil {
			log.Printf("private cleanup during panic: %v", e)
		}
		panic(p)
	}
	*err = Join(*err, s.End())
}

// empty ends a root that never admitted. Nothing can be linked or pending,
// so there is no account to hand off and no work to join.
func (r *Boundary) empty() bool {
	for st := r.state.Load(); st == idle || st == sealed; st = r.state.Load() {
		if r.state.CompareAndSwap(st, ended) {
			return true
		}
	}
	return false
}
func (r *Boundary) Detach() (Policy, error) {
	if r.empty() {
		return Policy{Limit: r.limit}, nil
	}
	return r.detach()
}
func (r *Boundary) detach() (Policy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// empty failed, so the root is engaged. It can never return to idle or
	// sealed, and from here its state changes only under this lock.
	if r.state.Load() >= closing {
		return Policy{}, r.drain(r)
	}
	err := r.drain(r)
	p := Policy{Limit: r.limit}
	if r.n != nil {
		p.book = r.n.b
		p.book.wait = nil
		r.n = nil
	}
	return p, err
}

func (p Policy) Close() (err error) {
	if b := p.book; b != nil {
		for b.tail != nil {
			err = Join(err, invoke(b.tail.claim(b)))
			b.used--
		}
	}
	return err
}
func (p Policy) Count() int {
	if p.book == nil {
		return 0
	}
	return p.book.used
}
func (s *Boundary) Stats() (used, peak, busy int) {
	r := s.root()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n != nil {
		b := r.n.b
		return b.used, b.peak, b.busy
	}
	return
}
func Join(a, b error) error {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return errors.Join(a, b)
}
func invoke(fn func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("release panic: %v", p)
		}
	}()
	return fn()
}
