package cleanup

import "errors"

// outcome labels the cleanup branch of an ordinary error return. If a later
// callback unwinds, its owner can still deliver just the cleanup occurrences.
type outcome struct {
	work    error
	cleanup error
}

func (e *outcome) Error() string { return errors.Join(e.work, e.cleanup).Error() }

func (e *outcome) Unwrap() []error {
	if e.work == nil {
		return []error{e.cleanup}
	}
	return []error{e.work, e.cleanup}
}

// WithFailures joins the cleanup component after the work outcome.
func WithFailures(work, failures error) error {
	if failures == nil {
		return work
	}
	return &outcome{work: work, cleanup: failures}
}

// ReturnedFailures finds labelled branches even after a VM diagnostic or a
// host wraps the returned error. A host's Unwrap method can panic; inspecting
// its diagnostic during unwind must preserve the original panic.
func ReturnedFailures(err error) (failures error) {
	defer func() { _ = recover() }()
	switch e := err.(type) {
	case *outcome:
		return errors.Join(ReturnedFailures(e.work), e.cleanup)
	case interface{ Unwrap() []error }:
		for _, child := range e.Unwrap() {
			if secondary := ReturnedFailures(child); secondary != nil {
				failures = errors.Join(failures, secondary)
			}
		}
	case interface{ Unwrap() error }:
		return ReturnedFailures(e.Unwrap())
	}
	return failures
}
