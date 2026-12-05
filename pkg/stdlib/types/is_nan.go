package types

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// is_nan checks whether value is NaN.
// @param value {Any} Input value of arbitrary type.
// @return {Boolean} Returns true if value is NaN, otherwise false.
func IsNaN(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	val, err := runtime.CastArg[runtime.Float](arg, 0)

	if err != nil {
		return runtime.False, nil
	}

	return runtime.IsNaN(val), nil
}
