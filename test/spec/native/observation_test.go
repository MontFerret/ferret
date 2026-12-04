package native

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestNativeObservation(t *testing.T) {
	ctx := t.Context()
	data := runtime.Binary{0, 255}
	zone := time.FixedZone("test zone", 5*3600+30*60)
	stamp := time.Date(2024, 2, 29, 23, 59, 58, 123456789, zone)
	array := runtime.NewArrayWith(runtime.Int(9007199254740993), runtime.Float(1), data, runtime.None)
	object := runtime.NewObjectWith(map[string]runtime.Value{
		"items": array, "date": runtime.NewDateTime(stamp), "span": runtime.Duration(-17),
		"ok": runtime.Boolean(true), "empty": runtime.String(""),
	})
	observed, err := Capture(ctx, object)
	if err != nil {
		t.Fatal(err)
	}

	data[1] = 0
	if err := array.Append(ctx, runtime.Int(7)); err != nil {
		t.Fatal(err)
	}
	object.SetString("added", runtime.None)

	// Check the captured representation directly so Match cannot hide a capture error.
	want := map[string]any{
		"items": []any{int64(9007199254740993), float64(1), []byte{0, 255}, nil},
		"date":  dateTime{instant: time.Date(2024, 2, 29, 18, 29, 58, 123456789, time.UTC), location: "test zone", zone: "test zone", offset: 19800},
		"span":  -17 * time.Nanosecond, "ok": true, "empty": "",
	}
	if !reflect.DeepEqual(observed.value, want) {
		t.Fatalf("observed %#v, want %#v", observed.value, want)
	}

	want["date"] = stamp
	if err := observed.Match(want); err != nil {
		t.Fatal(err)
	}

	want["date"] = stamp.In(time.FixedZone("other zone", 19800))
	if err := observed.Match(want); err == nil || !strings.Contains(err.Error(), `$["date"]`) {
		t.Fatalf("DateTime location mismatch = %v", err)
	}

	changed, err := Capture(ctx, object)
	if err != nil {
		t.Fatal(err)
	}

	if err := observed.Compare(changed); err == nil || !strings.Contains(err.Error(), `$["added"]`) {
		t.Fatalf("Compare changed object = %v", err)
	}

	if err := observed.Compare(observed); err != nil {
		t.Fatal(err)
	}
}

func TestNativeObservationFloatBits(t *testing.T) {
	for _, bits := range []uint64{0x8000000000000000, 0x7ff8000000000001} {
		value := math.Float64frombits(bits)
		observed, err := Capture(t.Context(), runtime.Float(value))
		if err != nil {
			t.Fatal(err)
		}

		if got := math.Float64bits(observed.value.(float64)); got != bits {
			t.Fatalf("got float bits %x, want %x", got, bits)
		}

		if err := observed.Match(value); err != nil {
			t.Fatal(err)
		}

		if err := observed.Match(math.Float64frombits(bits &^ 0x8000000000000001)); err == nil {
			t.Fatalf("changed bits accepted for %x", bits)
		}
	}
}

func TestNativeObservationBounds(t *testing.T) {
	ctx := t.Context()
	var nested runtime.Value = runtime.None
	for range 32 {
		nested = runtime.NewArrayWith(nested)
	}

	large := make([]runtime.Value, 4095)
	for i := range large {
		large[i] = runtime.None
	}

	shared := runtime.NewArrayWith(runtime.Int(1))
	for name, value := range map[string]runtime.Value{
		"depth": nested, "nodes": runtime.NewArrayOf(large),
		"bytes":  runtime.NewObjectWith(map[string]runtime.Value{"text": runtime.String(strings.Repeat("x", 1<<20-4))}),
		"shared": runtime.NewArrayWith(shared, shared),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Capture(ctx, value); err != nil {
				t.Fatal(err)
			}
		})
	}

	cycle := runtime.NewObject()
	cycle.SetString("loop", runtime.NewArrayWith(cycle))
	reserved := runtime.NewObjectOf(1024)
	reserved.SetString("one", runtime.Int(1))
	for _, tc := range []struct {
		value runtime.Value
		name  string
		want  string
	}{
		{runtime.NewArrayWith(nested), "depth_exceeded", "exceeds depth limit 32"},
		{runtime.NewArrayOf(append(large, runtime.None)), "nodes_exceeded", "exceeds value limit 4096"},
		{runtime.NewObjectWith(map[string]runtime.Value{"text": runtime.Binary(make([]byte, 1<<20-3))}), "bytes_exceeded", `$["text"]: exceeds data limit 1048576 bytes`},
		{cycle, "cycle", `$["loop"][0]: cyclic native Object`},
		{reserved, "large_reserved_backing", `$: Object backing exceeds native inspection bounds`},
		{runtime.NewArrayWith(nil), "nil", `$[0]: unsupported native value <nil>`},
		{(*runtime.Array)(nil), "nil_array", `unsupported native value *runtime.Array`},
		{runtime.NewRange(1, 2), "range", `unsupported native value *runtime.Range`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observed, err := Capture(ctx, tc.value)
			if observed.valid || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("valid %t, error %v, want %q", observed.valid, err, tc.want)
			}
		})
	}
}
