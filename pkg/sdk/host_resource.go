package sdk

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// HostResource exposes an acquired Go closer as an opaque Ferret value.
// Its copies share both wrapper identity and the canonical acquisition.
// Use AcquireHost to create one.
type HostResource[T io.Closer] struct {
	acquisition runtime.Acquisition
	value       HostValue[T]
}

// Target returns the wrapped host value.
func (r *HostResource[T]) Target() T {
	return r.host().Target()
}

// Type returns the wrapped target's Ferret type.
func (r *HostResource[T]) Type() runtime.Type {
	return r.host().Type()
}

// DebugInfo returns the opaque host value's presentation hints.
func (r *HostResource[T]) DebugInfo() runtime.DebugInfo {
	return r.host().DebugInfo()
}

// Unwrap returns the underlying host representation.
func (r *HostResource[T]) Unwrap() any {
	return r.host().Unwrap()
}

// MarshalJSON uses the host value's encoding.
func (r *HostResource[T]) MarshalJSON() ([]byte, error) {
	return r.host().MarshalJSON()
}

// String returns the host value's string representation.
func (r *HostResource[T]) String() string {
	return r.host().String()
}

// Hash returns the stable wrapper identity shared by copies.
func (r *HostResource[T]) Hash() uint64 {
	return r.host().Hash()
}

// Equal compares opaque wrapper identity.
func (r *HostResource[T]) Equal(ctx context.Context, other runtime.Value) (bool, error) {
	return r.host().Equal(ctx, other)
}

// Acquisition returns a handle to the same acquisition even if the wrapper is
// later overwritten or moved.
func (r *HostResource[T]) Acquisition() *runtime.Acquisition {
	if r == nil {
		return nil
	}

	handle := r.acquisition

	return &handle
}

// ResourceID returns the canonical handle's diagnostic ID.
func (r *HostResource[T]) ResourceID() uint64 {
	return r.Acquisition().ResourceID()
}

// Close delegates to the canonical guard. A live Ferret owner retains the
// authority to release the acquisition.
func (r *HostResource[T]) Close() error {
	return r.Acquisition().Close()
}

// Copy preserves both the host value's identity and its managed capability.
func (r *HostResource[T]) Copy() runtime.Value {
	if r == nil {
		return runtime.None
	}

	alias := *r

	return &alias
}

func newHostResource[T io.Closer](target T, acquisition runtime.Acquisition) *HostResource[T] {
	return &HostResource[T]{value: *NewHostValue(target), acquisition: acquisition}
}

func (r *HostResource[T]) hostIdentity() uint64 {
	return r.host().hostIdentity()
}

// Delegate through a nil-safe receiver before accessing the wrapped value.
func (r *HostResource[T]) host() *HostValue[T] {
	if r == nil {
		return nil
	}

	return &r.value
}
