package sdk

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// IterableValue exposes an Iterable host target as a Ferret value.
type IterableValue[T runtime.Iterable] struct {
	*HostValue[T]
}

// NewIterableValue creates an iterable host value with a derived type.
func NewIterableValue[T runtime.Iterable](target T) *IterableValue[T] {
	return &IterableValue[T]{HostValue: NewHostValue(target)}
}

// NewIterableValueWithType creates an iterable host value with an explicit type.
func NewIterableValueWithType[T runtime.Iterable](typeName runtime.Type, target T) *IterableValue[T] {
	return &IterableValue[T]{HostValue: NewHostValueWithType(typeName, target)}
}

// Iterate delegates iteration to the wrapped target.
func (v *IterableValue[T]) Iterate(ctx context.Context) (runtime.Iterator, error) {
	return v.Target().Iterate(ctx)
}

// ForwardsCursorGrant reports whether the target declares a cursor grant. A
// wrapper around an undeclared target is itself undeclared
// (runtime.CursorProviderOf), so every traversal treats the target's Iterate
// result exactly as it would without the wrapper.
func (v *IterableValue[T]) ForwardsCursorGrant() bool {
	_, declared := runtime.CursorProviderOf(v.Target())

	return declared
}

// CursorGrant forwards the target's own declaration. Consumers resolve it only
// when ForwardsCursorGrant reports one. An undeclared target has no grant to
// forward, and resolving one must not run its Iterate, so a direct call
// returns ErrInvalidOperation.
func (v *IterableValue[T]) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	provider, declared := runtime.CursorProviderOf(v.Target())
	if !declared {
		return runtime.CursorGrant{}, runtime.Error(runtime.ErrInvalidOperation, "iterable target declares no cursor grant")
	}

	return provider.CursorGrant(ctx)
}

// Copy preserves the iterable wrapper's target, type, and identity.
func (v *IterableValue[T]) Copy() runtime.Value {
	if v == nil {
		return runtime.None
	}

	return &IterableValue[T]{HostValue: v.HostValue.copyValue()}
}
