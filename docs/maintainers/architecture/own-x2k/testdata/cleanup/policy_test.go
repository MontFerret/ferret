// Package cleanup compares proposed error routes. Only the test host uses
// these policies. Nothing is installed in the VM or the runtime.
package cleanup

import "errors"

type (
	policy string

	route struct {
		policy   policy
		report   func(error)
		fallback func(error)
		pending  []error
	}
)

const (
	promote policy = "promote"
	delay   policy = "delay"
	join    policy = "join"
	split   policy = "split"
)

// private receives an otherwise unassigned fault before the host returns.
// A public operation with a promised release error bypasses this decision.
func (r *route) private(work, fault error) error {
	if fault == nil {
		return work
	}

	switch r.policy {
	case promote:
		return errors.Join(work, fault)
	case delay:
		r.pending = append(r.pending, fault)
	case join, split:
		r.notify(fault)
	default:
		panic("unknown policy")
	}

	return work
}

// failure runs after the last possible FQL recovery. A run that failed
// cannot hand its pending faults to a result.
func (r *route) failure(work error, drain ...error) error {
	if r.policy == join {
		return joinOccurrences(append([]error{work}, drain...)...)
	}

	if r.policy == split {
		for _, err := range drain {
			r.notify(err)
		}

		return work
	}

	return errors.Join(work, r.close(drain...))
}

// close combines previously incurred faults with the actual disposal.
// Published duties always have an assigned return channel on success.
func (r *route) close(disposal ...error) error {
	pending := r.pending
	r.pending = nil

	faults := append(pending, disposal...)
	if r.policy == join {
		return joinOccurrences(faults...)
	}

	return errors.Join(faults...)
}

func (r *route) propagate(payload any, drain ...error) {
	if r.policy == join {
		r.notify(joinOccurrences(drain...))

		panic(payload)
	}

	for _, err := range r.pending {
		r.notify(err)
	}

	r.pending = nil

	for _, err := range drain {
		r.notify(err)
	}

	panic(payload)
}

// joinOccurrences preserves a sole error as supplied, including aggregates.
func joinOccurrences(faults ...error) error {
	var first error

	for _, fault := range faults {
		if fault == nil {
			continue
		}

		if first != nil {
			return errors.Join(faults...)
		}

		first = fault
	}

	return first
}

func (r *route) notify(err error) {
	if err == nil {
		return
	}

	if r.report == nil {
		r.log(err)

		return
	}

	defer func() {
		if recover() != nil {
			r.log(err)
		}
	}()

	r.report(err)
}

// A failed last resort must not interrupt another release or the primary panic.
func (r *route) log(err error) {
	defer func() { _ = recover() }()

	r.fallback(err)
}
