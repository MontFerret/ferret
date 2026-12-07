package runtime_test

import (
	"context"
	"io"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// gatedSource is a fresh producer for both cursors and subscriptions. Its
	// factory and its release can each be held at a barrier, and its counters
	// are independent of every ownership ledger.
	gatedSource struct {
		seen      context.Context
		entered   chan struct{}
		resume    chan struct{}
		releasing chan struct{}
		release   chan struct{}
		starts    atomic.Int32
		releases  atomic.Int32
	}

	// gatedResource is the cursor or stream a gatedSource opens.
	gatedResource struct {
		source *gatedSource
	}

	// privateHandle is the settlement surface Cursor and OpenedStream share.
	privateHandle interface {
		Publish() error
		Close() error
	}

	// privateOperation opens a gatedSource through one consumer family, taking
	// admission authority from scope and handing ctx to the producer.
	privateOperation struct {
		open func(scope, ctx context.Context, src *gatedSource) (privateHandle, error)
		name string
	}
)

// privateOperations lists the consumer families that share the private
// acquisition machinery. Each must enforce the same admission rules.
var privateOperations = []privateOperation{
	{name: "cursor", open: func(scope, ctx context.Context, src *gatedSource) (privateHandle, error) {
		cursor, err := runtime.OpenScopedCursor(scope, ctx, src)

		return &cursor, err
	}},
	{name: "stream", open: func(scope, ctx context.Context, src *gatedSource) (privateHandle, error) {
		stream, err := runtime.OpenScopedStream(scope, ctx, src, tick)

		return &stream, err
	}},
}

// newBlockedSource holds the factory after it starts and the release after it
// begins until the test closes the matching barrier.
func newBlockedSource() *gatedSource {
	return &gatedSource{
		entered:   make(chan struct{}, 1),
		resume:    make(chan struct{}),
		releasing: make(chan struct{}, 1),
		release:   make(chan struct{}),
	}
}

func (s *gatedSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	return s.open(ctx), nil
}

func (s *gatedSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
		return s.open(ctx), nil
	}), nil
}

func (s *gatedSource) Subscribe(ctx context.Context, _ runtime.Subscription) (runtime.Stream, error) {
	return s.open(ctx), nil
}

func (s *gatedSource) open(ctx context.Context) *gatedResource {
	s.starts.Add(1)
	s.seen = ctx
	if s.entered != nil {
		s.entered <- struct{}{}
	}

	if s.resume != nil {
		<-s.resume
	}

	return &gatedResource{source: s}
}

func (r *gatedResource) Next(context.Context) (runtime.Value, runtime.Value, error) {
	return runtime.None, runtime.None, io.EOF
}

func (r *gatedResource) Read(context.Context) <-chan runtime.Message {
	events := make(chan runtime.Message)
	close(events)

	return events
}

func (r *gatedResource) Close() error {
	s := r.source
	s.releases.Add(1)
	if s.releasing != nil {
		s.releasing <- struct{}{}
	}

	if s.release != nil {
		<-s.release
	}

	return nil
}
