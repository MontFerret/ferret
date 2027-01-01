// Package jsonview lets the JSON codec traverse VM-owned values that also
// implement json.Marshaler. Re-entering the codec through MarshalJSON would
// restart nesting limits and cycle detection at every such value.
package jsonview

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// Operation is the encoding operation that requested a view. Containers
	// entered through it belong to the text of a key, not to the document.
	Operation interface {
		// Step samples cancellation and is cheap enough to call for every value.
		Step() error

		// Enter opens a container. Each successful call must be paired with Leave.
		Enter(container any) error
		Leave()

		// KeyText returns the value's String text, formatted within the operation.
		KeyText(ctx context.Context, value runtime.Value) (string, error)

		// Stopped tells a failure that ends the operation from one that a view
		// may recover from.
		Stopped(err error) bool
	}

	// Viewer is a VM-owned value that the codec traverses itself. Naming
	// Operation keeps implementations inside this module.
	Viewer interface {
		runtime.Value

		// JSONView returns the object that MarshalJSON would encode. The codec
		// has already entered the viewer and counts both as one container.
		JSONView(ctx context.Context, op Operation) (runtime.Map, error)

		// JSONStandIn returns a value of the same Go type whose MarshalJSON calls
		// marshal. It can take the viewer's place only for encoding and text.
		JSONStandIn(marshal func() ([]byte, error)) runtime.Value
	}
)
