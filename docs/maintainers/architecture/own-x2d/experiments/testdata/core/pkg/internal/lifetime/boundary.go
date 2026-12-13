// Package lifetime owns the experimental admission and settlement protocol.
package lifetime

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
)

type (
	key struct{}
	// Boundary doubles as the derived context and its one-shot settlement handle.
	// Children register with their parent until all cleanup has returned.
	Boundary struct {
		context.Context
		up      *Boundary
		mu      sync.Mutex
		closed  bool
		stopped bool
		build   bool
		pending int32
		wait    chan struct{}
		tail    *record
		Policy  Policy
	}
	// Policy travels by value even when there is no account.
	Policy struct {
		Limit int
		book  *account
	}
	account struct {
		tail             *record
		used, busy, peak int
	}
	Grant  struct{ d *record }
	record struct {
		owner      atomic.Pointer[account]
		local      *Boundary
		prev, next *record
		release    func() error
		stage      bool
	}
	Mode uint8
)

const (
	Published Mode = iota
	Private
	Destination
)

var (
	ErrExpired = errors.New("expired resource authority")
	ErrMissing = errors.New("no resource authority")
	ErrLimit   = errors.New("resource limit")
	ErrClaim   = errors.New("invalid resource claim")
	ErrBusy    = errors.New("pending resource work")
	spent      = new(account)
)

func Begin(ctx context.Context, policy Policy) *Boundary {
	return &Boundary{Context: ctx, Policy: policy}
}

func (s *Boundary) Value(k any) any {
	if _, ok := k.(key); ok {
		return s
	}
	return s.Context.Value(k)
}

func Lookup(ctx context.Context) *Boundary {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(key{}).(*Boundary)
	return s
}

// Open returns the original Go context for unmanaged consumers. An acquisition
// through it will still fail. A child of an expired parent never falls back.
func Open(ctx context.Context, build bool) (context.Context, *Boundary) {
	if p := Lookup(ctx); p != nil {
		s := new(Boundary)
		s.Init(ctx, p, build)
		return s, s
	}
	return ctx, nil
}

// Init requires fresh storage, including for the embedded iterator experiment.
func (s *Boundary) Init(ctx context.Context, p *Boundary, build bool) {
	s.Context, s.up, s.build = ctx, p, build
	p.mu.Lock()
	if p.closed || p.stopped {
		s.closed = true
	} else {
		p.pending++
	}
	p.mu.Unlock()
}

func (s *Boundary) leave() {
	s.pending--
	if s.pending == 0 && s.wait != nil {
		close(s.wait)
	}
}

// All multi-boundary locks are taken from leaf to root. Only the root
// protects the shared account and every intrusive list in that account.
func (s *Boundary) lock() *Boundary {
	for {
		s.mu.Lock()
		if s.up == nil {
			return s
		}
		s = s.up
	}
}

func (s *Boundary) unlock() {
	for ; s != nil; s = s.up {
		s.mu.Unlock()
	}
}

type signal struct {
	done   <-chan struct{}
	parent context.Context
}

func signals(ctx context.Context, s *Boundary) []signal {
	var out []signal
	for ; s != nil; s = s.up {
		if ch := s.Context.Done(); ch != nil {
			out = append(out, signal{ch, s.Context})
		}
	}
	if ch := ctx.Done(); ch != nil {
		out = append(out, signal{ch, ctx})
	}
	return out
}

func (s *Boundary) check(cs []signal) error {
	for ; s != nil; s = s.up {
		if s.closed || s.stopped {
			return ErrExpired
		}
	}
	for _, c := range cs {
		select {
		case <-c.done:
			return c.parent.Err()
		default:
		}
	}
	return nil
}

func (s *Boundary) charge() (*account, error) {
	if s.Policy.book == nil {
		s.Policy.book = &account{}
	}
	b := s.Policy.book
	if b.used >= s.Policy.Limit {
		return nil, ErrLimit
	}
	b.used++
	if b.used > b.peak {
		b.peak = b.used
	}
	return b, nil
}

func Join(a, b error) error {
	if b == nil {
		return a
	}
	if a == nil {
		return b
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

func (s *Boundary) seal() bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	s.closed = true
	if s.pending == 0 {
		s.mu.Unlock()
		return true
	}
	s.wait = make(chan struct{})
	ch := s.wait
	s.mu.Unlock()
	<-ch
	return true
}

// End always seals before joining children. It consumes the guard before
// invoking cleanup, and releases its parent only after the last action.
func (s *Boundary) End() (err error) {
	if s == nil || !s.seal() {
		return nil
	}
	if s.up == nil {
		return s.take().Close()
	}
	for {
		root := s.lock()
		d := s.tail
		if d == nil {
			s.unlock()
			break
		}
		b := root.Policy.book
		fn := d.claim(b)
		b.busy++
		s.unlock()
		err = Join(err, invoke(fn))
		s.lock()
		b.used--
		b.busy--
		s.unlock()
	}
	p := s.up
	p.mu.Lock()
	p.leave()
	p.mu.Unlock()
	return err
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

func (s *Boundary) take() Policy {
	p := s.Policy
	s.Policy = Policy{}
	return p
}

func (s *Boundary) Handoff() Policy {
	if !s.seal() {
		return Policy{}
	}
	return s.take()
}

// Close operates on detached, caller-serialized result custody.
func (p Policy) Close() (err error) {
	b := p.book
	if b != nil {
		for b.tail != nil {
			fn := b.tail.claim(b)
			err = Join(err, invoke(fn))
			b.used--
		}
	}
	return err
}

func (s *Boundary) Stats() (used, peak, busy int) {
	root := s.lock()
	defer s.unlock()
	if !root.closed && root.Policy.book != nil {
		b := root.Policy.book
		return b.used, b.peak, b.busy
	}
	return
}

func (s *Boundary) Stop() { s.mu.Lock(); s.stopped = true; s.mu.Unlock() }
func (p Policy) Count() int {
	if p.book == nil {
		return 0
	}
	return p.book.used
}
