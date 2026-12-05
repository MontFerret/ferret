package arrays_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/arrays"
)

func TestSetOperationsVerifyHashCollisions(t *testing.T) {
	ctx := runtime.NewDirectCallContext(context.Background())
	first := distinctCollisionValue{label: "first"}
	second := distinctCollisionValue{label: "second"}

	intersection, err := arrays.Intersection(
		ctx,
		runtime.NewArrayWith(first, first, second),
		runtime.NewArrayWith(second, first),
	)
	if err != nil {
		t.Fatalf("Intersection: %v", err)
	}
	assertListContainsExactly(t, ctx, intersection.(runtime.List), first, second)

	outersection, err := callLegacy("outersection",
		ctx,
		runtime.NewArrayWith(first, first),
		runtime.NewArrayWith(second),
	)
	if err != nil {
		t.Fatalf("Outersection: %v", err)
	}
	assertListContainsExactly(t, ctx, outersection.(runtime.List), first, second)

	minus, err := arrays.Difference(
		ctx,
		runtime.NewArrayWith(first, second, first),
		runtime.NewArrayWith(first),
	)
	if err != nil {
		t.Fatalf("Minus: %v", err)
	}
	assertListContainsExactly(t, ctx, minus.(runtime.List), second)

	remaining, err := arrays.RemoveAny(
		ctx,
		runtime.NewArrayWith(first, second),
		runtime.NewArrayWith(first),
	)
	if err != nil {
		t.Fatalf("RemoveValues: %v", err)
	}
	assertListContainsExactly(t, ctx, remaining.(runtime.List), second)
}

func TestSetOperationsUseNumericEqualityAcrossRepresentations(t *testing.T) {
	ctx := runtime.NewDirectCallContext(context.Background())
	integers := runtime.NewArrayWith(runtime.NewInt(1))
	floats := runtime.NewArrayWith(runtime.NewFloat(1))

	intersection, err := arrays.Intersection(ctx, integers, floats)
	if err != nil {
		t.Fatalf("Intersection: %v", err)
	}
	assertListContainsExactly(t, ctx, intersection.(runtime.List), runtime.NewInt(1))

	outersection, err := callLegacy("outersection", ctx, integers, floats)
	if err != nil {
		t.Fatalf("Outersection: %v", err)
	}
	assertListContainsExactly(t, ctx, outersection.(runtime.List))

	minus, err := arrays.Difference(ctx, integers, floats)
	if err != nil {
		t.Fatalf("Minus: %v", err)
	}
	assertListContainsExactly(t, ctx, minus.(runtime.List))

	remaining, err := arrays.RemoveAny(ctx, integers, floats)
	if err != nil {
		t.Fatalf("RemoveValues: %v", err)
	}
	assertListContainsExactly(t, ctx, remaining.(runtime.List))

	union, err := arrays.Union(ctx, integers, floats)
	if err != nil {
		t.Fatalf("UnionDistinct: %v", err)
	}
	assertListContainsExactly(t, ctx, union.(runtime.List), runtime.NewInt(1))
}

func TestSetOperationsUseStrictDurationEquality(t *testing.T) {
	ctx := runtime.NewDirectCallContext(t.Context())
	duration := runtime.NewDuration(time.Second)
	equivalentDuration := runtime.NewDuration(1000 * time.Millisecond)
	durationString := runtime.NewString("1s")
	durationNumber := runtime.NewInt(1000)

	intersection, err := arrays.Intersection(
		ctx,
		runtime.NewArrayWith(duration, durationString),
		runtime.NewArrayWith(equivalentDuration, durationNumber),
	)
	if err != nil {
		t.Fatalf("Intersection: %v", err)
	}
	assertListContainsExactly(t, ctx, intersection.(runtime.List), duration)

	union, err := arrays.Union(
		ctx,
		runtime.NewArrayWith(durationString, durationNumber),
		runtime.NewArrayWith(duration, equivalentDuration),
	)
	if err != nil {
		t.Fatalf("UnionDistinct: %v", err)
	}
	assertListContainsExactly(t, ctx, union.(runtime.List), durationString, durationNumber, duration)
}

func TestHashSetOperationsPropagateEqualityErrors(t *testing.T) {
	sentinel := errors.New("equality failed")
	value := failingEqualityValue{err: sentinel}
	input := runtime.NewArrayWith(value)

	for _, tc := range []struct {
		run  func(runtime.CallContext) (runtime.Value, error)
		name string
	}{
		{name: "intersection", run: func(ctx runtime.CallContext) (runtime.Value, error) {
			return arrays.Intersection(ctx, input, input)
		}},
		{name: "outersection", run: func(ctx runtime.CallContext) (runtime.Value, error) {
			return callLegacy("outersection", ctx, input, input)
		}},
		{name: "minus", run: func(ctx runtime.CallContext) (runtime.Value, error) {
			return arrays.Difference(ctx, input, input)
		}},
		{name: "remove values", run: func(ctx runtime.CallContext) (runtime.Value, error) {
			return arrays.RemoveAny(ctx, input, input)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.run(runtime.NewDirectCallContext(context.Background()))
			if !errors.Is(err, sentinel) {
				t.Fatalf("expected equality error, got %v", err)
			}
		})
	}
}

func assertListContainsExactly(t *testing.T, ctx context.Context, list runtime.List, expected ...runtime.Value) {
	t.Helper()

	length, err := list.Length(ctx)
	if err != nil {
		t.Fatalf("length: %v", err)
	}
	if int(length) != len(expected) {
		t.Fatalf("expected %d values, got %d", len(expected), length)
	}

	matched := make([]bool, len(expected))
	err = list.ForEach(ctx, func(ctx context.Context, value runtime.Value, _ runtime.Int) (runtime.Boolean, error) {
		for idx, candidate := range expected {
			if matched[idx] {
				continue
			}
			equal, err := runtime.EqualValues(ctx, value, candidate)
			if err != nil {
				return false, err
			}
			if equal {
				matched[idx] = true
				return true, nil
			}
		}

		return false, errors.New("unexpected result value")
	})
	if err != nil {
		t.Fatalf("iterate: %v", err)
	}
}
