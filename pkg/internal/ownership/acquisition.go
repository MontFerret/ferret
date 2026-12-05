// Package ownership implements acquisition grants independently of VM execution.
package ownership

import (
	"container/list"
	"io"
	"sync"
	"sync/atomic"
)

type (
	// Acquisition is a copyable reference to one physical release obligation.
	// Only the constructor can create its private state.
	Acquisition struct {
		state *acquisitionState
	}

	// ManagedResource is the structural input accepted from the runtime API.
	ManagedResource interface {
		io.Closer
		ResourceID() uint64
		Acquisition() *Acquisition
	}

	acquisitionState struct {
		release func() error
		owner   *ledger
		entry   *list.Element
		id      uint64
		mu      sync.Mutex
	}
)

var diagnosticID atomic.Uint64

// NewAcquisition binds a fresh, producer-owned release action. A nil action
// produces an invalid handle.
func NewAcquisition(release func() error) *Acquisition {
	if release == nil {
		return &Acquisition{}
	}

	id := diagnosticID.Add(1)
	for id == 0 {
		id = diagnosticID.Add(1)
	}

	return &Acquisition{state: &acquisitionState{id: id, release: release}}
}

// Acquisition exposes the handle for managed admission.
func (a *Acquisition) Acquisition() *Acquisition {
	return a
}

// ResourceID returns the stable diagnostic ID, or zero for an invalid handle.
func (a *Acquisition) ResourceID() uint64 {
	if a == nil || a.state == nil {
		return 0
	}

	return a.state.id
}

// Close releases a producer-owned acquisition. A live Ferret owner must use
// its own credential. Closing a settled alias succeeds without another attempt.
func (a *Acquisition) Close() error {
	release, err := a.takeProducerRelease()
	if release == nil {
		return err
	}

	return AttemptRelease(release)
}

// takeProducerRelease consumes the producer's action only while it still owns
// the acquisition. Its authority error is distinct from any release error.
func (a *Acquisition) takeProducerRelease() (func() error, error) {
	if a.ResourceID() == 0 {
		return nil, ErrInvalid
	}

	s := a.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.owner != nil {
		return nil, ErrOwned
	}

	release := s.release
	s.release = nil

	return release, nil
}
