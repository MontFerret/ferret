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
		reader     context.Context
		callerDone <-chan struct{}
		cancel     context.CancelFunc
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
	done := ctx.Done()
	if !s.initialized && !s.closed {
		// Registering the child can run the caller's AfterFunc hook.
		// Recheck the caller before handing the request to the provider.
		request, cancel := context.WithCancel(ctx)
		if err := ctx.Err(); err != nil {
			cancel()

			return None, None, err
		}

		// One provider read spans all filtered messages. Arm cancellation
		// before entering Read so the guard can stop it even on panic.
		s.reader, s.callerDone, s.cancel = request, done, cancel
		s.start(request)
	}

	// Read can return a ready loan after cancellation. A select with
	// two ready cases could consume the lender's next message.
	if err := ctx.Err(); err != nil {
		return None, None, err
	}

	// Skip the timer for queued messages. The length is only a hint:
	// another reader can drain the queue before the select, so keep
	// cancellation and fall back to the timed receive on a miss.
	if !s.closed && s.timeout > 0 && len(s.channel) > 0 {
		select {
		case <-done:
			return None, None, ctx.Err()
		case message, ok := <-s.channel:
			return s.result(message, ok)
		default:
		}
	}

	return s.receive(ctx, done)
}

// Close ends the local read even after EOF. Only the handle can release
// a fresh subscription, and the lender retains a borrowed one.
func (s *managedStreamIterator) Close() error {
	if s.cancel != nil {
		// The caller's Done can close before its cause reaches the reader.
		// A local cancel in that window would replace it with context.Canceled.
		select {
		case <-s.callerDone:
			<-s.reader.Done()
		default:
			s.cancel()
		}

		s.reader, s.callerDone, s.cancel = nil, nil, nil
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

	return s.result(message, isOpen)
}

func (s *StreamIterator) result(message Message, isOpen bool) (Value, Value, error) {
	if !isOpen {
		s.closed = true

		return None, None, io.EOF
	}

	return message.Value(), None, message.Err()
}
