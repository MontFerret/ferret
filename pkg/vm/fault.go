package vm

import (
	"errors"
	"fmt"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

// pendingFault collects the execution faults that closers carried out of
// their Close. A fault is a panic of the run's own work, such as a stream
// worker's read, that was found only when its owner closed. It is kept apart
// from the cleanup failures so the boundary can give it the outcome an
// execution panic has, never the outcome of a failed release.
type pendingFault struct {
	payload any
	rest    error
	found   bool
}

// collect takes the fault a closer carries, if any. The first one found is
// the fault; any other is kept as a recovered secondary.
func (f *pendingFault) collect(closer io.Closer) {
	carrier, ok := closer.(*data.StreamGroupIterator)
	if !ok {
		return
	}

	payload, ok := carrier.TakeFault()
	if !ok {
		return
	}

	if !f.found {
		f.payload = payload
		f.found = true

		return
	}

	f.rest = errors.Join(f.rest, recoveredFault(payload))
}

// secondary returns every collected fault as a recovered error, for a
// boundary that already has its outcome and cannot give the fault its own.
func (f *pendingFault) secondary() error {
	if !f.found {
		return nil
	}

	return joinCleanup(recoveredFault(f.payload), f.rest)
}

// recoveredFault presents an execution panic that was recovered away from the
// instruction that raised it. An error payload stays reachable through
// errors.Is and errors.As.
func recoveredFault(payload any) error {
	if err, ok := payload.(error); ok {
		return fmt.Errorf("unexpected runtime panic: %w", err)
	}

	return fmt.Errorf("unexpected runtime panic: %v", payload)
}

// joinCleanup joins secondary after primary. It returns primary itself when
// there is nothing to join, so an outcome without cleanup failures keeps its
// identity and type.
func joinCleanup(primary, secondary error) error {
	switch {
	case secondary == nil:
		return primary
	case primary == nil:
		return secondary
	default:
		return errors.Join(primary, secondary)
	}
}
