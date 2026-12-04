package path

import (
	"path"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// dir returns the directory component of path.
// @param path {String} The path.
// @return {String} The directory component of path.
func Dir(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
	if err := runtime.ValidateArgType(arg, 0, runtime.TypeString); err != nil {
		return runtime.EmptyString, err
	}

	pathText := arg.String()

	return runtime.NewString(path.Dir(pathText)), nil
}
