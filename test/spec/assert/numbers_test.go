package assert_test

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

func TestNumericComparison(t *testing.T) {
	const high = int64(1 << 53)
	for _, tc := range []struct {
		left  any
		right any
		name  string
		equal bool
	}{
		{name: "signed unsigned", left: int8(42), right: uint64(42), equal: true},
		{name: "negative", left: int16(-42), right: int64(-42), equal: true},
		{name: "negative and unsigned", left: int64(-1), right: uint64(math.MaxUint64), equal: false},
		{name: "adjacent above 2^53", left: high, right: high + 1, equal: false},
		{name: "adjacent below -2^53", left: -high, right: -high - 1, equal: false},
		{name: "exact mixed", left: high, right: float64(high), equal: true},
		{name: "adjacent mixed", left: high + 1, right: float64(high), equal: false},
		{name: "fraction", left: int64(-4), right: -4.5, equal: false},
		{name: "exact binary fraction", left: float32(0.5), right: float64(0.5), equal: true},
		{name: "distinct binary fractions", left: float32(0.1), right: float64(0.1), equal: false},
		{name: "minimum signed", left: int64(math.MinInt64), right: float64(-1 << 63), equal: true},
		{name: "maximum signed", left: int64(math.MaxInt64), right: uint64(math.MaxInt64), equal: true},
		{name: "signed overflow", left: int64(math.MaxInt64), right: float64(1 << 63), equal: false},
		{name: "unsigned overflow", left: uint64(math.MaxUint64), right: float64(1 << 64), equal: false},
		{name: "maximum unsigned", left: uint64(math.MaxUint64), right: json.Number("18446744073709551615"), equal: true},
		{name: "nested equal", left: []any{map[string]any{"n": high + 1}}, right: []any{map[string]any{"n": json.Number("9007199254740993")}}, equal: true},
		{name: "nested unequal", left: []any{map[string]any{"n": high + 1}}, right: []any{map[string]any{"n": json.Number("9007199254740992")}}, equal: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, pair := range [][2]any{{tc.left, tc.right}, {tc.right, tc.left}} {
				if err := assert.Equal(pair[0], pair[1]); (err == nil) != tc.equal {
					t.Fatalf("Equal(%T(%v), %T(%v)) = %v; want equal %t", pair[0], pair[0], pair[1], pair[1], err, tc.equal)
				}
			}
		})
	}
}

func TestJSONNumberComparison(t *testing.T) {
	for _, tc := range []struct {
		left, right string
		equal       bool
	}{
		{`{"b":2,"a":[1e0,-0.0]}`, `{"a":[1.00,0],"b":2.0}`, true},
		{`[1,2]`, `[2,1]`, false},
		{`{"a":null}`, `{"b":null}`, false},
		{`"9007199254740993"`, `9007199254740993`, false},
		{`1.0000000000000001`, `1`, false},
		{`1.5e999999999999`, `15e999999999998`, true},
		{`1.5e-999999999999`, `0`, false},
		{`1 2`, `1`, false},
	} {
		if err := assert.EqualJSON(json.RawMessage(tc.left), json.RawMessage(tc.right)); (err == nil) != tc.equal {
			t.Errorf("EqualJSON(%s, %s) = %v; want equal %t", tc.left, tc.right, err, tc.equal)
		}
	}
}

func TestEqualHandlesRecursiveGoCollections(t *testing.T) {
	a, b := map[string]any{"n": int64(9007199254740993)}, map[string]any{"n": uint64(9007199254740993)}
	a["self"], b["self"] = a, b
	if err := assert.Equal(a, b); err != nil {
		t.Fatal(err)
	}
	b["n"] = uint64(9007199254740992)
	if err := assert.Equal(a, b); err == nil {
		t.Fatal("accepted distinct integers in recursive objects")
	}
}
