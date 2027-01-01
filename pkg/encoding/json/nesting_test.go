package json_test

import (
	stdjson "encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestJSONCodecNestingMatchesStandardValidation(t *testing.T) {
	for _, depth := range []int{10_000, 10_001} {
		document := strings.Repeat("[", depth) + "1" + strings.Repeat("]", depth)
		valid := stdjson.Valid([]byte(document))

		t.Run("decode_"+strconv.Itoa(depth), func(t *testing.T) {
			_, err := ferretencoding.DecodeBytes(t.Context(), json.Default, []byte(document))
			if (err == nil) != valid {
				t.Fatalf("standard validation = %t, decode error = %v", valid, err)
			}
		})

		t.Run("encode_"+strconv.Itoa(depth), func(t *testing.T) {
			_, err := ferretencoding.EncodeBytes(t.Context(), json.Default, nestedArray(depth))
			if (err == nil) != valid {
				t.Fatalf("standard validation = %t, encode error = %v", valid, err)
			}
		})
	}
}

func TestJSONCodecStopsCyclicValues(t *testing.T) {
	array := runtime.NewArray(1)
	if err := array.Append(t.Context(), array); err != nil {
		t.Fatal(err)
	}

	object := runtime.NewObject()
	object.SetString("x", object)

	for _, tc := range []struct {
		value runtime.Value
		name  string
	}{
		{name: "array", value: array},
		{name: "object", value: object},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The writer's failure bounds the traversal so that a missing guard
			// fails this test instead of exhausting the process stack.
			writeErr := errors.New("write budget exhausted")
			writer := &stringChunkWriter{failAt: 50_000, failure: writeErr}

			err := json.Default.Encode(t.Context(), writer, tc.value)
			if err == nil || errors.Is(err, writeErr) {
				t.Fatalf("cyclic encode stopped after %d writes with %v; want a codec error", len(writer.sizes), err)
			}
		})
	}
}

// BenchmarkJSONContainers measures per-container cost, which flat workloads
// with a single container hide.
func BenchmarkJSONContainers(b *testing.B) {
	arrays, objects := make([]runtime.Value, 1024), make([]runtime.Value, 1024)
	for i := range arrays {
		arrays[i] = runtime.NewArrayWith(runtime.Int(i))
		objects[i] = runtime.NewObjectWith(map[string]runtime.Value{"id": runtime.Int(i)})
	}

	for _, tc := range []struct {
		value runtime.Value
		name  string
	}{
		{name: "arrays_1024", value: runtime.NewArrayOf(arrays)},
		{name: "objects_1024", value: runtime.NewArrayOf(objects)},
	} {
		data, err := ferretencoding.EncodeBytes(b.Context(), json.Default, tc.value)
		if err != nil {
			b.Fatal(err)
		}

		b.Run(tc.name+"/encode", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))

			for b.Loop() {
				if _, err := ferretencoding.EncodeBytes(b.Context(), json.Default, tc.value); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(tc.name+"/decode", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))

			for b.Loop() {
				if _, err := ferretencoding.DecodeBytes(b.Context(), json.Default, data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
