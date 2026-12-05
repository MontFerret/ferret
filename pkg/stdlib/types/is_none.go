package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// is_none checks whether value is a none value.
// @param value {Any} Input value of arbitrary type.
// @return {Boolean} Returns true if value is none, otherwise false.
func IsNone(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return isTypeof(arg, runtime.TypeNone), nil
}
