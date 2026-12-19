// Package own is the OWN.X2c research prototype of context-carried resource
// management. It depends on the standard library only, so the same sources
// serve the experiment module and the patched baseline export.
//
// One authority travels in a standard context.Context. An execution authority
// lasts until the execution's terminal seal. An operation scope is a derived
// authority whose acquisitions are private and end with the scope. A
// conversion authority admits against a detached result's account.
//
// Nothing here is production code.
package own

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

var (
	// ErrUnmanaged reports that the context carries no resource authority. A
	// managed producer must fail with it instead of opening on its own.
	ErrUnmanaged = errors.New("own: context carries no resource authority")

	// ErrExpired reports that the authority found in the context was sealed.
	ErrExpired = errors.New("own: resource authority has expired")

	// ErrLimit reports that the account is at capacity. The factory never ran.
	ErrLimit = errors.New("own: resource limit reached")

	// ErrSettled reports an operation on a grant that was already released.
	ErrSettled = errors.New("own: grant already settled")

	// ErrInvalid reports a factory that returned no usable resource.
	ErrInvalid = errors.New("own: factory returned an invalid resource")

	// ErrBusy reports a result close or second conversion during a conversion.
	ErrBusy = errors.New("own: result conversion in progress or already done")
)

const (
	stateActive uint32 = iota
	stateSealed
)

const (
	kindExecution uint32 = iota
	kindScope
	kindConversion
	kindInvocation
)

const (
	grantLive uint8 = iota
	grantSettling
	grantSettled
)

const (
	metaJoin      uint32 = 1
	metaKindShift        = 1
	metaKindMask  uint32 = 3 << metaKindShift
	metaLimitMax         = 1<<24 - 1
	metaLimitBits        = 8
)

type (
	// Stats is research instrumentation for one account.
	Stats struct {
		Accepted  int // grants committed
		Released  int // release attempts completed
		Refused   int // reservations refused at capacity
		Rollbacks int // fresh resources rolled back after a lost commit
		Charged   int // reserved + private + published + settling
		Peak      int // maximum charged
		Live      int // grants linked in any custodian list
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

	account struct {
		cond     *sync.Cond
		head     *grant
		tail     *grant
		sets     *privateSet // private sets holding charges, newest first
		stats    Stats
		limit    int
		inflight int
		seq      atomic.Uint64
		mu       sync.Mutex
		join     bool
		used     bool // a slot was reserved at least once
	}

	// privateSet is the custodian of one operation's unpublished duties.
	privateSet struct {
		acct     atomic.Pointer[account]
		owner    *authority // scope authority; nil for a captured region
		head     *grant
		tail     *grant
		prev     *privateSet
		next     *privateSet
		inflight int
		ended    atomic.Bool
		linked   bool
	}

	grant struct {
		acct    atomic.Pointer[account]
		set     *privateSet // nil once published; guarded by account.mu
		prev    *grant
		next    *grant
		release io.Closer // held as the interface: no closure per record
		seq     uint64
		state   uint8 // guarded by account.mu
		pinned  bool
	}

	// authority is the only context type the prototype adds. Its 48 bytes are
	// the fixed ownership cost of one execution, scope or conversion.
	authority struct {
		context.Context
		acct  atomic.Pointer[account] // root authorities only
		up    *authority              // enclosing authority; nil for a root
		priv  *privateSet             // custodian of private duties, if any
		state atomic.Uint32
		meta  uint32 // limit, kind and join policy
	}

	authorityKey struct{}
)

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

	return c.Context.Value(key)
}

func from(ctx context.Context) *authority {
	if ctx == nil {
		return nil
	}

	c, _ := ctx.Value(authorityKey{}).(*authority)

	return c
}

func newMeta(kind uint32, limit int, join bool) uint32 {
	if limit < 0 {
		limit = 0
	}

	if limit > metaLimitMax {
		limit = metaLimitMax
	}

	meta := uint32(limit)<<metaLimitBits | kind<<metaKindShift

	if join {
		meta |= metaJoin
	}

	return meta
}

func (c *authority) kind() uint32 { return c.meta & metaKindMask >> metaKindShift }
func (c *authority) limit() int   { return int(c.meta >> metaLimitBits) }
func (c *authority) join() bool   { return c.meta&metaJoin != 0 }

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

	a := &account{limit: root.limit(), join: root.join()}

	if root.acct.CompareAndSwap(nil, a) {
		return a
	}

	return root.acct.Load()
}

// expired reports whether this authority or any enclosing one was sealed.
func (c *authority) expired() bool {
	for ; c != nil; c = c.up {
		if c.state.Load() != stateActive {
			return true
		}
	}

	return false
}

// admit checks the owning root's own cancellation first, so a context derived
// with WithoutCancel or a fresh deadline cannot outlive it, then the caller's
// context, which may only restrict further.
func (c *authority) admit(ctx context.Context) error {
	if c.expired() {
		return ErrExpired
	}

	root := c.root()

	if err := root.Context.Err(); err != nil {
		return cancellation(root.Context, err)
	}

	if err := ctx.Err(); err != nil {
		return cancellation(ctx, err)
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

// reserve charges one slot before the factory runs.
func (c *authority) reserve(ctx context.Context) (*account, error) {
	if err := c.admit(ctx); err != nil {
		return nil, err
	}

	a := c.account()
	if a == nil {
		return nil, ErrExpired
	}

	a.mu.Lock()

	if c.expired() {
		pristine := !a.used
		a.mu.Unlock()

		if root := c.root(); pristine && root.state.Load() != stateActive {
			// Drop an account that was created on an already sealed root. A
			// used account is never dropped: between the seal and the
			// detachment it still has to reach the result or the drain.
			root.acct.CompareAndSwap(a, nil)
		}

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

	a.inflight++

	if c.priv != nil {
		// Bind the set to its account only after the locked recheck, so an
		// account created on a sealed root can never claim it. A scope that
		// ends concurrently either sees this binding or seals first, in which
		// case the commit below loses and rolls back.
		c.priv.acct.CompareAndSwap(nil, a)
		c.priv.inflight++
		a.link(c.priv)
	}

	a.mu.Unlock()

	return a, nil
}

// cancelReservation returns an unused slot.
func (c *authority) cancelReservation(a *account) {
	a.mu.Lock()
	a.stats.Charged--
	c.endInflight(a)
	a.mu.Unlock()
}

func (c *authority) endInflight(a *account) {
	a.inflight--

	if c.priv != nil {
		c.priv.inflight--
	}

	if a.cond != nil {
		a.cond.Broadcast()
	}
}

// commit accepts a proven fresh resource. When the authority lost the race
// with seal or cancellation the caller must roll the resource back; the slot
// stays charged until that rollback returns.
func (c *authority) commit(ctx context.Context, a *account, release io.Closer) (*grant, error) {
	admitErr := c.admit(ctx)

	a.mu.Lock()

	if admitErr == nil && c.expired() {
		admitErr = ErrExpired
	}

	if admitErr != nil {
		a.mu.Unlock()

		return nil, admitErr
	}

	g := &grant{release: release, seq: a.seq.Add(1)}
	g.acct.Store(a)

	if c.priv != nil {
		g.set = c.priv
		c.priv.push(g)
	} else {
		a.push(g)
	}

	a.stats.Accepted++
	a.stats.Live++
	c.endInflight(a)
	a.mu.Unlock()

	return g, nil
}

// rollback closes a fresh resource whose commit lost, then returns its slot.
func (c *authority) rollback(a *account, release io.Closer) error {
	err := attempt(release)

	a.mu.Lock()
	a.stats.Rollbacks++
	a.stats.Charged--
	c.endInflight(a)
	a.mu.Unlock()

	return err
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

// link records a private set that holds charges, so a terminal drain can end
// private work that a contract-violating operation left open.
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

// claim unlinks a live grant and marks it settling. The caller holds a.mu.
func (a *account) claim(g *grant) io.Closer {
	if g.state != grantLive {
		return nil
	}

	if g.set != nil {
		g.set.unlink(g)
		g.set = nil
	} else {
		a.unlink(g)
	}

	g.state = grantSettling
	release := g.release
	g.release = nil
	a.stats.Live--

	return release
}

// finish completes one release attempt and erases the record's links.
func (a *account) finish(g *grant) {
	a.mu.Lock()
	g.state = grantSettled
	a.stats.Charged--
	a.stats.Released++
	a.mu.Unlock()
	g.acct.Store(nil)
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

// waitIdle blocks until no factory is in flight for the given counter. The
// caller holds a.mu.
func (a *account) waitIdle(inflight *int) {
	if !a.join {
		return
	}

	for *inflight > 0 {
		if a.cond == nil {
			a.cond = sync.NewCond(&a.mu)
		}

		a.cond.Wait()
	}
}

// drain releases every grant of one custodian list in reverse acceptance
// order. Each release is claimed before provider code runs and is attempted
// exactly once. tail is called with a.mu held.
func (a *account) drain(tail func() *grant) error {
	var errs []error

	for {
		a.mu.Lock()
		g := tail()

		if g == nil {
			a.mu.Unlock()

			break
		}

		release := a.claim(g)
		a.mu.Unlock()

		if err := attempt(release); err != nil {
			errs = append(errs, err)
		}

		a.finish(g)
	}

	return errors.Join(errs...)
}

// drainSets ends private work still charged to the account, newest first.
func (a *account) drainSets() error {
	var errs []error

	for {
		a.mu.Lock()
		s := a.sets

		if s == nil {
			a.mu.Unlock()

			break
		}

		a.unlinkSet(s)
		a.mu.Unlock()
		s.ended.Store(true)

		if s.owner != nil {
			s.owner.state.Store(stateSealed)
		}

		if err := a.drain(func() *grant { return s.tail }); err != nil {
			errs = append(errs, err)
		}

		s.acct.Store(nil)
	}

	return errors.Join(errs...)
}

// drainAll is the terminal drain: private work first, then publications.
func (a *account) drainAll() error {
	a.mu.Lock()
	a.waitIdle(&a.inflight)
	a.mu.Unlock()

	return join(a.drainSets(), a.drain(func() *grant { return a.tail }))
}

func (a *account) snapshot() Stats {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.stats
}

// Release settles the duty early. Repeated release is inert.
func (g Grant) Release() error {
	if g.g == nil {
		return nil
	}

	a := g.g.acct.Load()
	if a == nil {
		return nil
	}

	a.mu.Lock()
	release := a.claim(g.g)
	a.mu.Unlock()

	if release == nil {
		return nil
	}

	err := attempt(release)
	a.finish(g.g)

	return err
}

// Publish moves a private duty and its charge to the enclosing execution or
// converting result before any alias escapes. On a duty that is already
// published it only pins the duty against region capture.
func (g Grant) Publish() error {
	if g.g == nil {
		return ErrSettled
	}

	a := g.g.acct.Load()
	if a == nil {
		return ErrSettled
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if g.g.state != grantLive {
		return ErrSettled
	}

	if set := g.g.set; set != nil {
		if set.ended.Load() || (set.owner != nil && set.owner.expired()) {
			return ErrExpired
		}

		set.unlink(g.g)
		g.g.set = nil
		a.push(g.g)
	}

	g.g.pinned = true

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

	a.mu.Lock()
	defer a.mu.Unlock()

	return g.g.state == grantLive
}

// AcquireGrant admits, opens and commits one fresh resource. The slot is
// reserved before open runs, so a full account never starts the factory. The
// duty lands in the innermost authority carried by ctx: an operation scope
// keeps it private, an execution or conversion publishes it.
func AcquireGrant[T io.Closer](ctx context.Context, open func(context.Context) (T, error)) (T, Grant, error) {
	return acquire(from(ctx), ctx, open)
}

func acquire[T io.Closer](c *authority, ctx context.Context, open func(context.Context) (T, error)) (T, Grant, error) {
	var zero T

	if c == nil {
		return zero, Grant{}, ErrUnmanaged
	}

	a, err := c.reserve(ctx)
	if err != nil {
		return zero, Grant{}, err
	}

	settled := false

	defer func() {
		// A panicking factory owns its partial construction. Only the slot
		// is returned here; the panic continues.
		if !settled {
			c.cancelReservation(a)
		}
	}()

	value, err := open(ctx)
	if err != nil {
		settled = true

		if usable(value) {
			return zero, Grant{}, join(err, c.rollback(a, value))
		}

		c.cancelReservation(a)

		return zero, Grant{}, err
	}

	if !usable(value) {
		settled = true
		c.cancelReservation(a)

		return zero, Grant{}, ErrInvalid
	}

	g, err := c.commit(ctx, a, value)
	settled = true

	if err != nil {
		return zero, Grant{}, join(err, c.rollback(a, value))
	}

	return value, Grant{g: g}, nil
}

// Acquire is AcquireGrant for producers that need no handle.
func Acquire[T io.Closer](ctx context.Context, open func(context.Context) (T, error)) (T, error) {
	value, _, err := AcquireGrant(ctx, open)

	return value, err
}

// Adopt transfers an already open resource. Capacity is checked at commit, so
// there is no refusal before the physical open. On any error custody stays
// with the caller and the resource is not closed.
func Adopt(ctx context.Context, resource io.Closer) (Grant, error) {
	c := from(ctx)
	if c == nil {
		return Grant{}, ErrUnmanaged
	}

	if !usable(resource) {
		return Grant{}, ErrInvalid
	}

	a, err := c.reserve(ctx)
	if err != nil {
		return Grant{}, err
	}

	g, err := c.commit(ctx, a, resource)
	if err != nil {
		c.cancelReservation(a)

		return Grant{}, err
	}

	return Grant{g: g}, nil
}

func usable(value any) bool {
	if value == nil {
		return false
	}

	rv := reflect.ValueOf(value)

	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		return !rv.IsNil()
	default:
		return true
	}
}

// Managed reports whether ctx carries a live authority.
func Managed(ctx context.Context) bool {
	c := from(ctx)

	return c != nil && !c.expired()
}
