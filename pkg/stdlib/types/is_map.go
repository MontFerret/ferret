package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// is_map checks whether value is a map value.
// @param value {Any} Input value of arbitrary type.
// @return {Boolean} Returns true if value is map, otherwise false.
func IsMap(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return isTypeof(arg, runtime.TypeMap), nil
}
