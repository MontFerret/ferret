package diagnostics

import (
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
)

// The execution owns the trace. The host retains the original errors.
// Unwrap follows the host tree once, including wrappers and repeated causes.
// As and Format expose the execution's view without adding a second branch.
type (
	tracedError struct {
		cause    error
		original *RuntimeError
		view     *RuntimeError
	}

	tracedErrorSet struct {
		*RuntimeErrorSet
		cause    error
		original *RuntimeErrorSet
		views    map[*diagnostics.Diagnostic]*RuntimeError
	}
)

func (e *tracedError) Error() string { return e.cause.Error() }

func (e *tracedError) Unwrap() error { return e.cause }

func (e *tracedError) Format() string { return e.view.Format() }

func (e *tracedError) As(target any) bool {
	switch dst := target.(type) {
	case **RuntimeError:
		*dst = e.view
	case **diagnostics.Diagnostic:
		// A separate native diagnostic can precede the selected VM error.
		first, ok := errors.AsType[*diagnostics.Diagnostic](e.cause)
		if !ok {
			return false
		}

		*dst = first
		if first == e.original.Diagnostic {
			*dst = e.view.Diagnostic
		}
	default:
		return false
	}

	return true
}

// DiagnosticViews exposes the original and its presentation together, even
// when a consumer has already visited the underlying host error.
func (e *tracedError) DiagnosticViews(yield func(*diagnostics.Diagnostic, *diagnostics.Diagnostic) bool) {
	yield(e.original.Diagnostic, e.view.Diagnostic)
}

func (e *tracedErrorSet) Error() string { return e.cause.Error() }

func (e *tracedErrorSet) Unwrap() error { return e.cause }

func (e *tracedErrorSet) As(target any) bool {
	switch dst := target.(type) {
	case **RuntimeErrorSet:
		*dst = e.RuntimeErrorSet
	case **RuntimeError:
		first, ok := errors.AsType[*RuntimeError](e.cause)
		if !ok {
			return false
		}

		*dst = e.member(first)
	case **diagnostics.Diagnostic:
		first, ok := errors.AsType[*diagnostics.Diagnostic](e.cause)
		if !ok {
			return false
		}

		*dst = first
		if view := e.views[first]; view != nil {
			*dst = view.Diagnostic
		}
	default:
		return false
	}

	return true
}

func (e *tracedErrorSet) DiagnosticViews(yield func(*diagnostics.Diagnostic, *diagnostics.Diagnostic) bool) {
	for original, view := range e.views {
		if !yield(original, view.Diagnostic) {
			return
		}
	}
}

func newTracedErrorSet(cause error, set *RuntimeErrorSet, views map[*diagnostics.Diagnostic]*RuntimeError) *tracedErrorSet {
	traced := &tracedErrorSet{
		RuntimeErrorSet: NewRuntimeErrorSet(set.Size()),
		cause:           cause,
		original:        set,
		views:           views,
	}

	for _, item := range set.Errors() {
		traced.Add(traced.member(item))
	}

	return traced
}

func (e *tracedErrorSet) member(item *RuntimeError) *RuntimeError {
	if item != nil {
		if view := e.views[item.Diagnostic]; view != nil {
			return view
		}
	}

	return item
}
