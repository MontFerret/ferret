package runtime

import (
	"context"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// StreamProvider is an Observable that declares, before subscribing,
	// whether a wait borrows an existing stream or must open a fresh
	// subscription. An Observable without the declaration subscribes afresh
	// on every wait, so its Subscribe result is the fresh grant.
	StreamProvider interface {
		Observable
		// StreamGrant resolves the producer's declaration without subscribing.
		StreamGrant(ctx context.Context, subscription Subscription) (StreamGrant, error)
	}

	// StreamFactory opens one fresh subscription. The wait takes the release
	// obligation from the stream: its canonical acquisition when it is a
	// ManagedResource, otherwise its Close method.
	StreamFactory func(ctx context.Context) (Stream, error)

	// StreamGrant is a producer declaration: exactly one of a borrowed stream
	// or a fresh-subscription factory. The zero grant is invalid.
	StreamGrant struct {
		borrowed Stream
		open     StreamFactory
	}

	// OpenedStream is a wait's handle on a granted subscription. Every reading
	// cursor derived from it shares the grant: only Close or Publish settle it.
	OpenedStream struct {
		stream  Stream
		private *privateGrant
		managed bool
	}
)

// BorrowedStream declares that stream already exists and stays with its owner.
func BorrowedStream(stream Stream) StreamGrant {
	return StreamGrant{borrowed: stream}
}

// FreshStream declares that the wait must open an independent subscription.
func FreshStream(open StreamFactory) StreamGrant {
	return StreamGrant{open: open}
}

// Borrowed returns the lent stream of a borrowed grant.
func (g StreamGrant) Borrowed() (Stream, bool) {
	return g.borrowed, g.borrowed != nil
}

// OpenStream resolves the producer's grant and, for a fresh subscription,
// acquires it under ctx's authority. See OpenScopedStream.
func OpenStream(ctx context.Context, source Observable, subscription Subscription) (OpenedStream, error) {
	return OpenScopedStream(ctx, ctx, source, subscription)
}

// OpenScopedStream resolves source's grant with ctx and takes admission
// authority from scope, with the same reservation, private ownership,
// invocation binding, cancellation, derived-context and standalone rules as
// OpenScopedCursor. An Observable without a declaration subscribes through a
// fresh grant whose release is the stream's Close.
func OpenScopedStream(scope, ctx context.Context, source Observable, subscription Subscription) (OpenedStream, error) {
	if source == nil {
		return OpenedStream{}, Error(ErrInvalidArgument, "observable is nil")
	}

	_, managed := ownership.StreamAdmissionOf(scope)
	var open StreamFactory
	if provider, ok := source.(StreamProvider); ok {
		grant, err := provider.StreamGrant(ctx, subscription)
		if err != nil {
			return OpenedStream{}, err
		}

		if grant.borrowed != nil {
			if managed && ownership.IsNil(grant.borrowed) {
				return OpenedStream{}, ErrInvalidAcquisition
			}

			return OpenedStream{stream: grant.borrowed, managed: managed}, nil
		}

		open = grant.open
		if open == nil {
			return OpenedStream{}, ErrInvalidAcquisition
		}
	} else {
		open = func(ctx context.Context) (Stream, error) {
			return source.Subscribe(ctx, subscription)
		}
	}

	stream, private, _, err := openPrivate(scope, ctx, true, open, releaseOf[Stream])
	if err != nil {
		return OpenedStream{}, err
	}

	return OpenedStream{stream: stream, private: private, managed: managed}, nil
}

// Stream returns the granted stream.
func (s OpenedStream) Stream() Stream {
	return s.stream
}

// Iterator returns a reading cursor that shares the grant. Closing a managed
// cursor cancels its Read request. The handle keeps the sole release obligation.
// A zero timeout selects DefaultStreamTimeout.
func (s OpenedStream) Iterator(timeout time.Duration) Iterator {
	if timeout == 0 {
		timeout = DefaultStreamTimeout
	}

	if s.managed {
		return &managedStreamIterator{
			StreamIterator: StreamIterator{stream: s.stream, timeout: timeout, borrowed: true},
		}
	}

	return &StreamIterator{stream: s.stream, timeout: timeout, borrowed: true}
}

// Close settles a privately held subscription with exactly one release
// attempt. Borrowed, published and already settled streams return nil.
func (s *OpenedStream) Close() error {
	return s.private.settle()
}

// Publish transfers a privately held subscription to the enclosing owner with
// its existing charge. See Cursor.Publish.
func (s *OpenedStream) Publish() error {
	return s.private.publish()
}
