package ownership

import (
	"container/list"
	"errors"
	"sync"
)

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
		workers *sync.WaitGroup
		request cancellation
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

	if by, err := t.grant.check(nil, t.request); err != nil {
		t.refund()
		t.account.mu.Unlock()

		return by.explain(err)
	}

	t.phase = running
	t.workers = &t.grant.workers
	t.workers.Add(1)
	t.account.mu.Unlock()

	return nil
}

// Commit spends this running factory's reservation for one fresh acquisition.
// On error the worker must still roll back. Panics from malformed accessors
// propagate to the worker with its rollback responsibility intact.
func (r Reservation) Commit(resource ManagedResource) error {
	g := r.currentGrant()
	if g == nil {
		return ErrUnavailable
	}

	return g.admit(resource, r.ticket, cancellation{})
}

// CommitAcquisition spends the reservation using an already validated
// canonical snapshot. The live owner and budget are checked at commit.
func (r Reservation) CommitAcquisition(candidate Acquisition) error {
	return r.commitAcquisition(candidate, nil)
}

func (r Reservation) commitAcquisition(candidate Acquisition, arm *StreamScope) error {
	g := r.currentGrant()
	if g == nil {
		return ErrUnavailable
	}

	by, err := g.commit(candidate.state, r.ticket, cancellation{}, arm)

	return by.explain(err)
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
	var release func() error
	if fresh != nil {
		release = fresh.Close
	}

	_, err := r.rollback(release)

	return err
}

// RollbackFactory refunds a factory's reservation. A candidate that still has
// producer authority is released before the refund. Another owner's claim or
// a prior settlement requires no release. The boolean reports revocation
// observed when the worker acknowledges completion.
func (r Reservation) RollbackFactory(candidate Acquisition) (bool, error) {
	if candidate.state == nil {
		return r.rollback(nil)
	}

	return r.rollback(func() error {
		release, _ := candidate.takeProducerRelease()
		if release == nil {
			return nil
		}

		return release()
	})
}

// AbortFactory settles an uncommitted factory through RollbackFactory and
// returns err with the outcome folded in. ErrUnavailable follows err when the
// rollback observed revocation and err does not already carry it, so a factory
// failure and a revocation stay independently discoverable. A rollback error
// comes last. A nil err stays free of the revocation cause: it marks a factory
// that is unwinding with its own panic.
func (r Reservation) AbortFactory(candidate Acquisition, err error) error {
	revoked, cleanup := r.RollbackFactory(candidate)
	if revoked && err != nil && !errors.Is(err, ErrUnavailable) {
		return Join(err, ErrExpired, cleanup)
	}

	return Join(err, cleanup)
}

func (r Reservation) currentGrant() *grant {
	t := r.ticket
	if t == nil {
		return nil
	}

	t.account.mu.Lock()
	defer t.account.mu.Unlock()

	return t.grant
}

func (r Reservation) rollback(release func() error) (bool, error) {
	t := r.ticket
	if t == nil {
		return false, ErrUnavailable
	}

	a := t.account
	a.mu.Lock()
	if t.phase != running {
		a.mu.Unlock()

		return false, ErrUnavailable
	}

	revoked := t.grant == nil || !t.grant.active()
	// Revocation detaches the ticket from pending publication, but the issuer
	// must still wait until release returns and the charge is refunded.
	defer t.workers.Done()
	t.workers = nil

	if release == nil {
		t.refund()
		a.mu.Unlock()

		return revoked, nil
	}

	t.detach()
	t.phase = done
	a.mu.Unlock()

	return revoked, a.release(release)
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
	t.request = cancellation{}
}
