package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// is_datetime checks whether value is a date time value.
// @param value {Any} Input value of arbitrary type.
// @return {Boolean} Returns true if value is date time, otherwise false.
func IsDateTime(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return isTypeof(arg, runtime.TypeDateTime), nil
}
