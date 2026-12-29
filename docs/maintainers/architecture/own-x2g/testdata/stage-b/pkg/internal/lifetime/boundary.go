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
	// Root owns one execution or conversion policy. Only the root has a
	// mutex and a limit. The context chain below it is immutable. No
	// registration or waitable state exists merely because a caller saved ctx.
	Root struct {
		parent context.Context
		n      *node
		limit  int
		mu     sync.Mutex
		state  atomic.Uint32
		result bool // immutable, including before the first reservation
	}
	// Boundary is one private consumer scope below a root. It carries only
	// what a scope needs, so an unused one costs a single small allocation.
	Boundary struct {
		parent context.Context
		up     *Boundary // enclosing scope, nil directly below the root
		r      *Root
		n      *node
		state  atomic.Uint32
		build  bool // destination boundary
	}
	// handle is the authority found in a context: a root, or a scope and
	// its root. The zero handle is no authority.
	handle struct {
		r *Root
		s *Boundary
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

// A scope is idle until its first reservation links it. A root is idle only
// while it has never admitted anything: no account, linked scope, pending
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

func Begin(ctx context.Context, p Policy) *Root {
	r := &Root{parent: ctx, limit: p.Limit}
	if p.book != nil {
		r.n = &p.book.root
		r.state.Store(active)
	}
	return r
}

// BeginResult lends the result budget to one conversion or transfer.
// Custody belongs to the result even if there is no account to resume.
func BeginResult(ctx context.Context, p Policy) *Root {
	r := Begin(ctx, p)
	r.result = true
	return r
}

func (r *Root) Deadline() (time.Time, bool) { return r.parent.Deadline() }
func (r *Root) Done() <-chan struct{}       { return r.parent.Done() }
func (r *Root) Err() error                  { return r.parent.Err() }
func (r *Root) Value(k any) any {
	if _, ok := k.(key); ok {
		return r
	}
	return r.parent.Value(k)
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
func lookup(ctx context.Context) handle {
	if ctx != nil {
		switch v := ctx.Value(key{}).(type) {
		case *Boundary:
			return handle{v.r, v}
		case *Root:
			return handle{v, nil}
		}
	}
	return handle{}
}
func Open(ctx context.Context, build bool) (context.Context, *Boundary) {
	if p := lookup(ctx); p.r != nil {
		s := &Boundary{parent: ctx, up: p.s, r: p.r, build: build}
		return s, s
	}
	return ctx, nil
}

// Enter makes caller-embedded storage a scope of ctx. A structurally
// enclosing scope, when given, is the parent instead of the one in ctx.
// It reports false, leaving s unentered, when ctx carries no authority.
func (s *Boundary) Enter(ctx context.Context, enclosing *Boundary, build bool) bool {
	p := lookup(ctx)
	if p.r == nil {
		return false
	}
	if enclosing != nil {
		p = handle{enclosing.r, enclosing}
	}
	s.parent, s.up, s.r, s.build = ctx, p.s, p.r, build
	return true
}

// Entered reports whether Enter or Open made s a scope.
func (s *Boundary) Entered() bool { return s.r != nil }

func (r *Root) live() bool { return r.state.Load() < stopped }
func (s *Boundary) live() bool {
	return handle{s.r, s}.live()
}
func (h handle) live() bool {
	for s := h.s; s != nil; s = s.up {
		if s.state.Load() >= stopped {
			return false
		}
	}
	return h.r == nil || h.r.live()
}

// activate runs under the root lock, after the account exists. A concurrent
// empty End may win the CAS on any level. An activated ancestor remains
// endable even on refusal.
func (h handle) activate() bool {
	if h.s != nil {
		return h.s.activate()
	}
	return h.r == nil || h.r.live()
}
func (s *Boundary) activate() bool {
	p := s.r.n
	if s.up != nil {
		if !s.up.activate() {
			return false
		}
		p = s.up.n
	} else if !s.r.live() {
		return false
	}
	if s.state.CompareAndSwap(idle, active) {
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
func (r *Root) engage() bool {
	st := r.state.Load()
	return st == active || st == idle && r.state.CompareAndSwap(idle, active)
}
func (r *Root) ledger() *account {
	if r.n == nil {
		b := new(account)
		b.root.b = b
		r.n = &b.root
	}
	return r.n.b
}
func (h handle) add(delta int) {
	if h.r == nil {
		return
	}
	for s := h.s; s != nil; s = s.up {
		s.n.pending += delta
	}
	h.r.n.pending += delta
}
func (b *account) wake() {
	if b.wait != nil {
		b.wait.Broadcast()
	}
}
func (b *account) join(r *Root) {
	if b.wait == nil {
		b.wait = sync.NewCond(&r.mu)
	}
	b.wait.Wait()
}

// Stop is the VM terminal's admission barrier, before guard unwind. A root
// that never admitted is sealed on its state word alone.
func (r *Root) Stop() {
	if r.state.CompareAndSwap(idle, sealed) {
		return
	}
	r.stop()
}
func (r *Root) stop() {
	r.mu.Lock()
	if r.state.Load() < stopped {
		r.state.Store(stopped)
	}
	r.mu.Unlock()
}

// settle is entered and left with the root lock held. It waits for pending
// work, finishes dependent scopes, then pops local records newest first.
func (n *node) settle(r *Root) (err error) {
	b := n.b
	for n.pending != 0 {
		b.join(r)
	}
	for n.first != nil {
		err = Join(err, n.first.drain())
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
	return err
}

// drain is entered and left with the root lock held. A competing end
// remains linked until all its physical work has finished.
func (s *Boundary) drain() (err error) {
	if s.state.Load() == ended {
		return nil
	}
	r, n := s.r, s.n
	if s.state.Load() == closing {
		for s.state.Load() != ended {
			n.b.join(r)
		}
		return nil
	}
	s.state.Store(closing)
	if n != nil {
		err = n.settle(r)
		p := r.n
		if s.up != nil {
			p = s.up.n
		}
		if n.prev == nil {
			p.first = n.next
		} else {
			n.prev.n.next = n.next
		}
		if n.next != nil {
			n.next.n.prev = n.prev
		}
		s.n = nil
		n.b.wake()
	}
	s.state.Store(ended)
	return err
}
func (r *Root) drain() (err error) {
	if r.state.Load() == ended {
		return nil
	}
	n := r.n
	if r.state.Load() == closing {
		for r.state.Load() != ended {
			n.b.join(r)
		}
		return nil
	}
	r.state.Store(closing)
	if n != nil {
		err = n.settle(r)
		n.b.wake()
	}
	r.state.Store(ended)
	return err
}

func (s *Boundary) End() error {
	if s == nil {
		return nil
	}
	if s.state.CompareAndSwap(idle, ended) {
		return nil
	}
	r := s.r
	if r == nil {
		// Storage that was never entered has nothing to drain.
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return s.drain()
}
func (r *Root) End() error {
	if r == nil {
		return nil
	}
	p, err := r.Detach()
	return Join(err, p.Close())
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
func (r *Root) empty() bool {
	for st := r.state.Load(); st == idle || st == sealed; st = r.state.Load() {
		if r.state.CompareAndSwap(st, ended) {
			return true
		}
	}
	return false
}
func (r *Root) Detach() (Policy, error) {
	if r.empty() {
		return Policy{Limit: r.limit}, nil
	}
	return r.detach()
}
func (r *Root) detach() (Policy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// empty failed, so the root is engaged. It can never return to idle or
	// sealed, and from here its state changes only under this lock.
	if r.state.Load() >= closing {
		return Policy{}, r.drain()
	}
	err := r.drain()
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
func (r *Root) Stats() (used, peak, busy int) {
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
