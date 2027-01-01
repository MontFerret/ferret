// Package jsonview lets the JSON codec traverse VM-owned values that also
// implement json.Marshaler. Re-entering the codec through MarshalJSON would
// restart nesting limits and cycle detection at every such value.
package jsonview

import "github.com/MontFerret/ferret/v2/pkg/runtime"

type (
	// Access keeps Viewer implementations inside this module.
	Access struct{}

	// Viewer exposes the object that MarshalJSON would encode.
	Viewer interface {
		JSONView(Access) runtime.Map
	}
)
