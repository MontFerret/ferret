package ownership

import "container/list"

type (
	// Permit authorizes admission only. Copies share the same revocation.
	Permit struct {
		grant *grant
	}

	grant struct {
		account *account
		owner   *scope
	}
)

// Adopt accepts a producer-owned acquisition or a repeat from this owner.
// Failed validation, conflicts and capacity rejection preserve its disposition.
func (p Permit) Adopt(resource ManagedResource) error {
	if p.grant == nil {
		return ErrUnavailable
	}

	return p.grant.admit(resource, nil)
}

// Reserve charges one slot before any factory work can start.
func (p Permit) Reserve() (Reservation, error) {
	if p.grant == nil {
		return Reservation{}, ErrUnavailable
	}

	g := p.grant
	a := g.account
	a.mu.Lock()
	defer a.mu.Unlock()

	if !g.active() {
		return Reservation{}, ErrUnavailable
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

func (g *grant) canAdmit(r *reservation) bool {
	return g.active() && (r == nil || (r.phase == running && r.grant == g))
}

func (g *grant) admit(resource ManagedResource, r *reservation) error {
	a := g.account
	a.mu.Lock()
	available := g.canAdmit(r)
	a.mu.Unlock()

	if !available {
		return ErrUnavailable
	}

	key, err := resolve(resource)

	a.mu.Lock()
	defer a.mu.Unlock()

	if !g.canAdmit(r) {
		return ErrUnavailable
	}

	if err != nil {
		return err
	}

	key.mu.Lock()
	defer key.mu.Unlock()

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
