package author

import (
	r3b "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// RequestOperation classifies the exact request type. A nil operation and true
// identify a malformed request. Classification never runs the recipe.
func RequestOperation(v runtime.Value) (r3b.Operation, bool) {
	req, ok := v.(*request)
	if !ok || req == nil {
		return nil, ok
	}

	return req.run, true
}
