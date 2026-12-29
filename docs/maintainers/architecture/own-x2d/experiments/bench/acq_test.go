//go:build ownx2d_managed

package bench

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// The acquisition workloads exist only on managed builds. A resource is the
// cheapest possible one: opening and releasing it move a counter, so the
// timings are the protocol's bookkeeping and not the resource.

type (
	meter struct {
		// open and release are bound once, so that an acquisition costs
		// the benchmark fixture no allocation of its own.
		open     func(context.Context) (int, func() error, error)
		release  func() error
		opened   atomic.Int64
		released atomic.Int64
		live     atomic.Int64
		peak     atomic.Int64
	}

	// sparseCursors is a host collection whose Iterate acquires a cursor on
	// every k-th traversal and lends on the others.
	sparseCursors struct {
		m     *meter
		every int
		calls int
	}

	// sparseDest is a host list whose factory acquires a backing on every
	// k-th construction.
	sparseDest struct {
		*runtime.Array
		m     *meter
		every *int
		calls *int
	}
)

func newMeter() *meter {
	m := &meter{}

	m.release = func() error {
		m.released.Add(1)
		m.live.Add(-1)

		return nil
	}

	m.open = func(context.Context) (int, func() error, error) {
		m.opened.Add(1)

		if live := m.live.Add(1); live > m.peak.Load() {
			m.peak.Store(live)
		}

		return 1, m.release, nil
	}

	return m
}

func due(calls *int, every int) bool {
	*calls++

	return every > 0 && *calls%every == 0
}

func (s *sparseCursors) String() string      { return "sparseCursors" }
func (s *sparseCursors) Hash() uint64        { return 3 }
func (s *sparseCursors) Copy() runtime.Value { return s }

func (s *sparseCursors) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if due(&s.calls, s.every) {
		if _, err := sdk.Acquire(ctx, s.m.open); err != nil {
			return nil, err
		}
	}

	return &oneRow{}, nil
}

type oneRow struct{ done bool }

func (it *oneRow) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if it.done {
		return runtime.None, runtime.None, io.EOF
	}

	it.done = true

	return runtime.NewInt(1), runtime.NewInt(0), nil
}

func (d *sparseDest) New(ctx context.Context) (runtime.List, error) {
	if due(d.calls, *d.every) {
		if _, err := sdk.Acquire(ctx, d.m.open); err != nil {
			return nil, err
		}
	}

	return &sparseDest{Array: runtime.NewArray(8), m: d.m, every: d.every, calls: d.calls}, nil
}

func (d *sparseDest) Copy() runtime.Value { return d }

func (m *meter) register(fns runtime.FunctionDefs) {
	calls := 0

	fns.A1().
		Add("HCUR", func(_ context.Context, every runtime.Value) (runtime.Value, error) {
			return &sparseCursors{m: m, every: intOf(every)}, nil
		}).
		Add("HDESTA", func(_ context.Context, every runtime.Value) (runtime.Value, error) {
			k, n := intOf(every), 0
			d := &sparseDest{Array: runtime.NewArray(4), m: m, every: &k, calls: &n}

			for i := 1; i <= 4; i++ {
				_ = d.Array.Append(context.Background(), runtime.NewInt(i))
			}

			return d, nil
		}).
		Add("ACQ", func(ctx context.Context, every runtime.Value) (runtime.Value, error) {
			if due(&calls, intOf(every)) {
				if _, err := sdk.Acquire(ctx, m.open); err != nil {
					return runtime.None, err
				}
			}

			return runtime.True, nil
		})
}

// BenchmarkAcq runs 128 operations per execution of which 0, 1, 16 or 128
// acquire. Published acquisitions live until the result is closed; private
// ones end with their traversal or their failed construction.
func BenchmarkAcq(b *testing.B) {
	families := []struct{ name, query string }{
		// Published by a native function.
		{"published-native", `LET xs = (FOR i IN 1..128 RETURN ACQ(@every)) RETURN LENGTH(xs)`},
		// Private to a VM traversal.
		{"private-vm-traversal", `LET h = HCUR(@every) LET xs = (FOR i IN 1..128 RETURN (FOR x IN h RETURN x)) RETURN LENGTH(xs)`},
		// Private to a runtime helper traversal.
		{"private-count", `LET h = HCUR(@every) LET xs = (FOR i IN 1..128 RETURN COUNT(h)) RETURN LENGTH(xs)`},
		// Private during construction, published on success.
		{"destination-reverse", `LET d = HDESTA(@every) LET xs = (FOR i IN 1..128 RETURN REVERSE(d)) RETURN LENGTH(xs)`},
	}

	for _, f := range families {
		for _, density := range []int{0, 1, 16, 128} {
			every := 0
			if density > 0 {
				every = 128 / density
			}

			b.Run(fmt.Sprintf("%s/d=%d", f.name, density), func(b *testing.B) {
				m := newMeter()
				w := Workload{Name: f.name, Query: f.query, Params: map[string]runtime.Value{"every": runtime.NewInt(every)}}

				runner, err := RawVM(w, m.register)
				run(b, runner, err)

				b.StopTimer()

				runs := float64(b.N + 1)

				b.ReportMetric(float64(m.opened.Load())/runs, "acquired/op")
				b.ReportMetric(float64(m.peak.Load()), "peak-live")

				if m.live.Load() != 0 {
					b.Fatalf("%d resources still open", m.live.Load())
				}
			})
		}
	}
}
