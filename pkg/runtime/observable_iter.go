package runtime

import (
	"context"
	"io"
	"time"
)

type (
	StreamIterator struct {
		stream      Stream
		channel     <-chan Message
		timeout     time.Duration
		initialized bool
		closed      bool
		borrowed    bool
	}

	managedStreamIterator struct {
		cancel context.CancelFunc
		StreamIterator
	}
)

// NewStreamIterator creates an iterator with DefaultStreamTimeout between stream messages.
func NewStreamIterator(stream Stream) Iterator {
	return NewStreamIteratorWithTimeout(stream, DefaultStreamTimeout)
}

// NewStreamIteratorWithTimeout creates an iterator using timeout as an exact Go duration.
func NewStreamIteratorWithTimeout(stream Stream, timeout time.Duration) Iterator {
	return &StreamIterator{
		stream:  stream,
		timeout: timeout,
	}
}

func (s *StreamIterator) Next(ctx context.Context) (value Value, key Value, err error) {
	if !s.initialized {
		s.start(ctx)
	}

	return s.receive(ctx, nil)
}

// Close releases the stream unless the iterator only borrows it from an
// OpenedStream, whose handle owns the single release.
func (s *StreamIterator) Close() error {
	if s.closed {
		return nil
	}

	s.closed = true
	if s.borrowed {
		return nil
	}

	return s.stream.Close()
}

func (s *managedStreamIterator) Next(ctx context.Context) (Value, Value, error) {
	if err := ctx.Err(); err != nil {
		return None, None, err
	}

	if !s.initialized && !s.closed {
		// One provider read spans all filtered messages. Arm cancellation
		// before entering Read so the guard can stop it even on panic.
		request, cancel := context.WithCancel(ctx)
		s.cancel = cancel
		s.start(request)
	}

	return s.receive(ctx, ctx.Done())
}

// Close ends the local read even after EOF. Only the handle can release
// a fresh subscription, and the lender retains a borrowed one.
func (s *managedStreamIterator) Close() error {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}

	return s.StreamIterator.Close()
}

func (s *StreamIterator) start(ctx context.Context) {
	s.channel = s.stream.Read(ctx)
	s.initialized = true
}

func (s *StreamIterator) receive(ctx context.Context, done <-chan struct{}) (Value, Value, error) {
	if s.closed {
		return None, None, io.EOF
	}

	var message Message
	var isOpen bool

	select {
	case <-done:
		return None, None, ctx.Err()
	case message, isOpen = <-s.channel:
	case <-time.After(s.timeout):
		return None, None, ErrTimeout
	}

	if !isOpen {
		s.closed = true

		return None, None, io.EOF
	}

	return message.Value(), None, message.Err()
}
