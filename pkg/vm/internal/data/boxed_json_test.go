package data_test

import (
	"context"
	stdjson "encoding/json"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

type (
	// spacedMarshaler has a pointer receiver and returns whitespace, which the
	// standard encoder removes.
	spacedMarshaler struct{ N int }

	// LengthMarshaler reads the VM object that it holds.
	LengthMarshaler struct{ Object *data.FastObject }

	// hiddenValue is never written when its field asks for omitzero.
	hiddenValue struct{ Next any }
)

func (m LengthMarshaler) MarshalJSON() ([]byte, error) {
	length, err := m.Object.Length(context.Background())

	return []byte(length.String()), err
}

func (m LengthMarshaler) IsZero() bool {
	length, _ := m.Object.Length(context.Background())

	return length == 0
}

func (hiddenValue) IsZero() bool { return true }

func (m *spacedMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`{ "n" : "<&>" }`), nil
}

func newBoxedObject(pairs ...any) *data.FastObject {
	object := data.NewShapeCache(8, 0).NewFastObject()
	for i := 0; i < len(pairs); i += 2 {
		object.SetStringCached(pairs[i].(string), pairs[i+1].(runtime.Value))
	}

	return object
}

func boxVariants(value runtime.Value) map[string]runtime.Value {
	return map[string]runtime.Value{
		"direct": runtime.NewBox(value),
		"map":    runtime.NewBox(map[string]any{"x": value}),
		"slice":  runtime.NewBox([]any{value}),
		"values": runtime.NewBox([]runtime.Value{value}),
		"array":  runtime.NewBox([1]runtime.Value{value}),
		"nested": runtime.NewBox(map[string][]runtime.Value{"x": {value}}),
	}
}

func TestBoxedVMValueJSONStopsCycles(t *testing.T) {
	failure := errors.New("read budget exhausted")

	for _, limit := range []int{3, 5, 64, json.DefaultMaxDepth} {
		codec := newLimitedCodec(t, limit)

		object := newBoxedObject()
		for name, box := range boxVariants(object) {
			t.Run("object/"+name, func(t *testing.T) {
				list := &readLimitedList{Array: runtime.NewArrayWith(box), failure: failure, remaining: limit + 1}
				object.SetStringCached("items", list)

				want := json.ErrCyclicValue
				if name == "nested" && limit == 3 {
					// This cycle has four containers, so the limit comes first.
					want = json.ErrMaxDepthExceeded
				}

				if _, err := ferretencoding.EncodeBytes(t.Context(), codec, object); !errors.Is(err, want) || list.remaining == 0 {
					t.Fatalf("limit %d with %d reads left: %v", limit, list.remaining, err)
				}
			})
		}

		collector := data.NewAggregateCollector(bytecode.NewAggregatePlan(nil, nil, false))
		list := &readLimitedList{Array: runtime.NewArrayWith(runtime.NewBox([]any{collector})), failure: failure, remaining: limit + 1}
		if err := collector.Set(t.Context(), runtime.String("group"), list); err != nil {
			t.Fatal(err)
		}

		want := json.ErrCyclicValue
		if limit == 3 {
			want = json.ErrMaxDepthExceeded
		}

		if _, err := ferretencoding.EncodeBytes(t.Context(), codec, collector); !errors.Is(err, want) || list.remaining == 0 {
			t.Fatalf("collector at limit %d with %d reads left: %v", limit, list.remaining, err)
		}
	}
}

func TestBoxedVMValueJSONMatchesStandardEncoding(t *testing.T) {
	inner := newBoxedObject("b", runtime.String("<&>\u2028"), "a", runtime.NewArrayWith(runtime.Int(1), newBoxedObject()))
	collector := data.NewAggregateCollector(bytecode.NewAggregatePlan(nil, nil, false))
	if err := collector.Set(t.Context(), runtime.String("<group>"), inner); err != nil {
		t.Fatal(err)
	}

	variants := boxVariants(inner)
	variants["collector"] = runtime.NewBox([]any{collector, inner, inner})
	variants["containers"] = runtime.NewBox(map[string]any{
		"z": inner, "<": []any{nil, inner, 1, "<"}, "nil map": map[string]any(nil), "nil slice": []any(nil),
		"empty": []any{}, "bytes": []byte("bytes"), "numbers": []int{1}, "raw": stdjson.RawMessage(` [ 1 ] `),
		"nil object": (*data.FastObject)(nil), "typed": []*data.FastObject{inner, nil}, "keys": map[int]runtime.Value{2: inner, 1: runtime.None},
		"marshalers": []any{[]spacedMarshaler{{}}, spacedMarshaler{}, &spacedMarshaler{}, inner},
		"native":     runtime.NewArrayWith(inner),
	})
	variants["untouched"] = runtime.NewBox([]any{
		inner, LengthMarshaler{Object: inner}, &LengthMarshaler{Object: inner},
		struct {
			Object          *data.FastObject
			Omitted         LengthMarshaler `json:",omitzero"`
			Kept            LengthMarshaler `json:",omitzero"`
			LengthMarshaler `json:"tagged"`
			*spacedMarshaler
		}{Object: inner, Omitted: LengthMarshaler{Object: newBoxedObject()}, Kept: LengthMarshaler{Object: inner}, LengthMarshaler: LengthMarshaler{Object: inner}},
	})

	for name, box := range variants {
		t.Run(name, func(t *testing.T) {
			want, err := stdjson.Marshal(box.(runtime.Unwrappable).Unwrap())
			if err != nil {
				t.Fatal(err)
			}

			out, err := ferretencoding.EncodeBytes(t.Context(), json.Default, box)
			if err != nil || string(out) != string(want) {
				t.Fatalf("encode = %s, %v\nwant %s", out, err, want)
			}
		})
	}
}

func TestBoxedVMValueJSONCountsEnclosingNesting(t *testing.T) {
	value := runtime.NewArrayWith(runtime.NewBox(map[string]any{"x": []any{newBoxedObject("y", runtime.EmptyArray())}}))

	for _, limit := range []int{4, 5} {
		codec := newLimitedCodec(t, limit)

		_, err := ferretencoding.EncodeBytes(t.Context(), codec, value)
		if (limit == 5) != (err == nil) || (err != nil && !errors.Is(err, json.ErrMaxDepthExceeded)) {
			t.Fatalf("limit %d returned %v", limit, err)
		}
	}
}

// A value beyond the limit is rejected before it is read, which also requires
// the Go containers around a VM value to count inside it.
func TestBoxedVMValueJSONStopsBeforeReadingBeyondLimit(t *testing.T) {
	list := &readLimitedList{Array: runtime.NewArrayWith(runtime.Int(1)), failure: errors.New("read budget exhausted"), remaining: 1}
	value := runtime.NewBox(map[string]any{"x": []any{newBoxedObject("items", list)}})

	codec := newLimitedCodec(t, 3)
	if _, err := ferretencoding.EncodeBytes(t.Context(), codec, value); !errors.Is(err, json.ErrMaxDepthExceeded) || list.remaining != 1 {
		t.Fatalf("encode beyond the limit returned %v with %d reads left", err, list.remaining)
	}

	out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 4), value)
	if err != nil || string(out) != `{"x":[{"items":[1]}]}` {
		t.Fatalf("encode at the limit = %s, %v", out, err)
	}
}

func TestBoxedJSONStopsGoCycles(t *testing.T) {
	object := newBoxedObject()
	cyclicMap := map[string]any{"object": object}
	cyclicMap["self"] = cyclicMap
	cyclicSlice := []any{object, nil}
	cyclicSlice[1] = cyclicSlice

	for _, box := range []runtime.Value{runtime.NewBox(cyclicMap), runtime.NewBox(cyclicSlice)} {
		if _, err := ferretencoding.EncodeBytes(t.Context(), json.Default, box); !errors.Is(err, json.ErrCyclicValue) {
			t.Fatalf("cyclic Go value returned %v", err)
		}
	}
}

// The standard encoder leaves these values out, so they cannot fail the encode.
func TestBoxedJSONIgnoresOmittedValues(t *testing.T) {
	cyclic := map[string]any{}
	cyclic["self"] = cyclic
	value := []any{newBoxedObject(), struct {
		Hidden hiddenValue `json:",omitzero"`
	}{hiddenValue{Next: cyclic}}}

	out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 2), runtime.NewBox(value))
	if err != nil || string(out) != "[{},{}]" {
		t.Fatalf("encode = %s, %v", out, err)
	}
}
