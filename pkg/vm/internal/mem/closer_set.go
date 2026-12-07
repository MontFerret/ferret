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
type CloserSet struct {
	seen    map[ResourceKey]struct{}
	closers []io.Closer
}

// Add inserts a closer into the set if it is non-nil and not already present.
func (s *CloserSet) Add(closer io.Closer) bool {
	if closer == nil {
		return false
	}

	if key, ok := ownership.IdentityOf(closer); ok {
		if s.seen == nil {
			s.seen = make(map[ResourceKey]struct{})
		}

		if _, exists := s.seen[key]; exists {
			return false
		}

		s.seen[key] = struct{}{}
	}

	s.closers = append(s.closers, closer)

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
	for i := 0; i < len(s.closers); i++ {
		closer := s.closers[i]
		s.closers[i] = nil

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

	for _, closer := range s.closers {
		fn(closer)
	}
}

// Merge adds all closers from other into s (deduplicating), then resets other.
func (s *CloserSet) Merge(other *CloserSet) {
	if other == nil {
		return
	}

	for _, closer := range other.closers {
		s.Add(closer)
	}

	other.Reset()
}

// Reset clears the set while retaining backing storage for reuse.
func (s *CloserSet) Reset() {
	clear(s.closers)
	s.closers = s.closers[:0]

	if s.seen != nil {
		clear(s.seen)
	}
}

// Len returns the number of closers in the set.
func (s *CloserSet) Len() int {
	return len(s.closers)
}
