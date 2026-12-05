package data

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestCursorIteratorSettlesGrantOnce(t *testing.T) {
	stream := newStreamGroupTestStream(1)
	stream.messages <- runtime.NewValueMessage(runtime.Int(3))
	close(stream.messages)
	closes := 0
	fresh := &grantedSource{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
			return &countingCloser{Iterator: runtime.NewStreamIterator(stream), closes: &closes}, nil
		}), nil
	}}
	cursor, err := runtime.OpenCursor(t.Context(), fresh)
	if err != nil {
		t.Fatal(err)
	}

	state := NewCursorIterator(cursor)
	if err := state.Next(t.Context()); err != nil || state.Value() != runtime.Int(3) {
		t.Fatalf("read = %v, %v", state.Value(), err)
	}

	if err := state.Next(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("exhaustion = %v", err)
	}

	for range 2 {
		if err := state.Close(); err != nil {
			t.Fatal(err)
		}
	}

	if closes != 1 {
		t.Fatalf("fresh cursor closes = %d", closes)
	}

	borrowedCloses := 0
	borrowed := &grantedSource{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.BorrowedCursor(&countingCloser{Iterator: runtime.NoopIterator, closes: &borrowedCloses}), nil
	}}
	cursor, err = runtime.OpenCursor(t.Context(), borrowed)
	if err != nil {
		t.Fatal(err)
	}

	if err := NewCursorIterator(cursor).Close(); err != nil || borrowedCloses != 0 {
		t.Fatalf("borrowed cursor closes = %d, err = %v", borrowedCloses, err)
	}
}
