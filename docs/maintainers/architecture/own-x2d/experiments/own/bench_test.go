package own

import (
	"context"
	"testing"
)

// The lifecycle slices below reconcile the fixed-cost figures of the two
// OWN.X2c reports, which timed different amounts of lifecycle work. Each
// benchmark names exactly the work it includes. Run them with -cpu 1,2: the
// two reports also used different GOMAXPROCS settings.

var (
	sinkCtx    context.Context
	sinkResult *Result
	sinkScope  *Scope
)

// BenchmarkExecution measures an execution that acquires nothing.
func BenchmarkExecution(b *testing.B) {
	parent := context.Background()

	b.Run("begin", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sinkCtx, _ = Begin(parent)
		}
	})

	b.Run("begin+seal", func(b *testing.B) {
		// The slice the OWN.X2c compact-context report timed: begin and
		// the sealing handoff, with no result object and no disposal.
		r := new(Result)

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := Begin(parent)
			sinkCtx = ctx

			if err := exec.HandoffInto(r); err != nil {
				b.Fatal(err)
			}

			*r = Result{}
		}
	})

	b.Run("begin+seal+result+close", func(b *testing.B) {
		// The whole lifecycle of an acquisition-free execution, with the
		// result allocated as its own object, as a standalone embedder
		// would hold it.
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := Begin(parent)
			sinkCtx = ctx

			r, err := exec.Handoff()
			if err != nil {
				b.Fatal(err)
			}

			sinkResult = r

			if err := r.Close(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("begin+seal+embedded-result+close", func(b *testing.B) {
		// As the VM integrates it: the result state is embedded by value
		// in the result object the VM allocates anyway.
		r := new(Result)

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := Begin(parent)
			sinkCtx = ctx

			if err := exec.HandoffInto(r); err != nil {
				b.Fatal(err)
			}

			if err := r.Close(); err != nil {
				b.Fatal(err)
			}

			*r = Result{}
		}
	})

	b.Run("begin+abort", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := Begin(parent)
			sinkCtx = ctx

			if err := exec.Abort(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// carrier stands for the state a consumer allocates for a traversal anyway:
// the VM's iterator wrapper is three words of cursor state.
type (
	carrier struct {
		_ [6]uintptr
	}

	scopedCarrier struct {
		_     [6]uintptr
		scope Scope
	}
)

var (
	sinkCarrier       *carrier
	sinkScopedCarrier *scopedCarrier
)

// BenchmarkEmptyScope measures one private lifetime that acquires nothing,
// inside a live execution, in every representation.
func BenchmarkEmptyScope(b *testing.B) {
	ctx, exec := Begin(context.Background())
	defer exec.Abort()

	b.Run("carrier-only", func(b *testing.B) {
		// The control: the consumer's own allocation with no scope.
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sinkCarrier = new(carrier)
		}
	})

	b.Run("S2-embedded", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			c := new(scopedCarrier)
			sinkScopedCarrier = c
			sinkCtx = c.scope.Open(ctx)

			if err := c.scope.End(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("S1-separate", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sctx, scope := OpenScope(ctx)
			sinkCtx, sinkScope = sctx, scope

			if err := scope.End(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("S0-reference-footprint", func(b *testing.B) {
		saved := mode
		mode = ModeS0

		defer func() { mode = saved }()

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sctx, scope := OpenOperationScope(ctx)
			sinkCtx, sinkScope = sctx, scope

			if err := scope.End(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("callback-RunScope", func(b *testing.B) {
		fn := func(c context.Context) error {
			sinkCtx = c

			return nil
		}

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			if err := RunScope(ctx, fn); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("unmanaged-context", func(b *testing.B) {
		plain := context.Background()

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sctx, scope := OpenScope(plain)
			sinkCtx, sinkScope = sctx, scope

			if err := scope.End(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func benchOpen(context.Context) (int, func() error, error) {
	return 1, benchRelease, nil
}

func benchRelease() error { return nil }

// BenchmarkAcquisition measures the first acquisition of an execution and of
// a scope, and the steady cost of each further one.
func BenchmarkAcquisition(b *testing.B) {
	parent := context.Background()

	b.Run("execution-first", func(b *testing.B) {
		// Begin, one published acquisition, handoff, disposal.
		r := new(Result)

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := Begin(parent)

			if _, err := Acquire(ctx, benchOpen); err != nil {
				b.Fatal(err)
			}

			if err := exec.HandoffInto(r); err != nil {
				b.Fatal(err)
			}

			if err := r.Close(); err != nil {
				b.Fatal(err)
			}

			*r = Result{}
		}
	})

	b.Run("execution-128", func(b *testing.B) {
		r := new(Result)

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			ctx, exec := Begin(parent)

			for j := 0; j < 128; j++ {
				if _, err := Acquire(ctx, benchOpen); err != nil {
					b.Fatal(err)
				}
			}

			if err := exec.HandoffInto(r); err != nil {
				b.Fatal(err)
			}

			if err := r.Close(); err != nil {
				b.Fatal(err)
			}

			*r = Result{}
		}
	})

	b.Run("scope-first", func(b *testing.B) {
		// One private lifetime with one acquisition, in an execution that
		// already has its account.
		ctx, exec := Begin(parent)
		defer exec.Abort()

		if _, err := Acquire(ctx, benchOpen); err != nil {
			b.Fatal(err)
		}

		b.ReportAllocs()
		b.ResetTimer()

		for i := 0; i < b.N; i++ {
			c := new(scopedCarrier)
			sctx := c.scope.Open(ctx)

			if _, err := Acquire(sctx, benchOpen); err != nil {
				b.Fatal(err)
			}

			if err := c.scope.End(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("early-release", func(b *testing.B) {
		ctx, exec := Begin(parent)
		defer exec.Abort()

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			_, g, err := AcquireGrant(ctx, benchOpen)
			if err != nil {
				b.Fatal(err)
			}

			if err := g.Release(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
