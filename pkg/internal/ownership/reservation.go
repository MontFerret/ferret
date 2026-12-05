package ownership

import "container/list"

type (
	// Reservation is a single charge shared by all copies of the ticket.
	Reservation struct {
		ticket *reservation
	}

	reservation struct {
		account *account
		grant   *grant
		entry   *list.Element
		pending *list.List
		phase   reservationPhase
	}

	reservationPhase uint8
)

const (
	unused reservationPhase = iota
	running
	done
)

// Start irrevocably assigns the slot to factory work. Exactly one caller
// may start. It must commit or acknowledge completion through Rollback.
func (r Reservation) Start() error {
	t := r.ticket
	if t == nil {
		return ErrUnavailable
	}

	t.account.mu.Lock()
	if t.phase != unused {
		t.account.mu.Unlock()
		return ErrUnavailable
	}

	g := t.grant
	if err := g.check(nil); err != nil {
		t.refund()
		t.account.mu.Unlock()
		return g.cancel.explain(err)
	}

	t.phase = running
	t.account.mu.Unlock()

	return nil
}

// Commit spends this running factory's reservation for one fresh acquisition.
// On error the worker must still roll back. Panics from malformed accessors
// propagate to the worker with its rollback responsibility intact.
func (r Reservation) Commit(resource ManagedResource) error {
	t := r.ticket
	if t == nil {
		return ErrUnavailable
	}

	t.account.mu.Lock()
	g := t.grant
	t.account.mu.Unlock()

	if g == nil {
		return ErrUnavailable
	}

	return g.cancel.explain(g.admit(resource, t))
}

// Cancel refunds an unused slot. It cannot release a running worker's charge.
func (r Reservation) Cancel() error {
	t := r.ticket
	if t == nil {
		return ErrUnavailable
	}

	t.account.mu.Lock()
	defer t.account.mu.Unlock()

	switch t.phase {
	case unused:
		t.refund()
	case running:
		return ErrUnavailable
	}

	return nil
}

// Rollback acknowledges completed factory work. Pass nil only after the
// factory has cleaned up its own partial work. Otherwise pass the proven
// fresh handle. A transferred handle retains its owner's release authority.
func (r Reservation) Rollback(fresh *Acquisition) error {
	t := r.ticket
	if t == nil {
		return ErrUnavailable
	}

	a := t.account
	a.mu.Lock()
	if t.phase != running {
		a.mu.Unlock()
		return ErrUnavailable
	}

	t.detach()
	t.phase = done
	a.mu.Unlock()

	if fresh != nil {
		return a.release(fresh.Close)
	}

	a.mu.Lock()
	a.charged--
	a.mu.Unlock()

	return nil
}

// revokePending scans only outstanding publication rights. Detached running
// tickets need no owner link and keep their original account for the refund.
func (s *scope) revokePending() {
	if s.pending == nil {
		return
	}

	for entry := s.pending.Front(); entry != nil; {
		next := entry.Next()
		t := entry.Value.(*reservation)
		if !t.grant.active() {
			t.detach()
			if t.phase == unused {
				t.phase = done
				s.account.charged--
			}
		}

		entry = next
	}
}

func (t *reservation) refund() {
	t.detach()
	t.phase = done
	t.account.charged--
}

func (t *reservation) detach() {
	if t.entry != nil {
		t.pending.Remove(t.entry)
		t.entry = nil
		t.pending = nil
	}

	t.grant = nil
}
