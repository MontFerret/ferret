package runtime_test

import (
	"context"
	"io"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// gatedSource is a fresh producer for cursors, subscriptions and, through
	// gatedDestination, managed destinations. Its factory and its release can
	// each be held at a barrier, and its counters are independent of every
	// ownership ledger. A factory with fail set returns that error after its
	// barrier; with partial it first releases the output it had opened and
	// returns it beside the error, as the factory contract requires.
	gatedSource struct {
		seen      context.Context
		fail      error
		entered   chan struct{}
		resume    chan struct{}
		releasing chan struct{}
		release   chan struct{}
		starts    atomic.Int32
		releases  atomic.Int32
		partial   bool
	}

	// gatedDestination declares a gatedSource as a managed List destination.
	gatedDestination struct {
		source *gatedSource
	}

	// gatedList is the destination a gatedDestination opens. Its release is the
	// source's.
	gatedList struct {
		*runtime.Array
		resource *gatedResource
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
	return s.iterator(ctx)
}

func (s *gatedSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(s.iterator), nil
}

func (s *gatedSource) Subscribe(ctx context.Context, _ runtime.Subscription) (runtime.Stream, error) {
	resource, err := s.open(ctx)
	if resource == nil {
		return nil, err
	}

	return resource, err
}

func (s *gatedSource) iterator(ctx context.Context) (runtime.Iterator, error) {
	resource, err := s.open(ctx)
	if resource == nil {
		return nil, err
	}

	return resource, err
}

// open returns a nil resource only for a failed factory without partial output.
func (s *gatedSource) open(ctx context.Context) (*gatedResource, error) {
	s.starts.Add(1)
	s.seen = ctx
	if s.entered != nil {
		s.entered <- struct{}{}
	}

	if s.resume != nil {
		<-s.resume
	}

	if s.fail == nil {
		return &gatedResource{source: s}, nil
	}

	if !s.partial {
		return nil, s.fail
	}

	partial := &gatedResource{source: s}
	_ = partial.Close()

	return partial, s.fail
}

func (d gatedDestination) New(ctx context.Context) (runtime.List, error) {
	resource, err := d.source.open(ctx)
	if resource == nil {
		return nil, err
	}

	return &gatedList{Array: runtime.NewArray(0), resource: resource}, err
}

func (d gatedDestination) Destination(context.Context) (runtime.DestinationGrant[runtime.List], error) {
	return runtime.ManagedDestination(d.New), nil
}

func (l *gatedList) Close() error {
	return l.resource.Close()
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
