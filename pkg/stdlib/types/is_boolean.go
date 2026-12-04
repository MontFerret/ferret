package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// is_bool checks whether value is a boolean value.
// @param value {Any} Input value of arbitrary type.
// @return {Boolean} Returns true if value is boolean, otherwise false.
func IsBool(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return isTypeof(arg, runtime.TypeBoolean), nil
}
