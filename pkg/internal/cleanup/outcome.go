package cleanup

import (
	"errors"
	"reflect"
)

// outcome labels the cleanup branch of an ordinary error return. If a later
// callback unwinds, its owner can still deliver just the cleanup occurrences.
type outcome struct {
	work      error
	cleanup   error
	closeOwns bool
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

// WithCloseFailures includes lifecycle cleanup that its owner already
// retains for Close. It remains visible on this outcome, and Close can
// still return it if the consumer of this outcome panics.
func WithCloseFailures(work, failures error) error {
	if failures == nil {
		return work
	}

	return &outcome{work: work, cleanup: failures, closeOwns: true}
}

// WithPriorFailures inserts failures that preceded the work's labelled
// cleanup, keeping the work error and its existing wrappers intact.
func WithPriorFailures(work, failures error) error {
	if failures == nil {
		return work
	}
	return mapWork(work, func(work error) error { return WithFailures(work, failures) })
}

// WithWorkCause joins a cause to the work branch before its cleanup failures.
func WithWorkCause(err, cause error) error {
	return mapWork(err, func(work error) error { return errors.Join(work, cause) })
}

func mapWork(err error, apply func(error) error) error {
	if e, ok := err.(*outcome); ok {
		return &outcome{work: mapWork(e.work, apply), cleanup: e.cleanup, closeOwns: e.closeOwns}
	}

	return apply(err)
}

// WorkError returns the error inside the directly enclosing cleanup labels.
// Other wrappers remain intact.
func WorkError(err error) error {
	for {
		e, ok := err.(*outcome)
		if !ok {
			return err
		}
		err = e.work
	}
}

// HasFailures reports whether err carries a labelled cleanup branch.
func HasFailures(err error) bool {
	for err != nil {
		switch e := err.(type) {
		case *outcome:
			return true
		case interface{ Unwrap() []error }:
			for _, child := range e.Unwrap() {
				if HasFailures(child) {
					return true
				}
			}
			return false
		case interface{ Unwrap() error }:
			err = e.Unwrap()
		default:
			return false
		}
	}
	return false
}

// WorkIs matches a sentinel using errors.Is semantics, skipping labelled
// cleanup branches. An error can match through its own Is or work children.
func WorkIs(err, target error) bool {
	if target == nil {
		return err == nil
	}
	return workIs(err, target, reflect.TypeOf(target).Comparable())
}

func workIs(err, target error, targetComparable bool) bool {
	for err != nil {
		if e, ok := err.(*outcome); ok {
			err = e.work
			continue
		}
		if targetComparable && err == target {
			return true
		}
		if e, ok := err.(interface{ Is(error) bool }); ok && e.Is(target) {
			return true
		}
		switch e := err.(type) {
		case interface{ Unwrap() []error }:
			for _, child := range e.Unwrap() {
				if workIs(child, target, targetComparable) {
					return true
				}
			}
			return false
		case interface{ Unwrap() error }:
			err = e.Unwrap()
		default:
			return false
		}
	}
	return false
}

// ReturnedFailures finds labelled branches even after a VM diagnostic or a
// host wraps the returned error. It leaves branches retained by Close with
// their owner. A host's Unwrap method can panic; inspecting
// its diagnostic during unwind must preserve the original panic.
func ReturnedFailures(err error) (failures error) {
	defer func() { _ = recover() }()
	switch e := err.(type) {
	case *outcome:
		prev := ReturnedFailures(e.work)
		if e.closeOwns {
			return prev
		}

		return errors.Join(prev, e.cleanup)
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
