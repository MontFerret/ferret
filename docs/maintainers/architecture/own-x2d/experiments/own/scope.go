package own

import "context"

type (
	// Option configures one execution or standalone owner.
	Option func(config) config

	config struct {
		limit int
	}

	// Execution is the VM-side handle of one execution authority. It is a
	// pointer-sized value; Begin allocates only the context.
	Execution struct {
		c *authority
	}

	// Scope is the storage of one operation scope: 48 bytes that a consumer
	// either embeds in state it already allocates for the operation or
	// obtains from OpenScope. The zero Scope is inert. A Scope is opened at
	// most once and must not be copied after Open.
	//
	// The context that Open returns is exact attribution: only acquisitions
	// made through it, or through a context derived from it, belong to the
	// scope. Nothing is inferred from timing, goroutines or values.
	Scope struct {
		c authority
	}

	// Result is the owner of a successful execution's account after handoff.
	// A VM embeds it by value in its own result, so an execution that
	// acquired nothing allocates nothing here and still carries its policy.
	// Like the raw VM result it belongs to, a Result is used by one goroutine
	// at a time; the account it holds is synchronized on its own.
	Result struct {
		acct  *account
		conv  *authority
		meta  uint32 // the execution's policy, fixed at handoff
		state uint8
	}
)

const (
	resultEmpty uint8 = iota // zero value: no execution handed off
	resultOpen
	resultConverting
	resultConverted
	resultClosed
)

// DefaultLimit is the research default used when no option sets a limit. Zero
// means unlimited. The patched baseline reads it at Begin instead of adding a
// VM option. A result never reads it: it inherits the policy its execution
// began with.
var DefaultLimit int

// WithLimit sets the positive limit L of the owner's account.
func WithLimit(limit int) Option {
	return func(c config) config {
		c.limit = limit

		return c
	}
}

func newConfig(opts []Option) config {
	cfg := config{limit: DefaultLimit}

	for _, opt := range opts {
		cfg = opt(cfg)
	}

	return cfg
}

// Begin creates the execution context: one 48-byte allocation that embeds the
// caller's context. The account is created by the first acquisition. The
// authority is fresh and is never reused: after its terminal the context is an
// ordinary dead-authority Go context.
func Begin(parent context.Context, opts ...Option) (context.Context, Execution) {
	c := &authority{parent: parent, meta: newMeta(kindExecution, newConfig(opts).limit)}
	c.state.Store(stateIdle)

	return c, Execution{c: c}
}

// Active reports whether the execution still admits acquisitions.
func (e Execution) Active() bool {
	return e.c != nil && e.c.state.Load() != stateSealed
}

// seal ends the authority once and detaches its account, so a retained
// context reaches neither the ledger nor the result.
func (c *authority) seal() (*account, bool) {
	if !c.state.CompareAndSwap(stateIdle, stateSealed) {
		return nil, false
	}

	return c.acct.Swap(nil), true
}

// Abort is the terminal for a failed or abandoned execution: seal admission,
// wait for admitted work, then release private work and every publication.
func (e Execution) Abort() error {
	if e.c == nil {
		return nil
	}

	a, ok := e.c.seal()
	if !ok || a == nil {
		return nil
	}

	return a.drainAll()
}

// HandoffInto is the terminal for a successful execution. Admission is sealed
// first. Surviving publications, the limit and outstanding charges then move
// together to r, after every admitted factory, rollback and early release has
// finished, so custody never changes hands under a dependent action. Private
// work that a consumer left open ends here; its errors are returned and the
// caller decides what to do with the result.
//
// An execution that acquired nothing costs one compare-and-swap here.
func (e Execution) HandoffInto(r *Result) error {
	if e.c == nil {
		return ErrExpired
	}

	a, ok := e.c.seal()
	if !ok {
		return ErrExpired
	}

	r.acct = a
	r.conv = nil
	r.meta = e.c.meta
	r.state = resultOpen

	if a == nil {
		return nil
	}

	a.quiesce()

	return a.drainSets(nil)
}

// Handoff is HandoffInto for callers without a result of their own.
func (e Execution) Handoff() (*Result, error) {
	r := new(Result)
	err := e.HandoffInto(r)

	if r.state == resultEmpty {
		return nil, err
	}

	return r, err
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

// Open derives the scope's context from ctx. Acquisitions through the
// returned context are private until published and end with the scope. An
// unmanaged or expired context is returned unchanged and the scope stays
// inert, so consumers can bracket unconditionally while producers still fail
// explicitly. Opening allocates nothing and takes no lock.
func (s *Scope) Open(ctx context.Context) context.Context {
	up := from(ctx)
	if up == nil || up.expired() {
		return ctx
	}

	if !s.c.state.CompareAndSwap(stateInert, stateIdle) {
		panic("own: scope opened twice")
	}

	s.c.parent = ctx
	s.c.up = up
	s.c.meta = newMeta(kindScope, 0)

	return &s.c
}

// OpenScope is Open on a freshly allocated Scope, for consumers that have no
// state of their own to embed it in. It returns a nil Scope, whose methods are
// inert, when ctx is unmanaged or expired.
func OpenScope(ctx context.Context) (context.Context, *Scope) {
	up := from(ctx)
	if up == nil || up.expired() {
		return ctx, nil
	}

	s := new(Scope)
	s.c.parent = ctx
	s.c.up = up
	s.c.meta = newMeta(kindScope, 0)
	s.c.state.Store(stateIdle)

	return &s.c, s
}

// Opened reports whether the scope carries authority, ended or not.
func (s *Scope) Opened() bool {
	return s != nil && s.c.state.Load() != stateInert
}

// Used reports whether the scope is open and something was reserved through
// it, or through a scope nested in it, so far.
func (s *Scope) Used() bool {
	if s == nil {
		return false
	}

	return s.c.state.Load() == stateUsed
}

// End seals the scope and releases its remaining private duties in reverse
// acceptance order. It first waits for every factory, rollback and early
// release admitted through the scope or a scope nested in it, and ends private
// work that nested scopes left open, newest first.
//
// When nothing was ever reserved through the scope, End is a single
// compare-and-swap: the same word that a reservation must flip first, so no
// reservation can slip past an End that reported the scope empty. Repeated End
// is inert. When another End of the same scope or a terminal of an enclosing
// authority already owns the settlement, End returns nil without waiting for
// it, and release errors are reported to that caller only.
//
// End must not be called from a factory or a release action admitted through
// the scope itself: it would wait for its own caller.
func (s *Scope) End() error {
	if s == nil {
		return nil
	}

	return s.c.finish(false)
}

// Commit ends the scope by promoting its remaining private duties to the
// enclosing authority instead of releasing them: a destination that was built
// privately becomes the enclosing operation's, or the execution's, on success.
// Duties are promoted in acceptance order and keep their charges. If the
// enclosing authority has ended the duties are released and ErrExpired is
// returned. Commit on an ended scope is inert.
func (s *Scope) Commit() error {
	if s == nil {
		return nil
	}

	return s.c.finish(true)
}

// ledger finds the account of a used scope: through its own set, or through
// the root when only nested scopes reserved. It is nil once a terminal has
// detached the account, which has then drained every private set itself.
func (c *authority) ledger() *account {
	if s := c.set.Load(); s != nil {
		if a := s.acct.Load(); a != nil {
			return a
		}
	}

	return c.root().acct.Load()
}

func (c *authority) finish(promote bool) error {
	if c.state.CompareAndSwap(stateIdle, stateSealed) {
		return nil
	}

	if c.state.Load() != stateUsed {
		return nil
	}

	a := c.ledger()
	if a == nil {
		c.state.CompareAndSwap(stateUsed, stateSealed)

		return nil
	}

	a.lock()

	if !c.state.CompareAndSwap(stateUsed, stateSealed) {
		// Another End, or a terminal drain, owns the settlement.
		a.mu.Unlock()

		return nil
	}

	// Sealed first; admitted work below this scope then finishes or rolls
	// back before anything it could depend on is released.
	for a.busy(c) && !bypassBarrier {
		a.wait()
	}

	a.mu.Unlock()

	err := a.drainSets(c)
	own := c.set.Load()

	if own == nil {
		return err
	}

	if promote {
		err = join(err, a.promote(c, own))
	}

	err = join(err, a.drain(own, func() bool { return !a.busy(c) }))
	a.retire(own)

	return err
}

// promote moves a sealed scope's duties to its enclosing authority. Whatever
// cannot be promoted stays in the set for the drain that follows.
func (a *account) promote(c *authority, own *privateSet) error {
	a.lock()
	defer a.mu.Unlock()

	parent := c.up

	if parent.expired() {
		if own.head == nil {
			return nil
		}

		return ErrExpired
	}

	dst := parent.custodian(a)

	for g := own.head; g != nil; g = own.head {
		own.unlink(g)

		if dst != nil {
			g.set = dst
			dst.push(g)
		} else {
			g.set = nil
			a.push(g)
		}
	}

	return nil
}

// RunScope runs fn inside an operation scope and ends it on every exit,
// including panic. A cleanup failure is joined to fn's error; during a panic
// the panic continues and the cleanup failure is dropped.
func RunScope(ctx context.Context, fn func(context.Context) error) (err error) {
	sctx, s := OpenScope(ctx)

	defer func() {
		err = join(err, s.End())
	}()

	return fn(sctx)
}

// Standalone creates an explicit caller-owned authority for direct Go use and
// tests. The returned function is its disposal boundary. Nothing falls back to
// a standalone owner implicitly.
func Standalone(parent context.Context, opts ...Option) (context.Context, func() error) {
	c := &authority{parent: parent, meta: newMeta(kindStandalone, newConfig(opts).limit)}
	c.state.Store(stateIdle)

	return c, Execution{c: c}.Abort
}

// Conversion returns the one conversion authority of the result. It admits
// against the inherited account and the inherited limit, even when it creates
// the first record of an execution that acquired nothing. The returned
// function ends the conversion: it seals the authority, waits for admitted
// work and ends private work; accepted publications stay until Close.
func (r *Result) Conversion(parent context.Context) (context.Context, func() error, error) {
	if r.state != resultOpen {
		if r.state == resultEmpty || r.state == resultClosed {
			return nil, nil, ErrExpired
		}

		return nil, nil, ErrBusy
	}

	r.state = resultConverting

	c := &authority{parent: parent, meta: r.meta&^metaKindMask | kindConversion}
	c.state.Store(stateIdle)

	if r.acct != nil {
		c.acct.Store(r.acct)
	}

	r.conv = c

	return c, r.endConversion, nil
}

func (r *Result) endConversion() error {
	if r.state != resultConverting {
		return nil
	}

	a, _ := r.conv.seal()
	r.conv = nil
	r.state = resultConverted

	if a == nil {
		return nil
	}

	r.acct = a
	a.quiesce()

	return a.drainSets(nil)
}

// Busy reports whether a conversion is open. Close is rejected until it ends.
func (r *Result) Busy() bool {
	return r.state == resultConverting
}

// Close drains the result's remaining duties once. It is rejected during a
// conversion and can be repeated once the conversion has ended. Later closes
// return nil.
func (r *Result) Close() error {
	if r.state == resultConverting {
		return ErrBusy
	}

	a := r.acct
	r.acct = nil

	if r.state != resultEmpty {
		r.state = resultClosed
	}

	if a == nil {
		return nil
	}

	return a.drainAll()
}

// Limit reports the admission limit the result inherited from its execution.
func (r *Result) Limit() int {
	return int(r.meta >> metaLimitBits)
}

// Owns reports whether the result holds an account, that is, whether its
// execution or its conversion acquired anything.
func (r *Result) Owns() bool {
	return r.acct != nil || (r.conv != nil && r.conv.acct.Load() != nil)
}

// Stats returns the account counters.
func (r *Result) Stats() Stats {
	a := r.acct

	if r.conv != nil {
		a = r.conv.acct.Load()
	}

	if a == nil {
		return Stats{}
	}

	return a.snapshot()
}
