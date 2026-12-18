package runtime

import (
	"context"
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// DestinationGrant is a factory's declaration of what New opens: an
	// ordinary in-memory collection, or an independently closable destination
	// that must be reserved before it opens.
	DestinationGrant[T Collection] struct {
		open    func(context.Context) (T, error)
		managed bool
	}

	// DestinationProvider is a Factory that declares its destination before
	// construction. Factories without it open plain destinations.
	DestinationProvider[T Collection] interface {
		Factory[T]
		// Destination resolves the declaration without constructing anything.
		Destination(ctx context.Context) (DestinationGrant[T], error)
	}
)

// PlainDestination declares an in-memory destination that never consumes
// resource capacity.
func PlainDestination[T Collection](open func(context.Context) (T, error)) DestinationGrant[T] {
	return DestinationGrant[T]{open: open}
}

// ManagedDestination declares an independently closable destination. Under
// issued authority BuildCollection reserves one slot before opening it and
// publishes it to the enclosing owner after population. Under a context that
// only derives from issued authority it is refused before it opens.
func ManagedDestination[T Collection](open func(context.Context) (T, error)) DestinationGrant[T] {
	return DestinationGrant[T]{open: open, managed: true}
}

// Managed reports whether the destination needs a reserved slot.
func (g DestinationGrant[T]) Managed() bool {
	return g.managed
}

// BuildCollection constructs a destination with factory and fills it with
// populate. The factory contract transfers a successfully constructed
// destination to this operation, which rolls it back with exactly one release
// attempt when population returns an error or unwinds; the primary failure is
// preserved and a cleanup error is joined to it (on the panic path the
// cleanup error has no channel). Sources and elements remain borrowed. A
// managed destination under issued authority is reserved before New and
// published to the enclosing owner before it is returned. If the invocation
// returns or is canceled while populate runs, publication is refused and the
// destination is rolled back once. A context derived from an issued one has
// lost the capability, so a managed destination is refused before New with
// ErrOwnershipUnavailable instead of opening outside the managed account. With
// no Ferret owner at all the caller owns the returned destination, as the
// factory contract says.
func BuildCollection[T Collection](ctx context.Context, factory Factory[T], populate func(context.Context, T) error) (T, error) {
	var zero T
	if factory == nil || populate == nil {
		return zero, Error(ErrInvalidArgument, "collection factory and population are required")
	}

	grant := PlainDestination(factory.New)
	if provider, ok := any(factory).(DestinationProvider[T]); ok {
		declared, err := provider.Destination(ctx)
		if err != nil {
			return zero, err
		}

		grant = declared
	}

	if grant.open == nil {
		return zero, ErrInvalidAcquisition
	}

	if !grant.managed {
		return buildOwned(ctx, grant.open, populate)
	}

	switch _, kind := admissionOf(ctx); kind {
	case admissionIssued:
		return buildManaged(ctx, grant.open, populate)
	case admissionLost:
		return zero, ErrOwnershipUnavailable
	default:
		return buildOwned(ctx, grant.open, populate)
	}
}

func buildOwned[T Collection](ctx context.Context, open func(context.Context) (T, error), populate func(context.Context, T) error) (_ T, err error) {
	var zero T
	destination, err := open(ctx)
	if err != nil {
		return zero, err
	}

	// A closable destination is ours by the factory contract until it is
	// returned. The rollback resolves its release only when it is needed, so a
	// successful build costs nothing beyond the factory.
	done := false
	defer func() {
		if done {
			return
		}

		if cleanup := rollbackDestination(destination); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
	}()

	if err := populate(ctx, destination); err != nil {
		return zero, err
	}

	done = true

	return destination, nil
}

func buildManaged[T Collection](ctx context.Context, open func(context.Context) (T, error), populate func(context.Context, T) error) (_ T, err error) {
	var zero T
	destination, grant, err := openPrivate(ctx, ctx, false, open, releaseOf[T])
	if err != nil {
		return zero, err
	}

	done := false
	defer func() {
		if done {
			return
		}

		if cleanup := grant.settle(); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
	}()

	if err := populate(ctx, destination); err != nil {
		return zero, err
	}

	if err := grant.publish(); err != nil {
		return zero, err
	}

	done = true

	return destination, nil
}

// rollbackDestination releases a failed destination once. A managed
// destination goes through its canonical guard: a handle another owner already
// holds is not released, and the guard's ErrAcquisitionOwned is reported with
// the primary error because a factory that hands out an owned destination has
// broken the New contract. An ordinary closer is released directly.
func rollbackDestination[T Collection](destination T) error {
	if managed, ok := any(destination).(ManagedResource); ok {
		handle := ownership.ResolveAcquisition(managed)

		return handle.Close()
	}

	if closer, ok := any(destination).(io.Closer); ok && !ownership.IsNil(closer) {
		return ownership.AttemptRelease(closer.Close)
	}

	return nil
}
