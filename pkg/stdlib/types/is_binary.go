package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// is_binary checks whether value is a binary value.
// @param value {Any} Input value of arbitrary type.
// @return {Boolean} Returns true if value is binary, otherwise false.
func IsBinary(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	return isTypeof(arg, runtime.TypeBinary), nil
}
