package runtime_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func benchmarkItems() []runtime.Value {
	items := make([]runtime.Value, 1024)
	for i := range items {
		items[i] = runtime.NewInt(i)
	}

	return items
}

// Resource-free traversal of a native array: the undeclared loan path.
func BenchmarkForEachArray(b *testing.B) {
	ctx := context.Background()
	array := runtime.NewArrayWith(benchmarkItems()...)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := runtime.ForEach(ctx, array, visitAll); err != nil {
			b.Fatal(err)
		}
	}
}

// Declared cursors: a borrowed grant, and a fresh grant settled per traversal
// by a standalone operation or under issued authority.
func BenchmarkForEachCursor(b *testing.B) {
	ctx := context.Background()
	items := benchmarkItems()
	array := runtime.NewArrayWith(items...)
	b.Run("borrowed", func(b *testing.B) {
		source := &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) {
			return runtime.BorrowedCursor(runtime.NewArrayIterator(array)), nil
		}}
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := runtime.ForEach(ctx, source, visitAll); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("fresh/standalone", func(b *testing.B) {
		source := freshSource(func() *countingCursor { return &countingCursor{values: items} })
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := runtime.ForEach(ctx, source, visitAll); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(source.peak), "peak-live")
	})
	b.Run("fresh/scoped", func(b *testing.B) {
		source := freshSource(func() *countingCursor { return &countingCursor{values: items} })
		owner, err := ownership.NewExecution(1)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		_, err = invocation.Invoke(ctx, owner, func(call runtime.CallContext) (runtime.Value, error) {
			for i := 0; i < b.N; i++ {
				if err := runtime.ForEach(call, source, visitAll); err != nil {
					return nil, err
				}
			}

			return runtime.None, nil
		})
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(source.peak), "peak-live")
	})
}

// Conversion over an iterable that is not a List, so it takes the cursor path.
func BenchmarkToListIterable(b *testing.B) {
	ctx := context.Background()
	array := runtime.NewArrayWith(benchmarkItems()...)
	source := &grantSource{grant: func(context.Context) (runtime.CursorGrant, error) {
		return runtime.BorrowedCursor(runtime.NewArrayIterator(array)), nil
	}}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := runtime.ToList(ctx, source); err != nil {
			b.Fatal(err)
		}
	}
}

// Repeated private acquisition and settlement at a fixed peak of one cursor.
func BenchmarkPrivateCursorCycle(b *testing.B) {
	ctx := context.Background()
	source := freshSource(func() *countingCursor { return &countingCursor{} })
	owner, err := ownership.NewExecution(1)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	_, err = invocation.Invoke(ctx, owner, func(call runtime.CallContext) (runtime.Value, error) {
		for i := 0; i < b.N; i++ {
			cursor, err := runtime.OpenCursor(call, source)
			if err != nil {
				return nil, err
			}

			if err := cursor.Close(); err != nil {
				return nil, err
			}
		}

		return runtime.None, nil
	})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(source.peak), "peak-live")
}
