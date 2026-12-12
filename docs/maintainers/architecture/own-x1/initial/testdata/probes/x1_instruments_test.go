package ferret_test

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// Count requests even after the first one. No file descriptors or external I/O.
	x1Handle struct {
		closes   int
		closeErr error
	}

	x1Source struct {
		x1Handle
		opens  int
		cursor x1Cursor
	}

	x1Cursor struct {
		calls    int
		closes   int
		nextErr  error
		closeErr error
	}

	x1Observable struct {
		x1Handle
		subscriptions int
		stream        x1Stream
	}

	x1Stream struct {
		messages chan runtime.Message
		cancel   context.CancelFunc
		readErr  error
		reads    int
		closes   int
	}
)

func (h *x1Handle) String() string      { return "handle" }
func (h *x1Handle) Hash() uint64        { return 1 }
func (h *x1Handle) Copy() runtime.Value { return h }

func (h *x1Handle) Close() error {
	h.closes++

	return h.closeErr
}

func (s *x1Source) Copy() runtime.Value { return s }

func (s *x1Source) Iterate(context.Context) (runtime.Iterator, error) {
	s.opens++

	return &s.cursor, nil
}

func (c *x1Cursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	c.calls++
	if c.calls == 2 && c.nextErr != nil {
		return nil, nil, c.nextErr
	}

	if c.calls > 3 {
		return nil, nil, io.EOF
	}

	return runtime.Int(c.calls), runtime.Int(c.calls - 1), nil
}

func (c *x1Cursor) Close() error {
	c.closes++

	return c.closeErr
}

func (o *x1Observable) Copy() runtime.Value { return o }

func (o *x1Observable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	o.subscriptions++

	return &o.stream, nil
}

func (s *x1Stream) Read(ctx context.Context) <-chan runtime.Message {
	s.reads++
	if s.cancel != nil {
		// Synchronous cancellation before the iterator selects, with no producer goroutine.
		s.cancel()
		s.readErr = ctx.Err()
	}

	return s.messages
}

func (s *x1Stream) Close() error {
	s.closes++

	return nil
}
