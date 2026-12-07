package data

import (
	"sync"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// StreamIterable is the VM-internal iterator factory shared by singular and grouped streams.
	StreamIterable interface {
		runtime.Value
		Iterate(timeout runtime.Duration) IteratorState
	}

	// StreamGroupController exposes completion only to stream-group bytecode.
	StreamGroupController interface {
		runtime.Value
		ArmDone(index runtime.Int) error
	}

	// streamLease is the single release obligation of one subscription. The
	// stream value and every reading cursor the VM derives from it share the
	// lease, so the first authorized close performs the only physical release
	// and later closes through any alias are no-ops.
	streamLease struct {
		stream runtime.Stream
		err    error
		once   sync.Once
	}
)

type StreamValue struct {
	*runtime.Box[runtime.Stream]
	lease streamLease
}

func NewStreamValue(stream runtime.Stream) runtime.Value {
	return &StreamValue{
		Box: &runtime.Box[runtime.Stream]{
			Value: stream,
		},
		lease: streamLease{stream: stream},
	}
}

// Iterate returns a reading cursor that shares the subscription's lease. The
// cursor never manufactures a second obligation for the same stream.
func (v *StreamValue) Iterate(timeout runtime.Duration) IteratorState {
	var iter runtime.Iterator
	if timeout == 0 {
		iter = runtime.NewStreamIterator(v.Value)
	} else {
		iter = runtime.NewStreamIteratorWithTimeout(v.Value, time.Duration(timeout))
	}

	return NewClosableIteratorWithCloser(iter, &v.lease)
}

func (v *StreamValue) Close() error {
	return v.lease.Close()
}

// Close releases the subscription once. Repeated calls return nil so an alias
// that observes an already settled lease reports no second failure.
func (l *streamLease) Close() error {
	released := false
	l.once.Do(func() {
		released = true
		l.err = l.stream.Close()
	})

	if released {
		return l.err
	}

	return nil
}
