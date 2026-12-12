// Package staged_test measures the isolated ownership API without VM dispatch
// or encoding. Copy these files under pkg/ownx1stage to access internal packages.
package staged_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/materialization"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestStagedBudgetAcrossHandoff(t *testing.T) {
	const capacity = 32

	for _, used := range []int{capacity - 1, capacity} {
		t.Run("used"+strconv.Itoa(used), func(t *testing.T) {
			ctx := t.Context()
			owner, err := ownership.NewExecution(capacity)
			if err != nil {
				t.Fatal(err)
			}
			defer owner.Drain()

			var c counts
			for range used {
				if _, err := invocation.Invoke(ctx, owner, c.acquire); err != nil {
					t.Fatal(err)
				}
			}
			if used == capacity {
				if _, err := invocation.Invoke(ctx, owner, c.acquire); !errors.Is(err, runtime.ErrAcquisitionLimit) {
					t.Fatalf("extra execution acquisition returned %v", err)
				}
			}
			if c.opens != used || c.closes != 0 {
				t.Fatalf("before handoff %+v", c)
			}

			result, err := materialization.Detach(runtime.None, owner)
			if err != nil {
				t.Fatal(err)
			}
			defer result.Close()

			// A new attempt issued by the retired execution cannot publish.
			if _, err := invocation.Invoke(ctx, owner, c.acquire); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
				t.Fatalf("retired execution returned %v", err)
			}
			if c.opens != used || c.closes != 0 {
				t.Fatalf("after handoff %+v", c)
			}

			entered := false
			_, err = materialization.Materialize(ctx, result, func(call runtime.CallContext, _ runtime.Value) (*sdk.HostResource[*counterCloser], error) {
				entered = true

				return c.acquire(call)
			})
			if !entered || (used == capacity && !errors.Is(err, runtime.ErrAcquisitionLimit)) || (used < capacity && err != nil) {
				t.Fatalf("materializer entered=%v error=%v", entered, err)
			}
			if c.opens != capacity || c.closes != 0 {
				t.Fatalf("before result close %+v", c)
			}
			if err := result.Close(); err != nil {
				t.Fatal(err)
			}
			if c.closes != capacity {
				t.Fatalf("after result close %+v", c)
			}
			t.Logf("capacity=%d execution=%d conversion=%v factories=%d closes=%d", capacity, used, err, c.opens, c.closes)
		})
	}
}

func BenchmarkStaged(b *testing.B) {
	for _, n := range []int{0, 1, 128} {
		b.Run("N"+strconv.Itoa(n), func(b *testing.B) {
			ctx := b.Context()
			var c counts
			b.ReportAllocs()

			for b.Loop() {
				owner, err := ownership.NewExecution(128)
				if err != nil {
					b.Fatal(err)
				}
				for range n {
					if _, err := invocation.Invoke(ctx, owner, c.acquire); err != nil {
						b.Fatal(err)
					}
				}
				result, err := materialization.Detach(runtime.None, owner)
				if err != nil {
					b.Fatal(err)
				}
				if err := result.Close(); err != nil {
					b.Fatal(err)
				}
			}

			if c.opens != n*b.N || c.closes != c.opens {
				b.Fatalf("runs=%d acquisitions/run=%d total=%+v", b.N, n, c)
			}
		})
	}
}
