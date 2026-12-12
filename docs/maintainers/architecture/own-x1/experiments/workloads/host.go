// Package workloads holds the benchmark workloads: FQL programs that run
// unchanged against every Ferret build under comparison, plus the cheap host
// functions they call.
package workloads

import (
	"context"
	"io"
	"sync/atomic"

	"github.com/MontFerret/ferret/v2/pkg/runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/harness"
)

type (
	// Stats counts acquisitions and releases so that a benchmark can report
	// leaks next to its timings.
	Stats struct {
		Opened atomic.Int64
		Closed atomic.Int64
		Extra  atomic.Int64
	}

	// handle is the cheapest possible external resource: closing it flips a
	// flag. Benchmarks therefore measure the runtime's bookkeeping, not the
	// resource.
	handle struct {
		stats *Stats
		leaseSlot
		id     uint64
		closed atomic.Bool
	}

	// token is an opaque host value that is not closable.
	token struct {
		n runtime.Int
	}

	// cursor is an iterable whose iterators must be closed.
	cursor struct {
		stats *Stats
		size  runtime.Int
	}

	cursorIter struct {
		stats  *Stats
		pos    runtime.Int
		size   runtime.Int
		closed bool
	}
)

func (h *handle) Close() error {
	if h.closed.CompareAndSwap(false, true) {
		h.stats.Closed.Add(1)
	} else {
		h.stats.Extra.Add(1)
	}

	return nil
}

func (h *handle) ResourceID() uint64           { return h.id }
func (h *handle) String() string               { return "<handle>" }
func (h *handle) Hash() uint64                 { return h.id }
func (h *handle) Copy() runtime.Value          { return h }
func (h *handle) MarshalJSON() ([]byte, error) { return []byte(`"h"`), nil }

func (t *token) String() string               { return "<token>" }
func (t *token) Hash() uint64                 { return uint64(t.n) }
func (t *token) Copy() runtime.Value          { return t }
func (t *token) MarshalJSON() ([]byte, error) { return []byte(`"t"`), nil }

func (c *cursor) String() string      { return "<cursor>" }
func (c *cursor) Hash() uint64        { return uint64(c.size) }
func (c *cursor) Copy() runtime.Value { return c }

func (c *cursor) Iterate(_ context.Context) (runtime.Iterator, error) {
	c.stats.Opened.Add(1)

	return &cursorIter{stats: c.stats, size: c.size}, nil
}

func (it *cursorIter) Next(_ context.Context) (runtime.Value, runtime.Value, error) {
	if it.pos >= it.size {
		return runtime.None, runtime.None, io.EOF
	}

	it.pos++

	return it.pos, it.pos - 1, nil
}

func (it *cursorIter) Close() error {
	if it.closed {
		it.stats.Extra.Add(1)

		return nil
	}

	it.closed = true
	it.stats.Closed.Add(1)

	return nil
}

// Register installs the host functions the workloads call.
func (s *Stats) Register(fns runtime.FunctionDefs) {
	var ids atomic.Uint64

	fns.A1().
		Add("NOOP", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			return arg, nil
		}).
		Add("TOKEN", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
			return &token{n: runtime.ToIntSafe(ctx, arg)}, nil
		}).
		Add("OPEN", func(ctx context.Context, _ runtime.Value) (runtime.Value, error) {
			s.Opened.Add(1)

			h := &handle{stats: s, id: ids.Add(1)}
			harness.Acquire(ctx, h)

			return h, nil
		}).
		Add("USE", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			h, ok := arg.(*handle)
			if !ok {
				return runtime.None, runtime.Error(runtime.ErrInvalidArgument, "not a handle")
			}

			if h.closed.Load() {
				return runtime.None, runtime.Error(runtime.ErrInvalidOperation, "handle is closed")
			}

			return runtime.Int(h.id & 1), nil
		}).
		Add("RELEASE", func(_ context.Context, arg runtime.Value) (runtime.Value, error) {
			h, ok := arg.(*handle)
			if !ok {
				return runtime.None, runtime.Error(runtime.ErrInvalidArgument, "not a handle")
			}

			if leased, err := h.releaseLease(); leased {
				return runtime.None, err
			}

			return runtime.None, h.Close()
		}).
		Add("CURSOR", func(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
			return &cursor{stats: s, size: runtime.ToIntSafe(ctx, arg)}, nil
		})
}

// Leaked returns the number of resources opened and never closed.
func (s *Stats) Leaked() int64 {
	return s.Opened.Load() - s.Closed.Load()
}
