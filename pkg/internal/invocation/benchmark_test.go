package invocation_test

import (
	"context"
	"errors"
	goruntime "runtime"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func BenchmarkCallContext(b *testing.B) {
	type key struct{}
	parent, cancel := context.WithCancel(context.WithValue(context.Background(), key{}, 42))
	defer cancel()

	b.Run("GoContext", func(b *testing.B) {
		ctx := runtime.NewDirectCallContext(parent)
		for b.Loop() {
			if ctx.Value(key{}) != 42 || ctx.Err() != nil || ctx.Done() == nil {
				b.Fatal("lost parent context")
			}
		}
	})
	b.Run("InvokeRevoke", func(b *testing.B) {
		owner := benchmarkExecution(b, 1)
		for b.Loop() {
			_, err := invocation.Invoke(parent, owner, func(runtime.CallContext) (runtime.Value, error) { return runtime.True, nil })
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, name := range []string{"AdoptSettle", "RejectInvalid", "ConcurrentReserveAdopt"} {
		b.Run(name, func(b *testing.B) {
			// RunParallel starts one worker per active P. Each may hold
			// both an unused reservation and an independent acquisition.
			owner := benchmarkExecution(b, 2*goruntime.GOMAXPROCS(0))
			_, err := invocation.Invoke(parent, owner, func(ctx runtime.CallContext) (runtime.Value, error) {
				switch name {
				case "AdoptSettle":
					for b.Loop() {
						handle := runtime.NewAcquisition(func() error { return nil })
						if err := ctx.Adopt(handle); err != nil {
							b.Fatal(err)
						}
						if err := owner.Settle(handle); err != nil {
							b.Fatal(err)
						}
					}
				case "RejectInvalid":
					for b.Loop() {
						if !errors.Is(ctx.Adopt(nil), runtime.ErrInvalidAcquisition) {
							b.Fatal("invalid acquisition accepted")
						}
					}
				case "ConcurrentReserveAdopt":
					b.ResetTimer()
					b.RunParallel(func(pb *testing.PB) {
						for pb.Next() {
							ticket, err := invocation.Reserve(ctx)
							if err != nil {
								b.Error(err)
								return
							}
							handle := runtime.NewAcquisition(func() error { return nil })
							if err := ctx.Adopt(handle); err != nil {
								b.Error(err)
								return
							}
							if err := ticket.Cancel(); err != nil {
								b.Error(err)
								return
							}
							if err := owner.Settle(handle); err != nil {
								b.Error(err)
								return
							}
						}
					})
					b.StopTimer()
				}

				return runtime.True, nil
			})
			if err != nil {
				b.Fatal(err)
			}
		})
	}
}

func benchmarkExecution(b *testing.B, capacity int) ownership.Owner {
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
