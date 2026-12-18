package ownership

import (
	"container/list"
	"context"
	"sync"
)

type (
	// Owner is a credential for one execution, private scope or detached result.
	// Copies share revocation. The zero credential has no authority.
	Owner struct {
		scope *scope
	}

	// The account mutex protects credentials, budgets and order lists. When
	// both locks are needed, take account.mu before acquisitionState.mu.
	// No operation locks two accounts. Host code always runs outside both.
	account struct {
		mu      sync.Mutex
		limit   int
		charged int
	}

	// A private scope opened through a permit keeps that permit's grant as
	// its origin: the scope admits and publishes only while the grant is
	// unrevoked and uncanceled. Settlement never consults it.
	scope struct {
		account *account
		parent  *scope
		origin  *grant
		ledger  *ledger
		pending *list.List
		handle  bool
		// held reports that the scope is linked into its origin's held list.
		held   bool
		result bool
		closed bool
	}

	ledger struct {
		// A held scope is linked through its ledger, which exists once the
		// scope commits. Every ledger carries the links; only held scopes
		// use them.
		heldPrev *scope
		heldNext *scope
		order    list.List
		releases sync.WaitGroup
	}
)

// NewExecution creates an independent finite budget. Storage for ledger
// entries and reservations is acquired on demand.
func NewExecution(capacity int) (Owner, error) {
	if capacity <= 0 {
		return Owner{}, ErrCapacity
	}

	return Owner{&scope{account: &account{limit: capacity}}}, nil
}

// Permit grants revocable admission to this owner, for example to joined
// workers of one invocation. Revocation does not settle accepted acquisitions.
func (o Owner) Permit() Permit {
	return o.permit(cancellation{})
}

// PermitContext issues a permit whose admissions observe the parent's cancellation.
func (o Owner) PermitContext(parent context.Context) Permit {
	return o.permit(cancellation{parent: parent, done: parent.Done()})
}

func (o Owner) permit(cancel cancellation) Permit {
	if o.scope == nil {
		return Permit{}
	}

	return Permit{&grant{account: o.scope.account, owner: o.scope, cancel: cancel}}
}

// Private opens an operation-owned scope sharing the enclosing budget.
// Its caller must drain it on exit, including after the parent closes. The
// scope answers to no invocation: an operation running under a permit opens
// its scope with Permit.Private so that the permit keeps restricting it.
func (o Owner) Private() (Owner, error) {
	if o.scope == nil {
		return Owner{}, ErrUnavailable
	}

	s := o.scope
	s.account.mu.Lock()
	defer s.account.mu.Unlock()

	if s.closed || s.parent != nil {
		return Owner{}, ErrUnavailable
	}

	return Owner{&scope{account: s.account, parent: s}}, nil
}

// Publish moves a private obligation to its enclosing owner. Publication
// appends at the parent's acceptance point without spending another slot. A
// scope whose originating permit is revoked or canceled keeps the obligation
// for its own settlement.
func (o Owner) Publish(a *Acquisition) error {
	if o.scope == nil {
		return ErrUnavailable
	}

	s := o.scope
	s.account.mu.Lock()
	by, err := s.publish(a)
	s.account.mu.Unlock()

	return by.explain(err)
}

// Handoff revokes execution credentials and moves the ledger as a unit.
// Running factories retain only rollback authority and their original charge.
func (o Owner) Handoff() (Owner, error) {
	if o.scope == nil {
		return Owner{}, ErrUnavailable
	}

	s := o.scope
	s.account.mu.Lock()
	defer s.account.mu.Unlock()

	if s.closed || s.parent != nil || s.result {
		return Owner{}, ErrUnavailable
	}

	result := &scope{account: s.account, ledger: s.ledger, result: true}
	s.seal()

	return Owner{result}, nil
}

// Settle consumes a single owned obligation before attempting release. Its
// caller receives the attempt's error, including when a concurrent drain waits.
func (o Owner) Settle(a *Acquisition) error {
	if o.scope == nil {
		return ErrUnavailable
	}

	s := o.scope
	s.account.mu.Lock()
	key, err := s.owned(a)
	if err != nil {
		s.account.mu.Unlock()
		if err == ErrSettled {
			return nil
		}

		return err
	}

	l := s.ledger
	release := l.take(key)
	l.releases.Add(1)
	key.mu.Unlock()
	s.account.mu.Unlock()

	defer l.releases.Done()

	return s.account.release(release)
}

// Drain seals this owner's ledger and attempts every outstanding release in
// reverse acceptance order. Concurrent or reentrant repeats perform no work.
// Already-started individual settlements return their errors to their callers.
func (o Owner) Drain() error {
	return Join(o.DrainInto(nil)...)
}

// DrainInto appends one error per failed attempt. A terminal caller can put
// the primary first without unpacking aggregates returned by a provider.
func (o Owner) DrainInto(failures []error) []error {
	if o.scope == nil {
		return failures
	}

	s := o.scope
	account := s.account
	account.mu.Lock()
	if s.closed {
		account.mu.Unlock()
		return failures
	}

	l := s.ledger
	if s.origin != nil {
		if s.held {
			s.origin.unhold(s)
		}

		defer s.origin.workers.Done()
	}

	s.seal()
	account.mu.Unlock()

	if l == nil {
		return failures
	}

	// Sealing prevents new settlements on this ledger. A running child
	// release can still need its parent until the callback returns.
	l.releases.Wait()

	for {
		account.mu.Lock()
		last := l.order.Back()
		if last == nil {
			account.mu.Unlock()
			break
		}

		key := last.Value.(*acquisitionState)
		key.mu.Lock()
		release := l.take(key)
		key.mu.Unlock()
		account.mu.Unlock()

		if err := account.release(release); err != nil {
			failures = append(failures, err)
		}
	}

	return failures
}

// active reports whether the scope still admits and publishes. A private
// scope also needs its originating grant: revoking that grant ends the scope's
// admission for good while its accepted obligations stay settleable.
func (s *scope) active() bool {
	if s.closed {
		return false
	}

	if s.parent == nil {
		return true
	}

	return !s.parent.closed && (s.origin == nil || s.origin.owner != nil)
}

// publish runs under the account lock and returns the cancellation that
// rejected, if any, for the caller to explain after unlocking.
func (s *scope) publish(a *Acquisition) (cancellation, error) {
	if s.parent == nil || !s.active() {
		return cancellation{}, ErrUnavailable
	}

	if s.origin != nil && s.origin.cancel.observed() {
		return s.origin.cancel, context.Canceled
	}

	key, err := s.owned(a)
	if err != nil {
		return cancellation{}, err
	}
	defer key.mu.Unlock()

	s.ledger.order.Remove(key.entry)
	s.parent.register(key)

	return cancellation{}, nil
}

func (s *scope) root() *scope {
	if s.parent != nil {
		return s.parent
	}

	return s
}

func (s *scope) seal() {
	root := s.root()
	s.closed = true
	s.ledger = nil
	s.parent = nil
	s.origin = nil
	root.revokePending()
	s.pending = nil
}

// owned returns a locked state only on success. Caller holds the account lock.
func (s *scope) owned(a *Acquisition) (*acquisitionState, error) {
	if a.ResourceID() == 0 {
		return nil, ErrInvalid
	}

	key := a.state
	key.mu.Lock()
	switch {
	case key.release == nil:
		key.mu.Unlock()
		return nil, ErrSettled
	case s.closed:
		key.mu.Unlock()
		return nil, ErrUnavailable
	case key.owner == nil || key.owner != s.ledger:
		key.mu.Unlock()
		return nil, ErrOwned
	}

	return key, nil
}

func (s *scope) register(key *acquisitionState) {
	if s.ledger == nil {
		s.ledger = new(ledger)
	}

	key.owner = s.ledger
	key.entry = s.ledger.order.PushBack(key)
}

func (l *ledger) take(key *acquisitionState) func() error {
	l.order.Remove(key.entry)
	release := key.release
	key.entry = nil
	key.owner = nil
	key.release = nil

	return release
}

func (a *account) release(release func() error) error {
	defer func() {
		a.mu.Lock()
		a.charged--
		a.mu.Unlock()
	}()

	return AttemptRelease(release)
}
