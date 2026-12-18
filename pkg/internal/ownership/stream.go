package ownership

import (
	"context"
	"errors"
)

// StreamScope is the admission side of a compiled wait. Only the separate
// request goes to the provider. Group arms share a preallocated order slice
// under the execution account lock. Each worker owns its own rollback slot
// until all setup workers have joined.
type StreamScope struct {
	CursorScope
	Order             *[]int
	rollback          func() error
	Index             int
	AdmissionCanceled bool
}

// Rejected records only an account rejection, never a provider error.
// The coordinator skips canceled admissions and adds only missing caller
// cancellation details. Each provider can independently return the caller's
// cause or sentinel, including as part of a larger error.
func (s *StreamScope) Rejected(err error) error {
	if s != nil && s.Order != nil {
		s.AdmissionCanceled = errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
	}

	return err
}

// CommitArm takes responsibility for a successful factory's output. A
// refused transfer remains charged until Rollback after the workers join.
func (s *StreamScope) CommitArm(ticket Reservation, candidate Acquisition, owner Owner) error {
	err := ticket.commitAcquisition(candidate, s)
	if err != nil {
		s.rollback = func() error {
			_, fault := ticket.RollbackFactory(candidate)

			return Join(fault, owner.Drain())
		}

		return s.Rejected(err)
	}

	return nil
}

// Rollback consumes an unaccepted arm once. Keep its fault separate from
// work cancellation, even if a provider returns the cancellation sentinel.
func (s *StreamScope) Rollback() error {
	rollback := s.rollback
	if rollback == nil {
		return nil
	}

	s.rollback = nil

	return rollback()
}
