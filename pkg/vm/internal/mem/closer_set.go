package mem

import (
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

// CloserSet is an ordered, deduplicated collection of io.Closers.
// It is the shared mechanical primitive underlying DeferredClosers and Result.
// Managed acquisitions, legacy numeric IDs and comparable plain closers
// each have distinct keys. Closers without a key are retained individually.
//
// A closer's identity is read once, when it enters a set. Each entry keeps
// its key, so moving closers between sets and draining them never calls back
// into the host value that answers the identity.
type (
	CloserSet struct {
		seen    map[ResourceKey]struct{}
		entries []closerEntry
	}

	closerEntry struct {
		closer io.Closer
		key    ResourceKey
		keyed  bool
	}
)

// Add inserts a closer into the set if it is non-nil and not already present.
func (s *CloserSet) Add(closer io.Closer) bool {
	if closer == nil {
		return false
	}

	key, keyed := ownership.IdentityOf(closer)

	return s.add(closerEntry{closer: closer, key: key, keyed: keyed})
}

// AddResolved inserts a closer under the identity its owner already resolved,
// without reading it again. Teardown uses it for the closers a frame tracked
// by key: the host value's identity accessor is not consulted a second time.
func (s *CloserSet) AddResolved(key ResourceKey, closer io.Closer) bool {
	if closer == nil {
		return false
	}

	return s.add(closerEntry{closer: closer, key: key, keyed: true})
}

func (s *CloserSet) add(entry closerEntry) bool {
	if entry.keyed {
		if s.seen == nil {
			s.seen = make(map[ResourceKey]struct{})
		}

		if _, exists := s.seen[entry.key]; exists {
			return false
		}

		s.seen[entry.key] = struct{}{}
	}

	s.entries = append(s.entries, entry)

	return true
}

// CloseAll attempts every closer once, in insertion order, and resets the
// set. Each obligation is consumed before its callback runs, and a callback
// that returns an error or panics does not stop the remaining attempts: the
// failures are joined in attempt order, a panic as a CleanupPanic.
func (s *CloserSet) CloseAll() error {
	return s.CloseEach(nil)
}

// CloseEach is CloseAll with an observer called after each attempt, outside
// any recovery. The observer sees the closer whose obligation just ended, so
// an owner can collect an outcome the closer carries separately from its
// cleanup result.
func (s *CloserSet) CloseEach(after func(io.Closer)) error {
	var failures []error

	// A callback may add to the set it is being drained from. Index the live
	// slice so such an entry is still attempted.
	for i := 0; i < len(s.entries); i++ {
		closer := s.entries[i].closer
		s.entries[i] = closerEntry{}

		if closeErr := ownership.AttemptRelease(closer.Close); closeErr != nil {
			failures = append(failures, closeErr)
		}

		if after != nil {
			after(closer)
		}
	}

	s.Reset()

	return errors.Join(failures...)
}

// ForEach iterates over closers in insertion order.
func (s *CloserSet) ForEach(fn func(io.Closer)) {
	if fn == nil {
		return
	}

	for _, entry := range s.entries {
		fn(entry.closer)
	}
}

// Merge adds all closers from other into s (deduplicating), then resets other.
func (s *CloserSet) Merge(other *CloserSet) {
	if other == nil {
		return
	}

	s.Absorb(other)
	other.Reset()
}

// Absorb adds all closers of other to s (deduplicating) under the keys other
// holds for them. It leaves other unchanged and reads no identity.
func (s *CloserSet) Absorb(other *CloserSet) {
	if other == nil {
		return
	}

	for _, entry := range other.entries {
		s.add(entry)
	}
}

// Reset clears the set while retaining backing storage for reuse.
func (s *CloserSet) Reset() {
	clear(s.entries)
	s.entries = s.entries[:0]

	if s.seen != nil {
		clear(s.seen)
	}
}

// Len returns the number of closers in the set.
func (s *CloserSet) Len() int {
	return len(s.entries)
}
