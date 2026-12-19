package invocation

import "log"

// Reporter delivers unassigned cleanup faults synchronously. A missing or
// panicking sink gets one guarded fallback attempt.
type Reporter func(error)

// Notify cannot replace a work panic, even if both sinks panic.
func (r Reporter) Notify(err error) {
	r.notify(err, func(err error) {
		// Host messages, payloads and stacks can contain sensitive data.
		log.Printf("ferret: unassigned cleanup failure (%T)", err)
	})
}

func (r Reporter) notify(err error, fallback Reporter) {
	if err != nil && !r.deliver(err) {
		fallback.deliver(err)
	}
}

func (r Reporter) deliver(err error) (ok bool) {
	if r == nil {
		return false
	}

	defer func() { _ = recover() }()
	r(err)

	return true
}
