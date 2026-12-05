package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// is_float checks whether value is a float value.
// @param value {Any} Input value of arbitrary type.
// @return {Boolean} Returns true if value is float, otherwise false.
func IsFloat(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return isTypeof(arg, runtime.TypeFloat), nil
}
