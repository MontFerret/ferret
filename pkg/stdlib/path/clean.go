package path

import (
	"path"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// clean returns the shortest path name equivalent to path.
// @param path {String} The path.
// @return {String} The shortest path name equivalent to path
func Clean(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	if err := runtime.ValidateArgType(arg, 0, runtime.TypeString); err != nil {
		return runtime.EmptyString, err
	}

	pathText := arg.String()

	return runtime.NewString(path.Clean(pathText)), nil
}
