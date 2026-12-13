// Package own is the OWN.X2d research prototype of context-carried resource
// management. It depends on the standard library only, so the same sources
// serve the experiment module and the disposable baseline exports, where the
// driver copies them to pkg/own.
//
// One authority type travels in a standard context.Context. A root authority
// (execution, conversion or standalone) owns one lazily created account. A
// scope authority is a derived context whose acquisitions are private to one
// operation. There is one ledger per account and no other bookkeeping.
//
// Nothing here is production code.
package own

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

var (
	// ErrUnmanaged reports that the context carries no resource authority. A
	// managed producer fails with it instead of opening on its own.
	ErrUnmanaged = errors.New("own: context carries no resource authority")

	// ErrExpired reports that the authority found in the context, or one that
	// encloses it, has ended.
	ErrExpired = errors.New("own: resource authority has expired")

	// ErrLimit reports that the account is at capacity. The factory never ran.
	ErrLimit = errors.New("own: resource limit reached")

	// ErrSettled reports an operation on a duty that was already released.
	ErrSettled = errors.New("own: grant already settled")

	// ErrInvalid reports a factory that returned no release action, or a nil
	// release action offered for transfer.
	ErrInvalid = errors.New("own: missing release action")

	// ErrBusy reports a result close or second conversion during a conversion.
	ErrBusy = errors.New("own: result conversion in progress or already done")
)

// Authority states. A scope moves idle → used on the first reservation made
// through it or through a scope nested in it, and to sealed at its end. A root
// moves idle → sealed at its terminal.
const (
	stateInert uint32 = iota // zero Scope: never opened
	stateIdle
	stateUsed
	stateSealed
)

const (
	kindExecution uint32 = iota
	kindScope
	kindConversion
	kindStandalone
)

const (
	grantLive uint8 = iota
	grantSettling
	grantSettled
)

const (
	metaKindMask  uint32 = 3
	metaLimitBits        = 2
	metaLimitMax         = 1<<30 - 1
)

type (
	// Stats is research instrumentation for one account.
	Stats struct {
		Accepted  int // duties committed
		Released  int // release attempts completed
		Refused   int // reservations refused at capacity
		Rollbacks int // fresh resources rolled back after a lost commit
		Charged   int // reserved + private + published + settling
		Peak      int // maximum charged
		Live      int // duties linked in any custodian list
		Private   int // private sets currently linked
	}

	// CleanupPanic carries a panic raised by a release action.
	CleanupPanic struct {
		Value any
		Stack []byte
	}

	// Grant is the handle of one accepted release duty. The zero Grant is
	// inert. Copies share state. A settled grant retains nothing.
	Grant struct {
		g *grant
	}

	// releaseFunc lets an explicit release action share the record's one
	// interface word pair with a closer. Boxing a func allocates nothing.
	releaseFunc func() error

	account struct {
		cond    *sync.Cond // created by the first waiter
		head    *grant     // published duties, oldest first
		tail    *grant
		sets    *privateSet // private sets holding charges, newest first
		stats   Stats
		limit   int
		pending int // admitted actions not yet complete, any custodian
		mu      sync.Mutex
		used    bool // a slot was reserved at least once
	}

	// privateSet is the custodian of one scope's unpublished duties. It is
	// created by the scope's first reservation.
	privateSet struct {
		acct    atomic.Pointer[account]
		owner   *authority
		head    *grant
		tail    *grant
		prev    *privateSet
		next    *privateSet
		pending int // admitted actions of this set not yet complete
		linked  bool
	}

	grant struct {
		acct    atomic.Pointer[account]
		set     *privateSet // nil once published; guarded by account.mu
		prev    *grant
		next    *grant
		release io.Closer
		state   uint8 // guarded by account.mu
	}

	// authority is the only context type the prototype adds: 48 bytes for an
	// execution, a scope, a conversion or a standalone owner.
	authority struct {
		parent context.Context            // the Go parent
		up     *authority                 // enclosing authority; nil for a root
		acct   atomic.Pointer[account]    // roots only; lazy
		set    atomic.Pointer[privateSet] // scopes only; lazy
		state  atomic.Uint32
		meta   uint32 // kind and limit
	}

	authorityKey struct{}
)

func (f releaseFunc) Close() error { return f() }

func (p *CleanupPanic) Error() string {
	return fmt.Sprintf("own: release panicked: %v", p.Value)
}

func (p *CleanupPanic) Unwrap() error {
	err, _ := p.Value.(error)

	return err
}

// Value answers the authority key in one comparison and forwards everything
// else, so values, deadlines, cancellation, causes and AfterFunc behave as
// they do on the parent.
func (c *authority) Value(key any) any {
	if _, ok := key.(authorityKey); ok {
		return c
	}

	return c.parent.Value(key)
}

// Deadline, Done and Err forward to the parent. They are written out instead
// of being promoted from an embedded context.Context: on the measured
// toolchain a promoted interface method costs about 10 ns a call against 2 ns
// for these, and natives call Err on every operation they bound.
func (c *authority) Deadline() (time.Time, bool) { return c.parent.Deadline() }

func (c *authority) Done() <-chan struct{} { return c.parent.Done() }

func (c *authority) Err() error { return c.parent.Err() }

// from finds the innermost authority carried by ctx. A context that is itself
// an authority, which is what the VM hands to natives and capability methods,
// is recognized without a Value walk.
func from(ctx context.Context) *authority {
	if c, ok := ctx.(*authority); ok {
		countLookup(false)

		return c
	}

	if ctx == nil {
		return nil
	}

	countLookup(true)

	c, _ := ctx.Value(authorityKey{}).(*authority)

	return c
}

func newMeta(kind uint32, limit int) uint32 {
	if limit < 0 {
		limit = 0
	}

	if limit > metaLimitMax {
		limit = metaLimitMax
	}

	return uint32(limit)<<metaLimitBits | kind
}

func (c *authority) kind() uint32 { return c.meta & metaKindMask }
func (c *authority) limit() int   { return int(c.meta >> metaLimitBits) }

func (c *authority) root() *authority {
	for c.up != nil {
		c = c.up
	}

	return c
}

// account returns the root's lazily created account.
func (c *authority) account() *account {
	root := c.root()

	if a := root.acct.Load(); a != nil {
		return a
	}

	a := &account{limit: root.limit()}

	if root.acct.CompareAndSwap(nil, a) {
		return a
	}

	return root.acct.Load()
}

// expired reports whether this authority or any enclosing one has ended.
func (c *authority) expired() bool {
	for ; c != nil; c = c.up {
		if c.state.Load() == stateSealed {
			return true
		}
	}

	return false
}

// admit is the lock-free admission check. Every enclosing authority must be
// unsealed, and the Go context that each of them embeds must be live: a
// derivation such as WithoutCancel, applied anywhere below a managed boundary,
// cannot hide that boundary's cancellation. The caller's own context may only
// restrict further.
func (c *authority) admit(ctx context.Context) error {
	if c.expired() {
		return ErrExpired
	}

	for a := c; a != nil; a = a.up {
		if err := a.parent.Err(); err != nil {
			return cancellation(a.parent, err)
		}
	}

	if ctx != context.Context(c) {
		if err := ctx.Err(); err != nil {
			return cancellation(ctx, err)
		}
	}

	return nil
}

func cancellation(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil && cause != err {
		return errors.Join(err, cause)
	}

	return err
}

func join(err, extra error) error {
	if extra == nil {
		return err
	}

	if err == nil {
		return extra
	}

	return errors.Join(err, extra)
}

// enter is the locked half of admission. It marks every scope on the chain as
// used, which is what makes a scope's lock-free end exact: End on an idle
// scope and this transition compete for the same word, so exactly one wins.
// The caller holds the account lock.
func (c *authority) enter() bool {
	for s := c; s != nil; s = s.up {
		if s.up == nil {
			return s.state.Load() != stateSealed
		}

		switch s.state.Load() {
		case stateUsed:
		case stateIdle:
			if !s.state.CompareAndSwap(stateIdle, stateUsed) && s.state.Load() != stateUsed {
				return false
			}
		default:
			return false
		}
	}

	return false
}

// custodian returns the private set of a scope, creating and linking it on the
// first reservation. The caller holds the account lock.
func (c *authority) custodian(a *account) *privateSet {
	if c.up == nil {
		return nil
	}

	s := c.set.Load()
	if s == nil {
		s = &privateSet{owner: c}
		s.acct.Store(a)
		c.set.Store(s)
		a.link(s)
	}

	return s
}

// reserve charges one slot before the factory runs and records one pending
// action against the account and the custodian.
func (c *authority) reserve(ctx context.Context) (*account, error) {
	if err := c.admit(ctx); err != nil {
		return nil, err
	}

	a := c.account()
	if a == nil {
		return nil, ErrExpired
	}

	a.lock()

	if !c.enter() {
		if root := c.root(); !a.used && root.state.Load() == stateSealed {
			// Drop an account that was created on an already sealed root. The
			// decision is taken under the account lock: a sealed root can
			// never be entered again, so an account that is unused here stays
			// unused. A used account is never dropped: between the seal and
			// the detachment it still has to reach the result or the drain.
			root.acct.CompareAndSwap(a, nil)
		}

		a.mu.Unlock()

		return nil, ErrExpired
	}

	if a.limit > 0 && a.stats.Charged >= a.limit {
		a.stats.Refused++
		a.mu.Unlock()

		return nil, ErrLimit
	}

	a.used = true
	a.stats.Charged++

	if a.stats.Charged > a.stats.Peak {
		a.stats.Peak = a.stats.Charged
	}

	a.begin(c.custodian(a))
	a.mu.Unlock()

	return a, nil
}

// cancelReservation returns an unused slot.
func (c *authority) cancelReservation(a *account) {
	a.lock()
	a.stats.Charged--
	a.end(c.set.Load())
	a.mu.Unlock()
}

// commit accepts a fresh resource's release duty. When the authority lost the
// race with a seal or with cancellation the caller rolls the resource back;
// the slot stays charged and pending until that rollback returns.
func (c *authority) commit(ctx context.Context, a *account, release io.Closer) (*grant, error) {
	admitErr := c.admit(ctx)

	a.lock()

	if admitErr == nil && c.expired() {
		admitErr = ErrExpired
	}

	if admitErr != nil {
		a.mu.Unlock()

		return nil, admitErr
	}

	g := &grant{release: release}
	g.acct.Store(a)

	s := c.set.Load()

	if c.up != nil {
		g.set = s
		s.push(g)
	} else {
		a.push(g)
	}

	a.stats.Accepted++
	a.stats.Live++
	a.end(s)
	a.mu.Unlock()

	return g, nil
}

// rollback runs the release action of a resource whose commit lost, then
// returns its slot.
func (c *authority) rollback(a *account, release io.Closer) error {
	// Deferred, so that the pending count returns even when the release
	// action leaves through runtime.Goexit.
	defer func() {
		a.lock()
		a.stats.Rollbacks++
		a.stats.Charged--
		a.end(c.set.Load())
		a.mu.Unlock()
	}()

	return attempt(release)
}

func (a *account) lock() {
	countLock()
	a.mu.Lock()
}

// begin and end bracket one admitted action. The caller holds a.mu.
func (a *account) begin(s *privateSet) {
	a.pending++

	if s != nil {
		s.pending++
	}
}

func (a *account) end(s *privateSet) {
	a.pending--

	if s != nil {
		s.pending--
	}

	if a.cond != nil {
		a.cond.Broadcast()
	}
}

// wait releases a.mu until another action completes. The caller holds a.mu.
func (a *account) wait() {
	if a.cond == nil {
		a.cond = sync.NewCond(&a.mu)
	}

	a.cond.Wait()
}

func (a *account) push(g *grant) {
	g.prev = a.tail
	g.next = nil

	if a.tail != nil {
		a.tail.next = g
	} else {
		a.head = g
	}

	a.tail = g
}

func (a *account) unlink(g *grant) {
	if g.prev != nil {
		g.prev.next = g.next
	} else {
		a.head = g.next
	}

	if g.next != nil {
		g.next.prev = g.prev
	} else {
		a.tail = g.prev
	}

	g.prev, g.next = nil, nil
}

func (a *account) link(s *privateSet) {
	if s.linked {
		return
	}

	s.linked = true
	s.prev = nil
	s.next = a.sets

	if a.sets != nil {
		a.sets.prev = s
	}

	a.sets = s
	a.stats.Private++
}

func (a *account) unlinkSet(s *privateSet) {
	if !s.linked {
		return
	}

	s.linked = false

	if s.prev != nil {
		s.prev.next = s.next
	} else {
		a.sets = s.next
	}

	if s.next != nil {
		s.next.prev = s.prev
	}

	s.prev, s.next = nil, nil
	a.stats.Private--
}

func (s *privateSet) push(g *grant) {
	g.prev = s.tail
	g.next = nil

	if s.tail != nil {
		s.tail.next = g
	} else {
		s.head = g
	}

	s.tail = g
}

func (s *privateSet) unlink(g *grant) {
	if g.prev != nil {
		g.prev.next = g.next
	} else {
		s.head = g.next
	}

	if g.next != nil {
		g.next.prev = g.prev
	} else {
		s.tail = g.prev
	}

	g.prev, g.next = nil, nil
}

// claim unlinks a live duty and marks it settling. The caller holds a.mu.
func (a *account) claim(g *grant) io.Closer {
	if g.state != grantLive {
		return nil
	}

	if g.set != nil {
		g.set.unlink(g)
	} else {
		a.unlink(g)
	}

	g.state = grantSettling
	release := g.release
	g.release = nil
	a.stats.Live--

	return release
}

// settle completes one release attempt. The caller holds a.mu.
func (a *account) settle(g *grant, s *privateSet) {
	g.state = grantSettled
	g.set = nil
	g.acct.Store(nil)
	a.stats.Charged--
	a.stats.Released++
	a.end(s)
}

// attempt runs one release action outside every lock and isolates its panic.
func attempt(release io.Closer) (err error) {
	if release == nil {
		return nil
	}

	defer func() {
		if r := recover(); r != nil {
			err = &CleanupPanic{Value: r, Stack: debug.Stack()}
		}
	}()

	return release.Close()
}

// drain releases every duty of one custodian list in reverse acceptance
// order. Before each claim it waits until idle reports that no other admitted
// action that could depend on the remaining duties is in flight, so a blocked
// factory, rollback or early release always finishes before its parent is
// disposed. Each release is claimed under the lock, runs outside it and is
// attempted exactly once. s is nil for the published list.
func (a *account) drain(s *privateSet, idle func() bool) error {
	var (
		errs     []error
		inflight *grant
	)

	// A release action that leaves through runtime.Goexit abandons the rest
	// of the drain. Its own settlement still happens, so the pending count
	// returns and no other terminal waits for it forever.
	defer func() {
		if inflight != nil {
			a.lock()
			a.settle(inflight, s)
			a.mu.Unlock()
		}
	}()

	a.lock()

	for {
		for !idle() && !bypassBarrier {
			a.wait()
		}

		g := a.tail
		if s != nil {
			g = s.tail
		}

		if g == nil {
			break
		}

		release := a.claim(g)
		a.begin(s)
		inflight = g
		a.mu.Unlock()

		err := attempt(release)

		a.lock()
		a.settle(g, s)
		inflight = nil

		if err != nil {
			errs = append(errs, err)
		}
	}

	a.mu.Unlock()

	return errors.Join(errs...)
}

func (a *account) quiet() bool { return a.pending == 0 }

// quiesce blocks until no admitted action is in flight. Callers seal first.
func (a *account) quiesce() {
	a.lock()

	for a.pending > 0 && !bypassBarrier {
		a.wait()
	}

	a.mu.Unlock()
}

// bypassBarrier disables every settlement wait. It exists only so that the
// tests can prove their witnesses detect a missing barrier (negative
// controls). Nothing sets it outside tests.
var bypassBarrier bool

// drainSets ends private work still charged to the account, newest first.
// below restricts it to sets owned by scopes strictly inside one scope; nil
// selects every set. A set stays linked while it drains, so that waiters can
// see its pending actions.
func (a *account) drainSets(below *authority) error {
	var errs []error

	for {
		a.lock()

		s := a.sets
		for s != nil && below != nil && !s.owner.inside(below) {
			s = s.next
		}

		if s == nil {
			a.mu.Unlock()

			break
		}

		owner := s.owner
		owner.state.Store(stateSealed)
		a.mu.Unlock()

		idle := a.quiet
		if below != nil {
			idle = func() bool { return !a.busy(owner) }
		}

		if err := a.drain(s, idle); err != nil {
			errs = append(errs, err)
		}

		a.retire(s)
	}

	return errors.Join(errs...)
}

// retire unlinks a drained set and erases the links that a retained scope
// context would otherwise keep to the ledger.
func (a *account) retire(s *privateSet) {
	a.lock()
	a.unlinkSet(s)
	a.mu.Unlock()

	s.acct.Store(nil)
	s.owner.set.CompareAndSwap(s, nil)
}

// inside reports whether c is strictly nested in outer.
func (c *authority) inside(outer *authority) bool {
	for p := c.up; p != nil; p = p.up {
		if p == outer {
			return true
		}
	}

	return false
}

// busy reports whether an admitted action is in flight in the scope's own set
// or in the set of any scope nested in it. The caller holds a.mu.
func (a *account) busy(scope *authority) bool {
	for s := a.sets; s != nil; s = s.next {
		if s.pending > 0 && (s.owner == scope || s.owner.inside(scope)) {
			return true
		}
	}

	return false
}

// drainAll is the terminal drain: private work first, then publications.
func (a *account) drainAll() error {
	return join(a.drainSets(nil), a.drain(nil, a.quiet))
}

func (a *account) snapshot() Stats {
	a.lock()
	defer a.mu.Unlock()

	return a.stats
}

// Release settles the duty early. The release action runs at most once across
// every copy of the grant and every drain. Repeated release is inert.
func (g Grant) Release() error {
	if g.g == nil {
		return nil
	}

	a := g.g.acct.Load()
	if a == nil {
		return nil
	}

	a.lock()

	if g.g.state != grantLive {
		a.mu.Unlock()

		return nil
	}

	s := g.g.set
	release := a.claim(g.g)
	a.begin(s)
	a.mu.Unlock()

	// Deferred for the same reason as in rollback.
	defer func() {
		a.lock()
		a.settle(g.g, s)
		a.mu.Unlock()
	}()

	return attempt(release)
}

// Publish moves a private duty and its charge to the enclosing execution or
// converting result. It must be called before any alias of the resource
// escapes the private lifetime. A published duty survives later errors and
// panics of the operation that acquired it. Publishing a published duty is
// inert.
func (g Grant) Publish() error {
	if g.g == nil {
		return ErrSettled
	}

	a := g.g.acct.Load()
	if a == nil {
		return ErrSettled
	}

	a.lock()
	defer a.mu.Unlock()

	if g.g.state != grantLive {
		return ErrSettled
	}

	set := g.g.set
	if set == nil {
		return nil
	}

	if set.owner.expired() {
		return ErrExpired
	}

	set.unlink(g.g)
	g.g.set = nil
	a.push(g.g)

	return nil
}

// Live reports whether the duty is still outstanding.
func (g Grant) Live() bool {
	if g.g == nil {
		return false
	}

	a := g.g.acct.Load()
	if a == nil {
		return false
	}

	a.lock()
	defer a.mu.Unlock()

	return g.g.state == grantLive
}

// AcquireGrant admits, opens and commits one fresh resource. A slot is
// reserved before open runs, so a full, expired, canceled or missing authority
// never starts the factory. open returns the view and the explicit action that
// releases it; the view's type is irrelevant. The duty lands in the innermost
// authority carried by ctx: a scope keeps it private, an execution or a
// conversion publishes it.
//
// A release action returned together with an error is run as the rollback. A
// panicking factory owns its partial construction.
func AcquireGrant[T any](ctx context.Context, open func(context.Context) (T, func() error, error)) (T, Grant, error) {
	var zero T

	c := from(ctx)
	if c == nil {
		return zero, Grant{}, ErrUnmanaged
	}

	a, err := c.reserve(ctx)
	if err != nil {
		return zero, Grant{}, err
	}

	returned := false

	defer func() {
		if !returned {
			c.cancelReservation(a)
		}
	}()

	value, release, err := open(ctx)
	returned = true

	var action io.Closer
	if release != nil {
		action = releaseFunc(release)
	}

	g, err := c.conclude(ctx, a, action, err)
	if err != nil {
		return zero, Grant{}, err
	}

	return value, Grant{g: g}, nil
}

// conclude settles one reservation after its factory returned.
func (c *authority) conclude(ctx context.Context, a *account, release io.Closer, err error) (*grant, error) {
	if err != nil {
		if release != nil {
			return nil, join(err, c.rollback(a, release))
		}

		c.cancelReservation(a)

		return nil, err
	}

	if release == nil {
		c.cancelReservation(a)

		return nil, ErrInvalid
	}

	g, err := c.commit(ctx, a, release)
	if err != nil {
		return nil, join(err, c.rollback(a, release))
	}

	return g, nil
}

// Acquire is AcquireGrant for producers that need no handle.
func Acquire[T any](ctx context.Context, open func(context.Context) (T, func() error, error)) (T, error) {
	value, _, err := AcquireGrant(ctx, open)

	return value, err
}

// AcquireCloser is Acquire for a factory whose product is known to be a fresh
// closer. Using it is the producer's declaration of freshness; nothing is
// inferred from the type. The closer is stored as the release action without
// an extra allocation. On a factory error nothing is closed.
func AcquireCloser[T io.Closer](ctx context.Context, open func(context.Context) (T, error)) (T, error) {
	var zero T

	c := from(ctx)
	if c == nil {
		return zero, ErrUnmanaged
	}

	a, err := c.reserve(ctx)
	if err != nil {
		return zero, err
	}

	returned := false

	defer func() {
		if !returned {
			c.cancelReservation(a)
		}
	}()

	value, err := open(ctx)
	returned = true

	var action io.Closer
	if err == nil && any(value) != nil {
		action = value
	}

	if _, err = c.conclude(ctx, a, action, err); err != nil {
		return zero, err
	}

	return value, nil
}

// Transfer offers the release duty of an already open resource. Capacity and
// authority are checked at commit, so there is no refusal before the physical
// open. On any error custody stays with the caller and release is not run.
func Transfer(ctx context.Context, release func() error) (Grant, error) {
	c := from(ctx)
	if c == nil {
		return Grant{}, ErrUnmanaged
	}

	if release == nil {
		return Grant{}, ErrInvalid
	}

	a, err := c.reserve(ctx)
	if err != nil {
		return Grant{}, err
	}

	g, err := c.commit(ctx, a, releaseFunc(release))
	if err != nil {
		c.cancelReservation(a)

		return Grant{}, err
	}

	return Grant{g: g}, nil
}

// Managed reports whether ctx carries a live authority.
func Managed(ctx context.Context) bool {
	c := from(ctx)

	return c != nil && !c.expired()
}
