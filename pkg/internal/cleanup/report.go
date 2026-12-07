// Package cleanup delivers secondary cleanup failures that have no error
// return: a failure met while a primary panic unwinds, or one raised by a
// disposal boundary that returns nothing. It transports diagnostics only and
// carries no acquisition authority.
package cleanup

import (
	"log"
	"sync/atomic"
)

// fallback is the diagnostic sink of last resort. It is independent of any
// application logger, so disabling engine logging does not silence it.
var fallback atomic.Pointer[func(error)]

// Report delivers err to reporter once. A nil err is not a failure and calls
// nothing. A nil reporter selects the standard Go logger. A reporter that
// panics cannot change the caller's control flow: its panic is dropped and
// the original err goes to the fallback instead.
func Report(reporter func(error), err error) {
	if err == nil {
		return
	}

	if reporter == nil {
		reportFallback(err)

		return
	}

	delivered := false

	defer func() {
		if delivered {
			return
		}

		// The reporter panicked or exited its goroutine. Swallow a panic so
		// the boundary keeps its own outcome, and keep the diagnostic.
		_ = recover()

		reportFallback(err)
	}()

	reporter(err)
	delivered = true
}

// SetFallback replaces the fallback sink and returns a function restoring the
// previous one. It exists for tests that must observe the fallback; a nil sink
// restores the standard Go logger.
func SetFallback(sink func(error)) (restore func()) {
	var next *func(error)
	if sink != nil {
		next = &sink
	}

	previous := fallback.Swap(next)

	return func() { fallback.Store(previous) }
}

func reportFallback(err error) {
	if sink := fallback.Load(); sink != nil {
		// A test sink that panics must not disturb the boundary either.
		defer func() { _ = recover() }()

		(*sink)(err)

		return
	}

	log.Printf("ferret: cleanup failure: %v", err)
}
