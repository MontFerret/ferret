package runtime

import (
	"context"
	"io"
	"time"
)

type StreamIterator struct {
	stream      Stream
	channel     <-chan Message
	timeout     time.Duration
	initialized bool
	closed      bool
	borrowed    bool
	managed     bool
}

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
	var done <-chan struct{}
	if s.managed {
		if err := ctx.Err(); err != nil {
			return None, None, err
		}

		done = ctx.Done()
	}

	if !s.initialized {
		s.channel = s.stream.Read(ctx)
		s.initialized = true
	}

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
