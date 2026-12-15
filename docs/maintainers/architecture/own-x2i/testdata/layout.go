package vm

import (
	"reflect"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
)

func Sizes() map[string]uintptr {
	return map[string]uintptr{
		"root":      reflect.TypeFor[lifetime.Root]().Size(),
		"scope":     reflect.TypeFor[lifetime.Boundary]().Size(),
		"traversal": reflect.TypeFor[traversal]().Size(),
		"guard":     reflect.TypeFor[guard]().Size(),
		"result":    reflect.TypeFor[Result]().Size(),
	}
}
