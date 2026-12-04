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

	// Each parallel worker can hold a reservation and an independent handle.
	owner, err := ownership.NewExecution(max(64, 2*goruntime.GOMAXPROCS(0)))
	if err != nil {
		b.Fatal(err)
	}
	defer func() {
		if err := owner.Drain(); err != nil {
			b.Fatal(err)
		}
	}()

	b.Run("GoContext", func(b *testing.B) {
		ctx := runtime.NewDirectCallContext(parent)
		for b.Loop() {
			if ctx.Value(key{}) != 42 || ctx.Err() != nil || ctx.Done() == nil {
				b.Fatal("lost parent context")
			}
		}
	})
	b.Run("InvokeRevoke", func(b *testing.B) {
		for b.Loop() {
			_, err := invocation.Invoke(parent, owner, func(runtime.CallContext) (runtime.Value, error) { return runtime.True, nil })
			if err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, name := range []string{"AdoptSettle", "RejectInvalid", "ConcurrentReserveAdopt"} {
		b.Run(name, func(b *testing.B) {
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
				}

				return runtime.True, nil
			})
			if err != nil {
				b.Fatal(err)
			}
		})
	}
}
