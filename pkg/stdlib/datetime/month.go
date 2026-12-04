package datetime

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Month returns the month of date as a number.
// @param date {DateTime} Source DateTime.
// @return {Int} A month number.
func Month(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	dt, err := runtime.CastArg[runtime.DateTime](arg, 0)
	if err != nil {
		return runtime.None, err
	}

	month := dt.Month()

	return runtime.Int(month), nil
}
