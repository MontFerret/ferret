package own

import (
	"context"
	"sync"
)

type (
	// Option configures one execution or standalone owner.
	Option func(config) config

	config struct {
		limit int
		join  bool
	}

	// Execution is the VM-side handle of one execution authority. It is a
	// pointer-sized value; Begin allocates only the context.
	Execution struct {
		c *authority
	}

	// ScopeHandle ends one operation scope or captured region. The zero value
	// is inert.
	ScopeHandle struct {
		set *privateSet
	}

	scopeAuthority struct {
		authority
		set privateSet
	}

	// Bracket marks the acceptance sequence around one call (candidate B2).
	Bracket struct {
		c    *authority
		mark uint64
	}

	// Result owns the account of a successful execution after handoff.
	Result struct {
		acct  *account
		conv  *authority
		mu    sync.Mutex
		limit int
		state uint8
		join  bool
	}
)

const (
	resultOpen uint8 = iota
	resultConverting
	resultConverted
	resultClosed
)

// DefaultLimit is the research default used when no option sets a limit. Zero
// means unlimited. The patched baseline reads it instead of adding a VM option.
var DefaultLimit int

// WithLimit sets the positive limit L of the execution's account.
func WithLimit(limit int) Option {
	return func(c config) config {
		c.limit = limit

		return c
	}
}

// WithJoin selects whether terminal drains and scope exits wait for factories
// still in flight. The default is to wait.
func WithJoin(join bool) Option {
	return func(c config) config {
		c.join = join

		return c
	}
}

func newConfig(opts []Option) config {
	cfg := config{limit: DefaultLimit, join: true}

	for _, opt := range opts {
		cfg = opt(cfg)
	}

	return cfg
}

// Begin creates the execution context: one 48-byte allocation that embeds the
// caller's context. The account is created by the first acquisition.
func Begin(parent context.Context, opts ...Option) (context.Context, Execution) {
	cfg := newConfig(opts)
	c := &authority{Context: parent, meta: newMeta(kindExecution, cfg.limit, cfg.join)}

	return c, Execution{c: c}
}

// Active reports whether the execution still admits acquisitions.
func (e Execution) Active() bool {
	return e.c != nil && e.c.state.Load() == stateActive
}

// seal ends the authority once and detaches its account, so a retained
// context reaches neither the ledger nor the result.
func (e Execution) seal() (*account, bool) {
	if e.c == nil || !e.c.state.CompareAndSwap(stateActive, stateSealed) {
		return nil, false
	}

	return e.c.acct.Swap(nil), true
}

// Abort is the terminal for a failed or abandoned execution: seal, then drain
// private work and every publication.
func (e Execution) Abort() error {
	a, ok := e.seal()
	if !ok || a == nil {
		return nil
	}

	return a.drainAll()
}

// Handoff is the terminal for a successful execution. Surviving publications,
// the limit and outstanding charges move together to the result. Private work
// that a non-compliant operation left open ends here; its errors are returned.
func (e Execution) Handoff() (*Result, error) {
	a, ok := e.seal()
	if !ok {
		return nil, ErrExpired
	}

	r := &Result{acct: a, limit: e.c.limit(), join: e.c.join()}

	if a == nil {
		return r, nil
	}

	return r, a.drainSets()
}

// HandoffIfUsed is Handoff for a VM that already allocates its own result: an
// execution that acquired nothing yields no owner and allocates nothing.
func (e Execution) HandoffIfUsed() (*Result, error) {
	a, ok := e.seal()
	if !ok {
		return nil, ErrExpired
	}

	if a == nil {
		return nil, nil
	}

	return &Result{acct: a, limit: e.c.limit(), join: e.c.join()}, a.drainSets()
}

// NewResult returns an empty owner for a result whose execution acquired
// nothing, so that its conversion can still admit a first record.
func NewResult(opts ...Option) *Result {
	cfg := newConfig(opts)

	return &Result{limit: cfg.limit, join: cfg.join}
}

// Stats returns the account counters, or zero before the first acquisition.
func (e Execution) Stats() Stats {
	if e.c == nil {
		return Stats{}
	}

	if a := e.c.acct.Load(); a != nil {
		return a.snapshot()
	}

	return Stats{}
}

// Enter marks the acceptance sequence without a context lookup.
func (e Execution) Enter() Bracket {
	return enter(e.c)
}

// Enter marks the acceptance sequence of the authority carried by ctx. An
// unmanaged context yields an inert bracket.
func Enter(ctx context.Context) Bracket {
	return enter(from(ctx))
}

func enter(c *authority) Bracket {
	if c == nil {
		return Bracket{}
	}

	if a := c.root().acct.Load(); a != nil {
		return Bracket{c: c, mark: a.seq.Load()}
	}

	return Bracket{c: c}
}

// Capture moves the unpinned publications accepted since Enter into a private
// set owned by the caller. It returns the inert handle, without allocating,
// when nothing was accepted. It is exact only when no other goroutine acquires
// through the same execution during the bracket.
func (b Bracket) Capture() ScopeHandle {
	if b.c == nil {
		return ScopeHandle{}
	}

	a := b.c.root().acct.Load()
	if a == nil || a.seq.Load() == b.mark {
		return ScopeHandle{}
	}

	var set *privateSet

	a.mu.Lock()

	for g := a.tail; g != nil && g.seq > b.mark; {
		prev := g.prev

		if !g.pinned && g.state == grantLive {
			if set == nil {
				set = &privateSet{}
				set.acct.Store(a)
			}

			a.unlink(g)
			g.set = set

			// Walking newest to oldest, so prepend to keep acceptance order.
			g.next = set.head
			g.prev = nil

			if set.head != nil {
				set.head.prev = g
			} else {
				set.tail = g
			}

			set.head = g
		}

		g = prev
	}

	if set != nil {
		a.link(set)
	}

	a.mu.Unlock()

	return ScopeHandle{set: set}
}

// OpenScope derives an operation scope (candidate B1). Acquisitions through
// the returned context are private until published and end with the scope. An
// unmanaged or expired context is returned unchanged with an inert handle, so
// consumers can bracket unconditionally and producers still fail explicitly.
func OpenScope(ctx context.Context) (context.Context, ScopeHandle) {
	up := from(ctx)
	if up == nil || up.expired() {
		return ctx, ScopeHandle{}
	}

	s := &scopeAuthority{}
	s.Context = ctx
	s.up = up
	s.meta = newMeta(kindScope, 0, false)
	s.priv = &s.set
	s.set.owner = &s.authority

	return &s.authority, ScopeHandle{set: &s.set}
}

// Open reports whether the handle owns a private set. An inert handle, from an
// unmanaged context or an empty bracket, reports false.
func (h ScopeHandle) Open() bool {
	return h.set != nil
}

// Used reports whether anything was reserved through the scope so far. A
// consumer may end an unused scope at once instead of carrying it.
func (h ScopeHandle) Used() bool {
	return h.set != nil && h.set.acct.Load() != nil
}

// End seals the scope and releases its remaining private duties in reverse
// acceptance order. Repeated End is inert.
func (h ScopeHandle) End() error {
	s := h.set
	if s == nil || !s.ended.CompareAndSwap(false, true) {
		return nil
	}

	if s.owner != nil {
		s.owner.state.Store(stateSealed)
	}

	// Load after sealing: a reservation that passed its locked recheck stored
	// the account before this point.
	a := s.acct.Load()
	if a == nil {
		return nil
	}

	a.mu.Lock()
	a.waitIdle(&s.inflight)
	a.mu.Unlock()

	err := a.drain(func() *grant { return s.tail })

	a.mu.Lock()
	a.unlinkSet(s)
	a.mu.Unlock()

	// An ended scope's context may be retained; it must not keep the ledger.
	s.acct.Store(nil)

	return err
}

// Scope runs fn inside an operation scope and ends it on every exit,
// including panic.
func Scope(ctx context.Context, fn func(context.Context) error) (err error) {
	sctx, h := OpenScope(ctx)

	defer func() {
		err = join(err, h.End())
	}()

	return fn(sctx)
}

// Standalone creates an explicit caller-owned authority for direct Go use and
// tests. The returned function is its disposal boundary.
func Standalone(parent context.Context, opts ...Option) (context.Context, func() error) {
	ctx, e := Begin(parent, opts...)

	return ctx, e.Abort
}

// Conversion returns the one conversion authority of the result. It admits
// against the inherited account, even when it creates the first record. The
// returned function ends the conversion; accepted duties stay until Close.
func (r *Result) Conversion(parent context.Context) (context.Context, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state != resultOpen {
		return nil, nil, ErrBusy
	}

	r.state = resultConverting
	c := &authority{Context: parent, meta: newMeta(kindConversion, r.limit, r.join)}

	if r.acct != nil {
		c.acct.Store(r.acct)
	}

	r.conv = c

	return c, r.endConversion, nil
}

func (r *Result) endConversion() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.state != resultConverting {
		return
	}

	r.conv.state.Store(stateSealed)

	if a := r.conv.acct.Swap(nil); a != nil {
		r.acct = a
	}

	r.conv = nil
	r.state = resultConverted
}

// Close drains the result's remaining duties once. It is rejected during a
// conversion. Later closes return nil.
func (r *Result) Close() error {
	r.mu.Lock()

	if r.state == resultConverting {
		r.mu.Unlock()

		return ErrBusy
	}

	if r.state == resultClosed {
		r.mu.Unlock()

		return nil
	}

	r.state = resultClosed
	a := r.acct
	r.mu.Unlock()

	if a == nil {
		return nil
	}

	return a.drainAll()
}

// Stats returns the account counters.
func (r *Result) Stats() Stats {
	r.mu.Lock()
	a := r.acct

	if a == nil && r.conv != nil {
		a = r.conv.acct.Load()
	}

	r.mu.Unlock()

	if a == nil {
		return Stats{}
	}

	return a.snapshot()
}
