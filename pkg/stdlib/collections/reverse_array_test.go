package collections_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

func TestReverseNativeArrayOwnership(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	element := &scanValue{}
	values := []runtime.Value{element, runtime.None, runtime.NewObject(), element, runtime.Int(42)}
	src := runtime.NewArrayWith(slices.Clone(values)...)
	result, err := collections.Reverse(ctx, src)
	if err != nil {
		t.Fatal(err)
	}

	dst, ok := result.(*runtime.Array)
	if !ok || src == dst {
		t.Fatalf("expected a new native array, got %T", result)
	}

	for i, want := range values {
		got, err := dst.At(ctx, runtime.Int(len(values)-1-i))
		if err != nil || got != want {
			t.Fatalf("element %d lost identity or order, got %v, %v", i, got, err)
		}
	}

	if err := dst.SetAt(ctx, 0, runtime.False); err != nil {
		t.Fatal(err)
	}

	for i, want := range values {
		got, err := src.At(ctx, runtime.Int(i))
		if err != nil || got != want {
			t.Fatalf("source changed at %d, got %v, %v", i, got, err)
		}
	}

	cancel()
	if got, err := collections.Reverse(ctx, src); got != runtime.None || !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled factory returned %v, %v", got, err)
	}

	if element.copies != 0 || element.clones != 0 || element.closes != 0 {
		t.Fatal("borrowed element was copied, cloned or closed")
	}
}
