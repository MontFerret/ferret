package json_test

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	failingReader struct{ failure error }

	// finalChunkReader returns its failure together with the last bytes.
	finalChunkReader struct {
		failure error
		data    string
	}

	// keyedMap supplies an arbitrary key, which native objects cannot hold.
	keyedMap struct {
		*runtime.Object
		key runtime.Value
	}

	// countedLeaf observes each formatting call. Its budget bounds a cycle that
	// would otherwise exhaust the process stack.
	countedLeaf struct {
		runtime.Value
		onCall func(int)
		calls  int
		budget int
	}
)

func (r failingReader) Read([]byte) (int, error) {
	return 0, r.failure
}

func (r *finalChunkReader) Read(p []byte) (int, error) {
	if r.data == "" {
		return 0, io.EOF
	}

	n := copy(p, r.data)
	r.data = r.data[n:]
	if r.data == "" {
		return n, r.failure
	}

	return n, nil
}

func (m *keyedMap) ForEach(ctx context.Context, predicate runtime.KeyReadablePredicate) error {
	_, err := predicate(ctx, runtime.Int(1), m.key)

	return err
}

func (l *countedLeaf) String() string {
	l.calls++
	if l.calls > l.budget {
		panic("leaf budget exhausted")
	}

	if l.onCall != nil {
		l.onCall(l.calls)
	}

	return "leaf"
}
