package data_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

// readLimitedList fails once its reads are spent, bounding a cycle through it.
type readLimitedList struct {
	*runtime.Array
	failure   error
	remaining int
}

func (l *readLimitedList) At(ctx context.Context, idx runtime.Int) (runtime.Value, error) {
	if l.remaining == 0 {
		return runtime.None, l.failure
	}

	l.remaining--

	return l.Array.At(ctx, idx)
}

func nestedFastObject(depth int) runtime.Value {
	cache := data.NewShapeCache(8, 0)
	value := runtime.Value(runtime.NewInt(1))

	for range depth {
		object := cache.NewFastObject()
		object.SetStringCached("x", value)
		value = object
	}

	return value
}

func TestFastObjectJSONRejectsExcessiveNesting(t *testing.T) {
	const depth = 10_001

	if _, err := ferretencoding.EncodeBytes(t.Context(), json.Default, nestedFastObject(depth)); err == nil {
		t.Fatalf("encoded %d nested objects that standard JSON validation rejects", depth)
	}
}

func TestVMValueJSONStopsCycleThroughHostList(t *testing.T) {
	failure := errors.New("read budget exhausted")
	newList := func(value runtime.Value) *readLimitedList {
		return &readLimitedList{Array: runtime.NewArrayWith(value), failure: failure, remaining: 12_000}
	}

	object := data.NewShapeCache(8, 0).NewFastObject()
	objectList := newList(object)
	object.SetStringCached("items", objectList)

	collector := data.NewAggregateCollector(bytecode.NewAggregatePlan(nil, nil, false))
	collectorList := newList(collector)
	if err := collector.Set(t.Context(), runtime.String("group"), collectorList); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		value runtime.Value
		list  *readLimitedList
		name  string
	}{
		{name: "object", value: object, list: objectList},
		{name: "collector", value: collector, list: collectorList},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The list bounds the cycle before the process stack runs out if
			// the value restarts encoding instead of sharing one operation.
			_, err := ferretencoding.EncodeBytes(t.Context(), json.Default, tc.value)
			if err == nil || errors.Is(err, failure) {
				t.Fatalf("cyclic encode stopped with %v and %d reads left; want a codec error", err, tc.list.remaining)
			}
		})
	}
}

func TestFastObjectJSONKeepsDescendantsPrivate(t *testing.T) {
	child := runtime.NewArrayWith(runtime.Int(1))
	object := data.NewShapeCache(8, 0).NewFastObject()
	object.SetStringCached("x", child)
	sibling := runtime.NewObject()
	root := runtime.NewArrayWith(object, sibling)

	var hooked, adopted []runtime.Value
	enc := json.Default.EncodeWith().PreHook(func(_ context.Context, value runtime.Value) error {
		hooked = append(hooked, value)

		return nil
	}).Encoder()
	ctx := encodingownership.WithValueAdopter(t.Context(), func(value runtime.Value, _ bool) {
		adopted = append(adopted, value)
	})

	out, err := ferretencoding.EncodeBytes(ctx, enc, root)
	if err != nil || string(out) != `[{"x":[1]},{}]` {
		t.Fatalf("encode = %s, %v", out, err)
	}

	if !slices.Equal(hooked, []runtime.Value{root, object, sibling}) {
		t.Fatalf("hooks observed %d values: %v", len(hooked), hooked)
	}

	// Adoption resumes for values after the object.
	if slices.Contains(adopted, runtime.Value(child)) || !slices.Contains(adopted, runtime.Value(object)) || !slices.Contains(adopted, runtime.Value(sibling)) {
		t.Fatalf("adopted %v", adopted)
	}
}

func BenchmarkFastObjectJSON(b *testing.B) {
	for _, depth := range []int{1, 8, 1000} {
		b.Run("depth_"+strconv.Itoa(depth), func(b *testing.B) {
			value := nestedFastObject(depth)
			b.ReportAllocs()

			for b.Loop() {
				if _, err := ferretencoding.EncodeBytes(b.Context(), json.Default, value); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
