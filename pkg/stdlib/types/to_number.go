package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// to_number takes an input value of any type and convert it into a number value.
// Numbers keep their original type and value. Other values follow the to_float conversion rules.
// false is converted to 0 and true to 1.
// DateTime values are converted to Unix timestamps in seconds; a zero DateTime is converted to 0.
// Strings must contain a valid floating-point representation; invalid strings return a conversion error.
// Arrays are converted by summing the members that convert successfully. An empty array produces 0.
// None, objects, HTML nodes, and other unsupported values return a conversion error.
// @param value {Any} Input value of arbitrary type.
// @return {Int|Float} An integer or float value.
func ToNumber(ctx runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return runtime.ToNumber(ctx, arg)
}
