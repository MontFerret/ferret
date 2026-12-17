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
		account *account
		owner   *scope
		cancel  cancellation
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

	ticket, by, err := p.grant.reserve(observe(ctx))

	return ticket, by.explain(err)
}

// Private opens an operation-owned scope under this permit's owner. The scope
// shares the owner's budget and publishes to it. Its operation must drain it
// on exit. The scope stays bound to this permit: it admits and publishes only
// until the permit is revoked, and it observes the permit's cancellation
// whatever context its operation reserves with. A revoked permit, or one
// issued by a nested scope, has no authority to open another scope.
func (p Permit) Private() (Owner, error) {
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

	child := Owner{&scope{account: g.account, parent: g.owner, origin: g}}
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

// Seal prevents further starts and waits for accepted operations, including
// their rollbacks and child drains. All positive Adds serialize with Revoke.
func (p Permit) Seal() {
	if p.grant == nil {
		return
	}

	p.Revoke()
	p.grant.workers.Wait()
}

func (g *grant) reserve(request cancellation) (Reservation, cancellation, error) {
	a := g.account
	a.mu.Lock()
	defer a.mu.Unlock()

	if by, err := g.check(nil, request); err != nil {
		return Reservation{}, by, err
	}

	if a.charged == a.limit {
		return Reservation{}, cancellation{}, ErrLimit
	}

	root := g.owner.root()
	if root.pending == nil {
		root.pending = new(list.List)
	}

	r := &reservation{account: a, grant: g, pending: root.pending, request: request}
	r.entry = r.pending.PushBack(r)
	a.charged++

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

	by, err = g.commit(resolve(resource), r, request)

	return by.explain(err)
}

func (g *grant) commit(key *acquisitionState, r *reservation, request cancellation) (cancellation, error) {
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

	return cancellation{}, nil
}
