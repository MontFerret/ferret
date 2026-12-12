package ownx1_test

import (
	"context"
	"io"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	handle struct {
		closes   atomic.Int32
		closeErr error
	}
	iterable struct {
		handle
		cursor cursor
		opens  int
	}
	cursor struct {
		handle
		second error
		reads  int
	}
	observable struct {
		handle
		stream stream
		opens  int
	}
	stream struct {
		handle
		messages chan runtime.Message
		reads    atomic.Int32
	}
)

func (h *handle) String() string      { return "handle" }
func (h *handle) Hash() uint64        { return 1 }
func (h *handle) Copy() runtime.Value { return h }

func (h *handle) Close() error {
	h.closes.Add(1)
	return h.closeErr
}

func (s *iterable) Copy() runtime.Value { return s }

func (s *iterable) Iterate(context.Context) (runtime.Iterator, error) {
	s.opens++
	return &s.cursor, nil
}

func (c *cursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	c.reads++
	if c.reads == 2 && c.second != nil {
		return runtime.None, runtime.None, c.second
	}
	if c.reads > 3 {
		return runtime.None, runtime.None, io.EOF
	}
	return runtime.NewInt(c.reads), runtime.NewInt(c.reads - 1), nil
}

func (o *observable) Copy() runtime.Value { return o }

func (o *observable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	o.opens++
	return &o.stream, nil
}

func (s *stream) Read(context.Context) <-chan runtime.Message {
	s.reads.Add(1)
	return s.messages
}
