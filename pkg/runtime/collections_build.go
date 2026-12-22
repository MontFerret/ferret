package runtime

import (
	"context"
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// DestinationGrant is a factory's declaration and opener for an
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
// issued collection authority BuildCollection reserves one slot before opening it and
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
// attempt when population returns an error or unwinds. The work error precedes
// any cleanup failure. Registered FQL builders keep that failure available to
// VM recovery even when population panics. Sources and elements remain borrowed.
//
// A DestinationProvider supplies the opener in its grant. Other factories
// use New. Under issued collection authority the builder reserves a managed
// destination before opening and publishes it to the owner before returning.
// Revocation or cancellation before publication requires rollback. A VM host
// callback's SDK authority alone and derived contexts lack this capability.
// A managed open there fails with ErrOwnershipUnavailable. With no Ferret
// owner at all the caller owns the returned destination.
//
// Inside a managed VM run, Destination, the opener and populate receive the
// run's isolated I/O request instead of scope, even for a plain destination.
// It keeps cancellation and presentation values but no SDK authority, so
// sdk.Acquire and sdk.WithPrivate fail there. Acquire host resources before
// or after the build.
func BuildCollection[T Collection](scope context.Context, factory Factory[T], populate func(context.Context, T) error) (T, error) {
	var zero T
	if factory == nil || populate == nil {
		return zero, Error(ErrInvalidArgument, "collection factory and population are required")
	}

	attribution, _ := scope.(*ownership.ConstructionAttribution)
	if attribution != nil {
		scope = attribution.Context
	}

	ctx := ownership.ConstructionRequest(scope)
	grant := PlainDestination(factory.New)
	if provider, ok := any(factory).(DestinationProvider[T]); ok {
		declared, err := provider.Destination(ctx)
		if err != nil {
			return zero, attribution.SourceError(err)
		}

		grant = declared
	}

	if grant.open == nil {
		return zero, attribution.SourceError(ErrInvalidAcquisition)
	}

	if grant.managed {
		switch _, kind := admissionOf(scope); kind {
		case admissionIssued:
			destination, private, sourceFailed, err := openPrivate(scope, ctx, false, grant.open, releaseOf[T])
			if err != nil {
				if sourceFailed {
					err = attribution.SourceError(err)
				}

				return zero, err
			}

			return populateCollection(scope, ctx, destination, private, populate)
		case admissionLost:
			return zero, ErrOwnershipUnavailable
		}
	}

	destination, err := grant.open(ctx)
	if err != nil {
		return zero, attribution.SourceError(err)
	}

	return populateCollection(scope, ctx, destination, nil, populate)
}

func populateCollection[T Collection](scope, ctx context.Context, destination T, grant *privateGrant, populate func(context.Context, T) error) (_ T, err error) {
	var zero T
	done := false
	defer func() {
		if done {
			return
		}

		var cleanup error
		if grant != nil {
			cleanup = grant.settle()
		} else {
			cleanup = rollbackDestination(destination)
		}

		if cleanup == nil {
			return
		}

		// Only a registered builder can defer fault assignment to the VM.
		// A direct Go caller must still see its original panic.
		if _, ok := scope.(ownership.ConstructionScope); ok {
			if payload := recover(); payload != nil {
				panic(&ownership.CursorPanic{Payload: payload, Cleanup: cleanup})
			}

			err = &ownership.CursorFailure{Work: ownership.WithCancellationCause(ctx, err), Cleanup: cleanup}

			return
		}

		err = errors.Join(err, cleanup)
	}()

	if err := populate(ctx, destination); err != nil {
		return zero, err
	}

	if grant != nil {
		if err := grant.publish(); err != nil {
			return zero, err
		}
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
