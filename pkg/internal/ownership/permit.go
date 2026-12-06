package ownership

import (
	"container/list"
	"context"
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
	}
)

// Adopt accepts a producer-owned acquisition or a repeat from this owner.
// Failed validation, conflicts and capacity rejection preserve its disposition.
func (p Permit) Adopt(resource ManagedResource) error {
	if p.grant == nil {
		return ErrUnavailable
	}

	return p.grant.cancel.explain(p.grant.admit(resource, nil))
}

// Reserve charges one slot before any factory work can start.
func (p Permit) Reserve() (Reservation, error) {
	if p.grant == nil {
		return Reservation{}, ErrUnavailable
	}

	g := p.grant
	ticket, err := g.reserve()

	return ticket, g.cancel.explain(err)
}

func (g *grant) reserve() (Reservation, error) {
	a := g.account
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := g.check(nil); err != nil {
		return Reservation{}, err
	}

	if a.charged == a.limit {
		return Reservation{}, ErrLimit
	}

	root := g.owner.root()
	if root.pending == nil {
		root.pending = new(list.List)
	}

	r := &reservation{account: a, grant: g, pending: root.pending, phase: unused}
	r.entry = r.pending.PushBack(r)
	a.charged++

	return Reservation{r}, nil
}

// Private opens an operation-owned scope under this permit's owner. The scope
// shares the owner's budget and publishes to it. Its operation must drain it
// on exit. A revoked permit, or one issued by a nested scope, has no authority
// to open another scope.
func (p Permit) Private() (Owner, error) {
	if p.grant == nil {
		return Owner{}, ErrUnavailable
	}

	g := p.grant
	g.account.mu.Lock()
	defer g.account.mu.Unlock()

	if !g.active() || g.owner.parent != nil {
		return Owner{}, ErrUnavailable
	}

	return Owner{&scope{account: g.account, parent: g.owner}}, nil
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

func (g *grant) active() bool {
	return g.owner != nil && g.owner.active()
}

func (g *grant) check(r *reservation) error {
	if !g.active() || (r != nil && (r.phase != running || r.grant != g)) {
		return ErrUnavailable
	}

	if g.cancel.observed() {
		return context.Canceled
	}

	return nil
}

func (g *grant) admit(resource ManagedResource, r *reservation) error {
	a := g.account
	a.mu.Lock()
	err := g.check(r)
	a.mu.Unlock()

	if err != nil {
		return err
	}

	return g.commit(resolve(resource), r)
}

func (g *grant) commit(key *acquisitionState, r *reservation) error {
	a := g.account
	a.mu.Lock()
	defer a.mu.Unlock()

	if key != nil {
		key.mu.Lock()
		defer key.mu.Unlock()
	}

	if err := g.check(r); err != nil {
		return err
	}

	if key == nil {
		return ErrInvalid
	}

	switch {
	case key.release == nil:
		return ErrSettled
	case key.owner != nil:
		if r == nil && key.owner == g.owner.ledger {
			return nil
		}

		return ErrOwned
	case r != nil:
		r.detach()
		r.phase = done
	case a.charged == a.limit:
		return ErrLimit
	default:
		a.charged++
	}

	g.owner.register(key)

	return nil
}
