package data

import (
	"errors"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestStreamValueSharesOneLeaseWithItsCursors(t *testing.T) {
	stream := newStreamGroupTestStream(0)
	close(stream.messages)
	value := NewStreamValue(stream).(*StreamValue)
	first := value.Iterate(0)
	second := value.Iterate(runtime.NewDuration(1))

	// Exhaustion marks the public StreamIterator closed, which must not hide
	// the subscription's release from the cursor's own close.
	if err := first.Next(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("first read = %v, want EOF", err)
	}

	for idx, closer := range []io.Closer{first.(io.Closer), value, second.(io.Closer), first.(io.Closer)} {
		if err := closer.Close(); err != nil {
			t.Fatalf("close %d = %v", idx, err)
		}
	}

	if count := stream.closeCount.Load(); count != 1 {
		t.Fatalf("physical closes = %d, want 1", count)
	}
}

func TestStreamLeaseReportsReleaseFailureOnce(t *testing.T) {
	fault := errors.New("release failed")
	stream := &failingStream{err: fault}
	value := NewStreamValue(stream).(*StreamValue)
	cursor := value.Iterate(0).(io.Closer)

	if err := value.Close(); !errors.Is(err, fault) {
		t.Fatalf("first close = %v, want %v", err, fault)
	}

	if err := cursor.Close(); err != nil {
		t.Fatalf("alias close = %v, want nil after the only attempt", err)
	}

	if stream.closes != 1 {
		t.Fatalf("physical closes = %d, want 1", stream.closes)
	}
}
