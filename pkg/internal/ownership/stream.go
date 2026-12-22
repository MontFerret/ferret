package ownership

import (
	"context"
	"errors"
)

type (
	// StreamScope holds the permit and the rollback slot for one compiled
	// subscription. Only the separate request reaches the provider.
	StreamScope struct {
		CursorScope
		rollback func() error
	}

	// StreamGroupScope adds the arm's place in the shared commit order and
	// records canceled admissions until all setup workers have joined.
	StreamGroupScope struct {
		StreamScope
		Order             *[]int
		Index             int
		AdmissionCanceled bool
	}

	// StreamAdmission pairs the rollback slot with the optional group arm
	// that owns it. The pair is used only during setup.
	StreamAdmission struct {
		scope *StreamScope
		group *StreamGroupScope
	}
)

// StreamAdmissionOf recognizes only the two compiled wait scopes. A loan
// needs no permit, but its reader still follows managed cancellation.
func StreamAdmissionOf(scope context.Context) (StreamAdmission, bool) {
	switch s := scope.(type) {
	case *StreamScope:
		return StreamAdmission{scope: s}, true
	case *StreamGroupScope:
		if s == nil {
			return StreamAdmission{}, true
		}

		return StreamAdmission{scope: &s.StreamScope, group: s}, true
	default:
		return StreamAdmission{}, false
	}
}

// Rejected records only an account rejection, never a provider error.
// The coordinator skips canceled admissions and adds only missing caller
// cancellation details. Each provider can independently return the caller's
// cause or sentinel, including as part of a larger error.
func (a StreamAdmission) Rejected(err error) error {
	if a.group != nil && a.group.Order != nil {
		a.group.AdmissionCanceled = errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
	}

	return err
}

// CommitArm takes responsibility for a successful factory's output. A
// refused transfer remains charged until Rollback after the workers join.
func (a StreamAdmission) CommitArm(ticket Reservation, candidate Acquisition, owner Owner) error {
	err := ticket.commitAcquisition(candidate, a.group)
	if err != nil {
		a.scope.rollback = func() error {
			_, fault := ticket.RollbackFactory(candidate)

			return Join(fault, owner.Drain())
		}

		return a.Rejected(err)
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
