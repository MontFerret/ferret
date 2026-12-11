// Package sketch type-checks two proposed authoring surfaces. Interfaces mark
// the boundaries at which the host, VM or detached result must supply a service.
package sketch

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	Value       = runtime.Value
	One[T any]  func(context.Context, Value) (T, error)
	Many[T any] func(context.Context, ...Value) (T, error)
	// Each proposal uses one registration family, overloaded only by argument count.
	Registry[T any] interface {
		Add1(string, One[T])
		AddVariadic(string, Many[T])
	}
	Files interface {
		Open(context.Context, Value) (Value, error)
		WithCursor(context.Context, Value, func(runtime.Iterator) error) error
	}
	// Construction happens after reservation. The provider owns partial work
	// until it returns a fresh, canonical obligation and a usable value.
	Product struct {
		Value Value
		Grant *runtime.Acquisition
	}
	Factory  func(context.Context) (Product, error)
	Provider interface {
		File(Value) Factory
		Cursor(Value) Factory
	}
	Request struct {
		Open Factory
		// After runs following acceptance. A nil After returns the opened value.
		After   func(context.Context, Value) (Value, error)
		Private bool
	}
	Outcome struct {
		Value   Value
		Request *Request
	}
	// A client owns this scope, e.g. a direct invocation or a raw result.
	// The engine invokes Apply internally. Extension callbacks never receive it.
	Commands interface {
		Apply(context.Context, Outcome) (Value, error)
	}
)
