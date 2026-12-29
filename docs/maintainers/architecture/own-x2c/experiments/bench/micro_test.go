//go:build !ownx2c_patched

package bench

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/own"
)

type (
	valueKey  struct{}
	handleKey struct{}

	// handle stands for the per-execution record a plain context.WithValue
	// design has to allocate next to the context.
	handle struct {
		state uint32
	}
)

var sinkCtx context.Context

//go:noinline
func pass(ctx context.Context) context.Context { return ctx }

func deepen(ctx context.Context, depth int) context.Context {
	for i := 1; i < depth; i++ {
		ctx = context.WithValue(ctx, valueKey{}, i)
	}

	return ctx
}

// BenchmarkMicro prices each mechanism in isolation.
func BenchmarkMicro(b *testing.B) {
	bg := context.Background()

	b.Run("pass-existing-context", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sinkCtx = pass(bg)
		}
	})

	// The fixed cost of one execution that acquires nothing.
	b.Run("execution/begin-seal", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := own.Begin(bg)
			sinkCtx = ctx
			_, _ = exec.HandoffIfUsed()
		}
	})

	b.Run("execution/withvalue-alternative", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sinkCtx = context.WithValue(bg, handleKey{}, &handle{})
		}
	})

	// First acquisition: creates the lazy account and one record.
	b.Run("execution/begin-acquire-drain", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := own.Begin(bg)
			_, _ = own.Acquire(ctx, openRes)
			_ = exec.Abort()
		}
	})

	for _, depth := range []int{1, 6, 16} {
		ctx, exec := own.Begin(bg)
		deep := deepen(ctx, depth)

		b.Run("lookup/depth="+itoa(depth), func(b *testing.B) {
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				if !own.Managed(deep) {
					b.Fatal("unmanaged")
				}
			}
		})

		// Steady state: one acceptance and one early settlement.
		b.Run("acquire-release/depth="+itoa(depth), func(b *testing.B) {
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				_, g, err := own.AcquireGrant(deep, openRes)
				if err != nil {
					b.Fatal(err)
				}

				_ = g.Release()
			}
		})

		_ = exec.Abort()
	}

	b.Run("acquire-release/typed", func(b *testing.B) {
		ctx, exec := own.Begin(bg)
		typed := exec.Typed()

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			_, g, err := own.AcquireTyped(typed, ctx, openRes)
			if err != nil {
				b.Fatal(err)
			}

			_ = g.Release()
		}

		_ = exec.Abort()
	})

	b.Run("refusal/expired", func(b *testing.B) {
		ctx, exec := own.Begin(bg)
		_ = exec.Abort()

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			if _, err := own.Acquire(ctx, openRes); err == nil {
				b.Fatal("admitted")
			}
		}
	})

	b.Run("refusal/unmanaged", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			if _, err := own.Acquire(bg, openRes); err == nil {
				b.Fatal("admitted")
			}
		}
	})

	scoped := func(name string, body func(ctx context.Context)) {
		b.Run(name, func(b *testing.B) {
			ctx, exec := own.Begin(bg)
			// A long-lived publication, so the account already exists.
			_, _ = own.Acquire(ctx, openRes)

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				body(ctx)
			}

			b.StopTimer()
			_ = exec.Abort()
		})
	}

	scoped("scope/b1-derived/empty", func(ctx context.Context) {
		_, h := own.OpenScope(ctx)
		_ = h.End()
	})
	scoped("scope/b1-derived/one", func(ctx context.Context) {
		sctx, h := own.OpenScope(ctx)
		_, _ = own.Acquire(sctx, openRes)
		_ = h.End()
	})
	scoped("scope/b2-marks/empty", func(ctx context.Context) {
		h := own.Enter(ctx).Capture()
		_ = h.End()
	})
	scoped("scope/b2-marks/one", func(ctx context.Context) {
		bracket := own.Enter(ctx)
		_, _ = own.Acquire(ctx, openRes)
		_ = bracket.Capture().End()
	})
	scoped("invocation/c1-derived", func(ctx context.Context) {
		ictx, inv := own.WithInvocation(ctx)
		sinkCtx = ictx
		inv.End()
	})

	b.Run("invocation/c2-arena", func(b *testing.B) {
		ctx, exec := own.Begin(bg)
		arena := own.NewArena(ctx)

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			if i%4096 == 0 {
				arena = own.NewArena(ctx) // an arena lives for one execution
			}

			ictx, inv := arena.Next(ctx)
			sinkCtx = ictx
			inv.End()
		}

		_ = exec.Abort()
	})
}

func itoa(n int) string {
	if n >= 10 {
		return string(rune('0'+n/10)) + string(rune('0'+n%10))
	}

	return string(rune('0' + n))
}
