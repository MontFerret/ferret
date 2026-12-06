package runtime_test

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// countingStream records reads and releases.
	countingStream struct {
		events   chan runtime.Message
		closeErr error
		reads    int
		closes   int
	}

	// legacyObservable subscribes afresh on every call.
	legacyObservable struct {
		closeErr   error
		last       *countingStream
		subscribes int
	}

	// providerObservable declares its stream grant explicitly.
	providerObservable struct {
		grant func(ctx context.Context, s runtime.Subscription) (runtime.StreamGrant, error)
		legacyObservable
	}
)

func newCountingStream(values ...runtime.Value) *countingStream {
	events := make(chan runtime.Message, len(values))
	for _, value := range values {
		events <- runtime.NewValueMessage(value)
	}

	close(events)

	return &countingStream{events: events}
}

func (s *countingStream) Read(context.Context) <-chan runtime.Message {
	s.reads++

	return s.events
}

func (s *countingStream) Close() error {
	s.closes++

	return s.closeErr
}

func (o *legacyObservable) String() string      { return "observable" }
func (o *legacyObservable) Hash() uint64        { return hashLabel("observable") }
func (o *legacyObservable) Copy() runtime.Value { return o }

func (o *legacyObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	o.subscribes++
	o.last = newCountingStream(runtime.Int(o.subscribes))
	o.last.closeErr = o.closeErr

	return o.last, nil
}

func (o *providerObservable) StreamGrant(ctx context.Context, s runtime.Subscription) (runtime.StreamGrant, error) {
	return o.grant(ctx, s)
}
