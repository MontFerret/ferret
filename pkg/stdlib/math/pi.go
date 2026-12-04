package math

import (
	"math"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// pi returns Pi value.
// @return {Float} Pi value.
func Pi(_ runtime.CallContext) (runtime.Value, error) {
	return runtime.NewFloat(math.Pi), nil
}
