package assert

import (
	"encoding/json"
	"math/big"
	"reflect"
	"strings"
)

func isNumber(v any) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, json.Number:
		return true
	default:
		return false
	}
}

func numbersEqual(a, b any) bool {
	_, aJSON := a.(json.Number)
	_, bJSON := b.(json.Number)
	if aJSON || bJSON {
		// Compare the decimal values that these operands represent on the wire.
		ad, ae, okA := decimalNumber(a)
		bd, be, okB := decimalNumber(b)
		return okA && okB && ad == bd && ae.Cmp(be) == 0
	}

	av, bv := reflect.ValueOf(a), reflect.ValueOf(b)
	if av.CanFloat() && bv.CanFloat() {
		return av.Float() == bv.Float()
	}
	ar, br := exactNumber(av), exactNumber(bv)
	return ar != nil && br != nil && ar.Cmp(br) == 0
}

func exactNumber(v reflect.Value) *big.Rat {
	switch {
	case v.CanInt():
		return new(big.Rat).SetInt64(v.Int())
	case v.CanUint():
		return new(big.Rat).SetUint64(v.Uint())
	default:
		return new(big.Rat).SetFloat64(v.Float())
	}
}

// decimalNumber returns signed significant digits and their power of ten.
// Keeping the exponent separate also handles large exponents without expanding them.
func decimalNumber(value any) (string, *big.Int, bool) {
	if n, ok := value.(json.Number); ok && n == "" {
		return "", nil, false
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", nil, false
	}
	mantissa, exponent, _ := strings.Cut(strings.ToLower(string(data)), "e")
	power := new(big.Int)
	if exponent != "" {
		power.SetString(exponent, 10) // json.Marshal validated the number.
	}

	negative := strings.HasPrefix(mantissa, "-")
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(mantissa, "-"), ".")
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return "0", new(big.Int), true
	}
	significant := strings.TrimRight(digits, "0")
	power.Add(power, big.NewInt(int64(len(digits)-len(significant)-len(fraction))))
	if negative {
		significant = "-" + significant
	}
	return significant, power, true
}
