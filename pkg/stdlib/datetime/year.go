package datetime

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Year returns the year extracted from the given date.
// @param date {DateTime} Source DateTime.
// @return {Int} A year number.
func Year(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	dt, err := runtime.CastArg[runtime.DateTime](arg, 0)
	if err != nil {
		return runtime.None, err
	}

	year := dt.Year()

	return runtime.Int(year), nil
}
