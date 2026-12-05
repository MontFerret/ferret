package math

import (
	"math"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// cos returns the cosine of a given number.
// @param number {Int | Float} Input number.
// @return {Float} The cosine of a given number.
func Cos(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	if err := runtime.ValidateArgValue(arg, 0, runtime.AssertNumber); err != nil {
		return runtime.None, err
	}

	return runtime.NewFloat(math.Cos(toFloat(arg))), nil
}
