package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// to_string takes an input value of any type and convert it into a string value.
// @param value {Any} Input value of arbitrary type.
// @return {String} String representation of a given value.
func ToString(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return runtime.NewString(arg.String()), nil
}
