package invocation

import "log"

// Reporter delivers unassigned cleanup failures synchronously at their source.
// A zero Reporter uses the guarded standard logger.
type Reporter struct {
	sink     func(error)
	fallback func(error)
}

// NewReporter captures the operation's sink independently of request contexts.
func NewReporter(sink func(error)) Reporter {
	return Reporter{sink: sink}
}

// Notify makes at most one fallback attempt, even if the sink recorded the
// diagnostic before panicking. A reporter cannot replace a work panic.
func (r Reporter) Notify(err error) {
	if err == nil || deliver(r.sink, err) {
		return
	}

	fallback := r.fallback
	if fallback == nil {
		fallback = logCleanup
	}

	deliver(fallback, err)
}

func deliver(sink func(error), err error) (ok bool) {
	if sink == nil {
		return false
	}

	defer func() { _ = recover() }()
	sink(err)

	return true
}

func logCleanup(err error) {
	// Host messages, payloads and stacks can contain sensitive data.
	log.Printf("ferret: unassigned cleanup failure (%T)", err)
}
