package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// to_int takes an input value of any type and convert it into an integer value.
// false is converted to 0 and true to 1.
// Numeric values are converted to integers, with fractional values truncated.
// DateTime values are converted to Unix timestamps in seconds; a zero DateTime is converted to 0.
// Strings must contain a valid base-10 integer; invalid strings return a conversion error.
// Arrays are converted by summing the members that convert successfully. An empty array produces 0.
// None, objects, HTML nodes, and other unsupported values return a conversion error.
// @param value {Any} Input value of arbitrary type.
// @return {Int} An integer value.
func ToInt(ctx runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return runtime.ToInt(ctx, arg)
}
