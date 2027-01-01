package sdk

import (
	"testing"

	goruntime "runtime"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type benchmarkCloser struct{}

var benchmarkValue runtime.Value

func (*benchmarkCloser) Close() error { return nil }

func BenchmarkManagedAcquisition(b *testing.B) {
	b.ReportAllocs()

	for _, variant := range []string{"Native", "Host", "ManagedHost"} {
		b.Run(variant, func(b *testing.B) {
			benchmarkAdmission(b, variant)
		})
	}

	b.Run("HostValueConstruction", func(b *testing.B) {
		target := new(benchmarkCloser)
		for b.Loop() {
			benchmarkValue = NewHostValue(target)
		}
	})
	b.Run("HostResourceConstruction", func(b *testing.B) {
		target := new(benchmarkCloser)
		handle := runtime.NewAcquisition(target.Close)
		for b.Loop() {
			benchmarkValue = newHostResource(target, *handle)
		}
	})
	b.Run("HostValueCopy", func(b *testing.B) {
		value := NewHostValue(new(benchmarkCloser))
		for b.Loop() {
			benchmarkValue = value.Copy()
		}
	})
	b.Run("HostResourceCopy", func(b *testing.B) {
		target := new(benchmarkCloser)
		value := newHostResource(target, *runtime.NewAcquisition(target.Close))
		for b.Loop() {
			benchmarkValue = value.Copy()
		}
	})
	b.Run("RejectedOwned", func(b *testing.B) {
		owner := newBenchmarkOwner(b, 2)
		h := runtime.NewAcquisition(benchmarkRelease)
		factory := func() (*runtime.Acquisition, error) { return h, nil }

		_, err := invocation.Invoke(b.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
			if _, err := AcquireManaged(ctx, factory); err != nil {
				b.Fatal(err)
			}

			for b.Loop() {
				if _, err := AcquireManaged(ctx, factory); err != runtime.ErrAcquisitionOwned {
					b.Fatal(err)
				}
			}

			return runtime.None, nil
		})
		if err != nil {
			b.Fatal(err)
		}
	})
	b.Run("AcquireSettle", func(b *testing.B) {
		benchmarkAcquireSettle(b, false)
	})
	b.Run("ConcurrentAcquireSettle", func(b *testing.B) {
		benchmarkAcquireSettle(b, true)
	})
}

// Benchmark admission with a bounded set of handles. Settle outside the
// timed region and preserve the same owner and reusable ledger between batches.
func benchmarkAdmission(b *testing.B, variant string) {
	const batchSize = 64
	b.StopTimer()
	owner := newBenchmarkOwner(b, batchSize)
	var handles [batchSize]*runtime.Acquisition

	_, err := invocation.Invoke(b.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
		for completed := 0; completed < b.N; {
			batch := handles[:min(batchSize, b.N-completed)]

			b.StartTimer()

			for i := range batch {
				switch variant {
				case "Native":
					h, err := AcquireManaged(ctx, benchmarkNativeFactory)
					if err != nil {
						b.Fatal(err)
					}

					batch[i] = h
				case "Host":
					wrapped, err := AcquireHost(ctx, benchmarkHostFactory)
					if err != nil {
						b.Fatal(err)
					}

					batch[i] = wrapped.Acquisition()
				case "ManagedHost":
					wrapped, err := AcquireHost(ctx, benchmarkNativeFactory)
					if err != nil {
						b.Fatal(err)
					}

					batch[i] = wrapped.Acquisition()
				}
			}

			b.StopTimer()

			for _, h := range batch {
				if err := owner.Settle(h); err != nil {
					b.Fatal(err)
				}
			}

			clear(batch)
			completed += len(batch)
		}

		return runtime.None, nil
	})
	if err != nil {
		b.Fatal(err)
	}
}

func benchmarkAcquireSettle(b *testing.B, parallel bool) {
	owner := newBenchmarkOwner(b, goruntime.GOMAXPROCS(0))
	_, err := invocation.Invoke(b.Context(), owner, func(ctx runtime.CallContext) (runtime.Value, error) {
		one := func() error {
			value, err := AcquireManaged(ctx, benchmarkNativeFactory)
			if err != nil {
				return err
			}

			return owner.Settle(value)
		}

		if parallel {
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if err := one(); err != nil {
						b.Error(err)

						return
					}
				}
			})
			b.StopTimer()
		} else {
			for b.Loop() {
				if err := one(); err != nil {
					b.Fatal(err)
				}
			}
		}

		return runtime.None, nil
	})
	if err != nil {
		b.Fatal(err)
	}
}

func newBenchmarkOwner(b *testing.B, capacity int) ownership.Owner {
	b.Helper()

	owner, err := ownership.NewExecution(capacity)
	if err != nil {
		b.Fatal(err)
	}

	b.Cleanup(func() {
		if err := owner.Drain(); err != nil {
			b.Error(err)
		}
	})

	return owner
}

func benchmarkRelease() error { return nil }

func benchmarkNativeFactory() (*runtime.Acquisition, error) {
	return runtime.NewAcquisition(benchmarkRelease), nil
}

func benchmarkHostFactory() (*benchmarkCloser, error) {
	return new(benchmarkCloser), nil
}
