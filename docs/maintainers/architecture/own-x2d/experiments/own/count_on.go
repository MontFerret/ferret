//go:build ownx2d_count

package own

import "sync/atomic"

// Counters is research instrumentation, compiled only with the ownx2d_count
// tag: how often ownership code looked an authority up and took the ledger
// lock. Ordinary dispatch must leave all three unchanged.
type Counters struct {
	DirectLookups uint64 // the context was itself an authority
	ValueLookups  uint64 // a Value walk was needed
	Locks         uint64 // ledger lock acquisitions
}

var counters struct {
	direct, value, locks atomic.Uint64
}

func countLookup(walk bool) {
	if walk {
		counters.value.Add(1)
	} else {
		counters.direct.Add(1)
	}
}

func countLock() { counters.locks.Add(1) }

// ReadCounters returns the process-wide counters.
func ReadCounters() Counters {
	return Counters{
		DirectLookups: counters.direct.Load(),
		ValueLookups:  counters.value.Load(),
		Locks:         counters.locks.Load(),
	}
}
