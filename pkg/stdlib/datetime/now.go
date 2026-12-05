package datetime

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Now returns new DateTime object with Time equal to time.Now().
// @return {DateTime} New DateTime object.
func Now(_ runtime.CallContext) (runtime.Value, error) {
	return runtime.NewCurrentDateTime(), nil
}
