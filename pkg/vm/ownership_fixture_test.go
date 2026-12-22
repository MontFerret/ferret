package vm

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// eofCursorSource yields one distinct closable cursor per traversal and
	// records what the traversal did to it.
	eofCursorSource struct {
		cursor  *eofCursor
		nextErr error
	}

	eofCursor struct {
		nextErr error
		reads   int
		closes  int
	}

	// strictObservable hands out one subscription whose second physical close
	// fails, so a duplicate release is observable through the run or result.
	strictObservable struct {
		stream        *strictStream
		onSubscribe   func()
		subscribeErr  error
		subscriptions int
		grants        atomic.Int32
	}

	strictStream struct {
		events chan runtime.Message
		onRead func(context.Context)
		reads  atomic.Int32
		closes atomic.Int32
	}

	// panicMessage faults inside the reading cursor.
	panicMessage struct{}
)

var errDuplicateStreamClose = errors.New("subscription closed twice")

func (s *eofCursorSource) String() string      { return "eof-source" }
func (s *eofCursorSource) Hash() uint64        { return hashLabel("eof-source") }
func (s *eofCursorSource) Copy() runtime.Value { return s }

func (s *eofCursorSource) Iterate(context.Context) (runtime.Iterator, error) {
	s.cursor = &eofCursor{nextErr: s.nextErr}

	return s.cursor, nil
}

func (c *eofCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	c.reads++

	return runtime.None, runtime.None, c.nextErr
}

func (c *eofCursor) Close() error {
	c.closes++

	return nil
}

func newStrictObservable(messages ...runtime.Message) *strictObservable {
	events := make(chan runtime.Message, len(messages))
	for _, message := range messages {
		events <- message
	}

	close(events)

	return &strictObservable{stream: &strictStream{events: events}}
}

// newOpenStrictObservable keeps the subscription open until onRead closes it.
func newOpenStrictObservable(onRead func(context.Context)) *strictObservable {
	return &strictObservable{stream: &strictStream{events: make(chan runtime.Message), onRead: onRead}}
}

func (o *strictObservable) String() string      { return "strict-observable" }
func (o *strictObservable) Hash() uint64        { return hashLabel("strict-observable") }
func (o *strictObservable) Copy() runtime.Value { return o }

func (o *strictObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	o.subscriptions++
	if o.subscribeErr != nil {
		return nil, o.subscribeErr
	}

	return o.stream, nil
}

func (s *strictStream) Read(ctx context.Context) <-chan runtime.Message {
	s.reads.Add(1)
	if s.onRead != nil {
		s.onRead(ctx)
	}

	return s.events
}

func (s *strictStream) Close() error {
	if s.closes.Add(1) > 1 {
		return errDuplicateStreamClose
	}

	return nil
}

func (s *strictStream) closeCount() int {
	return int(s.closes.Load())
}

func (panicMessage) Value() runtime.Value { return runtime.None }
func (panicMessage) Err() error           { panic(errPanicMessage) }

var errPanicMessage = fmt.Errorf("message read panicked")

func hashLabel(label string) uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(label))

	return hasher.Sum64()
}

// selfIterableSource is a closable producer that hands out itself as the
// cursor. The declared variant lends it through a borrowed grant; the
// undeclared variant exposes only the legacy Iterate.
type selfIterableSource struct {
	onOpen   func(string)
	values   []runtime.Value
	reads    int
	pos      int
	closes   int
	declared bool
}

func (s *selfIterableSource) String() string      { return "self-iterable" }
func (s *selfIterableSource) Hash() uint64        { return hashLabel("self-iterable") }
func (s *selfIterableSource) Copy() runtime.Value { return s }

func (s *selfIterableSource) Iterate(context.Context) (runtime.Iterator, error) {
	if s.onOpen != nil {
		s.onOpen("Iterate")
	}

	s.pos = 0

	return s, nil
}

func (s *selfIterableSource) Next(context.Context) (runtime.Value, runtime.Value, error) {
	s.reads++
	if s.pos >= len(s.values) {
		return runtime.None, runtime.None, io.EOF
	}

	value := s.values[s.pos]
	s.pos++

	return value, runtime.NewInt(s.pos - 1), nil
}

func (s *selfIterableSource) Close() error {
	s.closes++

	return nil
}

// declaredSelfIterableSource adds the borrowed declaration.
type declaredSelfIterableSource struct{ *selfIterableSource }

func (s declaredSelfIterableSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	if s.onOpen != nil {
		s.onOpen("CursorGrant")
	}

	s.pos = 0

	return runtime.BorrowedCursor(s.selfIterableSource), nil
}

// freshEOFSource declares eofCursorSource's per-traversal cursor as a fresh
// grant and counts the factory runs.
type freshEOFSource struct {
	*eofCursorSource
	opens int
}

func (s *freshEOFSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(ctx context.Context) (runtime.Iterator, error) {
		s.opens++

		return s.Iterate(ctx)
	}), nil
}

// panickingObservable faults while subscribing.
type panickingObservable struct{ payload any }

func (o *panickingObservable) String() string      { return "panicking-observable" }
func (o *panickingObservable) Hash() uint64        { return hashLabel("panicking-observable") }
func (o *panickingObservable) Copy() runtime.Value { return o }

func (o *panickingObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	panic(o.payload)
}
