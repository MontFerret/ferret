package ownership

import (
	"container/list"
	"context"
	"sync"
)

type (
	// Permit authorizes admission only. Copies share the same revocation.
	Permit struct {
		grant *grant
	}

	grant struct {
		cancel  cancellation
		account *account
		owner   *scope
		// held is the newest committed handle scope this permit opened that
		// its handle has neither settled nor published. The scopes link back
		// in commit order through their ledgers.
		held    *scope
		workers sync.WaitGroup
	}
)

// Adopt accepts a producer-owned acquisition or a repeat from this owner.
// Failed validation, conflicts and capacity rejection preserve its disposition.
func (p Permit) Adopt(resource ManagedResource) error {
	return p.AdoptContext(context.Background(), resource)
}

// AdoptContext additionally checks the offering request at entry and commit.
func (p Permit) AdoptContext(ctx context.Context, resource ManagedResource) error {
	if p.grant == nil {
		return ErrUnavailable
	}

	return p.grant.admit(resource, nil, observe(ctx))
}

// Reserve charges one slot before any factory work can start.
func (p Permit) Reserve() (Reservation, error) {
	return p.ReserveContext(context.Background())
}

// ReserveContext restricts a reservation to both the issuer and the request.
// Deriving an I/O context cannot remove the issuer's cancellation.
func (p Permit) ReserveContext(ctx context.Context) (Reservation, error) {
	if p.grant == nil {
		return Reservation{}, ErrUnavailable
	}

	ticket, by, err := p.grant.reserve(observe(ctx), false)

	return ticket, by.explain(err)
}

// ReserveAndStart assigns an immediate factory under the account lock. It
// has no unused phase to revoke. Commit still checks the live grant, and
// the worker retains its charge until commit or completed rollback.
func (p Permit) ReserveAndStart() (Reservation, error) {
	if p.grant == nil {
		return Reservation{}, ErrUnavailable
	}

	ticket, by, err := p.grant.reserve(cancellation{}, true)

	return ticket, by.explain(err)
}

// Private opens an operation-owned scope under this permit's owner. The scope
// shares the owner's budget and publishes to it. Its operation must drain it
// on exit. The scope stays bound to this permit: it admits and publishes only
// until the permit is revoked, and it observes the permit's cancellation
// whatever context its operation reserves with. A revoked permit, or one
// issued by a nested scope, has no authority to open another scope.
func (p Permit) Private() (Owner, error) {
	return p.private(false)
}

// PrivateHandle opens a private scope like Private for an operation whose
// result is a handle, such as a cursor, rather than the calling frame. Once
// the scope commits an acquisition, SettleAbandoned can settle it for a handle
// that never settles or publishes.
func (p Permit) PrivateHandle() (Owner, error) {
	return p.private(true)
}

func (p Permit) private(handle bool) (Owner, error) {
	if p.grant == nil {
		return Owner{}, ErrUnavailable
	}

	g := p.grant
	g.account.mu.Lock()
	if !g.active() || g.owner.parent != nil {
		g.account.mu.Unlock()

		return Owner{}, ErrUnavailable
	}

	if g.cancel.observed() {
		g.account.mu.Unlock()

		return Owner{}, g.cancel.explain(context.Canceled)
	}

	child := Owner{&scope{account: g.account, parent: g.owner, origin: g, handle: handle}}
	g.workers.Add(1)
	g.account.mu.Unlock()

	return child, nil
}

// Revoke stops publication and refunds unused reservations. A running worker
// retains its slot through the completion of its rollback.
func (p Permit) Revoke() {
	if p.grant == nil {
		return
	}

	g := p.grant
	g.account.mu.Lock()
	defer g.account.mu.Unlock()

	if g.owner != nil {
		root := g.owner.root()
		g.owner = nil
		root.revokePending()
	}
}

// SettleAbandoned revokes the permit, then settles every committed handle
// scope that its handle has neither settled nor published, newest commit
// first, appending one error per failed release. Call it only when no handle
// can still be in legitimate use, such as after every callback of an execution
// has returned. An uncommitted operation is left to its rollback; Seal joins it.
func (p Permit) SettleAbandoned(failures []error) []error {
	if p.grant == nil {
		return failures
	}

	p.Revoke()

	// Revocation makes every private scope of this permit inactive, so no
	// commit can extend the list while it is drained.
	g := p.grant
	for {
		g.account.mu.Lock()
		s := g.held
		if s == nil {
			g.account.mu.Unlock()

			return failures
		}

		g.unhold(s)
		g.account.mu.Unlock()

		failures = Owner{s}.DrainInto(failures)
	}
}

// hold links a committed handle scope as the newest held one. The caller
// holds the account lock.
func (g *grant) hold(s *scope) {
	s.ledger.heldPrev = g.held
	if g.held != nil {
		g.held.ledger.heldNext = s
	}

	g.held = s
	s.held = true
}

// unhold unlinks a held scope before it drains. The caller holds the account
// lock.
func (g *grant) unhold(s *scope) {
	l := s.ledger
	if l.heldNext != nil {
		l.heldNext.ledger.heldPrev = l.heldPrev
	} else {
		g.held = l.heldPrev
	}

	if l.heldPrev != nil {
		l.heldPrev.ledger.heldNext = l.heldNext
	}

	l.heldPrev, l.heldNext = nil, nil
	s.held = false
}

// Seal prevents further starts and waits for accepted operations, including
// their rollbacks and child drains. All positive Adds serialize with Revoke.
func (p Permit) Seal() {
	if p.grant == nil {
		return
	}

	p.Revoke()
	p.grant.workers.Wait()
}

func (g *grant) reserve(request cancellation, start bool) (Reservation, cancellation, error) {
	a := g.account
	a.mu.Lock()
	defer a.mu.Unlock()

	if by, err := g.check(nil, request); err != nil {
		return Reservation{}, by, err
	}

	if a.charged == a.limit {
		return Reservation{}, cancellation{}, ErrLimit
	}

	r := &reservation{account: a, grant: g, request: request}
	a.charged++
	if start {
		r.start()
	} else {
		root := g.owner.root()
		if root.pending == nil {
			root.pending = new(list.List)
		}

		r.pending = root.pending
		r.entry = r.pending.PushBack(r)
	}

	return Reservation{r}, cancellation{}, nil
}

func (g *grant) active() bool {
	return g.owner != nil && g.owner.active()
}

// check runs under the account lock. A cancellation outcome names the context
// that rejected, for the caller to explain after unlocking: the authority that
// opened a private scope is consulted before the grant's own context, so a
// separate producer context can add restrictions but never lift them.
func (g *grant) check(r *reservation, request cancellation) (cancellation, error) {
	if !g.active() || (r != nil && (r.phase != running || r.grant != g)) {
		return cancellation{}, ErrUnavailable
	}

	if origin := g.owner.origin; origin != nil && origin.cancel.observed() {
		return origin.cancel, context.Canceled
	}

	if g.cancel.observed() {
		return g.cancel, context.Canceled
	}

	if r != nil {
		request = r.request
	}

	if request.observed() {
		return request, context.Canceled
	}

	return cancellation{}, nil
}

func (g *grant) admit(resource ManagedResource, r *reservation, request cancellation) error {
	a := g.account
	a.mu.Lock()
	by, err := g.check(r, request)
	if err == nil && r == nil {
		// A transfer can be in host accessors when the issuer seals.
		g.workers.Add(1)
		defer g.workers.Done()
	}

	a.mu.Unlock()

	if err != nil {
		return by.explain(err)
	}

	by, err = g.commit(resolve(resource), r, request, nil)

	return by.explain(err)
}

func (g *grant) commit(key *acquisitionState, r *reservation, request cancellation, arm *StreamGroupScope) (cancellation, error) {
	a := g.account
	a.mu.Lock()
	defer a.mu.Unlock()

	if key != nil {
		key.mu.Lock()
		defer key.mu.Unlock()
	}

	if by, err := g.check(r, request); err != nil {
		return by, err
	}

	if key == nil {
		return cancellation{}, ErrInvalid
	}

	switch {
	case key.release == nil:
		return cancellation{}, ErrSettled
	case key.owner != nil:
		if r == nil && key.owner == g.owner.ledger {
			return cancellation{}, nil
		}

		return cancellation{}, ErrOwned
	case r != nil:
		r.detach()
		r.phase = done
		defer r.workers.Done()
		r.workers = nil
	case a.charged == a.limit:
		return cancellation{}, ErrLimit
	default:
		a.charged++
	}

	g.owner.register(key)
	if s := g.owner; s.handle && !s.held && s.origin != nil {
		s.origin.hold(s)
	}

	if arm != nil && arm.Order != nil {
		*arm.Order = append(*arm.Order, arm.Index)
	}

	return cancellation{}, nil
}
