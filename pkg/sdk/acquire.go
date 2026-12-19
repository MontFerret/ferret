package sdk

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

var (
	// ErrMissingAuthority indicates that no owner was supplied.
	ErrMissingAuthority = ownership.ErrMissing
	// ErrExpiredAuthority indicates an issuer that has sealed admission.
	ErrExpiredAuthority = ownership.ErrExpired
	// ErrResourceLimit indicates an exhausted account.
	ErrResourceLimit = ownership.ErrLimit
	// ErrResourceBusy indicates a conflicting result operation.
	ErrResourceBusy = ownership.ErrBusy
)

// Transfer offers an existing canonical acquisition to the supplied owner.
// On refusal the producer retains any release right it still holds.
func Transfer(ctx context.Context, resource runtime.ManagedResource) error {
	permit, _, err := invocation.Authority(ctx)
	if err != nil {
		return err
	}

	return admissionError(permit.AdoptContext(ctx, resource))
}

// Acquire reserves before calling open and publishes one fresh release action
// before returning its view. The view is data, even if it implements io.Closer.
// A supplied action is rolled back on failure. The producer must guard partial
// work until returning the action and must never offer a loan as fresh.
func Acquire[T any](ctx context.Context, open func(context.Context) (T, func() error, error)) (T, error) {
	view, _, err := acquire(ctx, func() (T, runtime.Acquisition, error) {
		if open == nil {
			var zero T

			return zero, runtime.Acquisition{}, runtime.ErrInvalidArgument
		}

		value, release, err := open(ctx)

		return value, *runtime.NewAcquisition(release), err
	})

	return view, err
}

// AcquireManaged reserves before opening a fresh resource that already
// supplies its own canonical handle. The factory owns any partial work if
// it returns an error or panics.
func AcquireManaged[T runtime.ManagedResource](ctx context.Context, factory func() (T, error)) (T, error) {
	target, _, err := acquireCloser(ctx, factory)

	return target, err
}

// AcquireHost admits a fresh Go closer and returns it as a managed host value.
// A managed target supplies its existing acquisition. An ordinary closer must
// be fresh and exclusively held because the SDK cannot detect physical aliases.
// The factory cleans up its partial work if it returns an error or panics.
func AcquireHost[T io.Closer](ctx context.Context, factory func() (T, error)) (*HostResource[T], error) {
	target, handle, err := acquireCloser(ctx, factory)
	if err != nil {
		return nil, err
	}

	return newHostResource(target, handle), nil
}

func acquireCloser[T io.Closer](ctx context.Context, factory func() (T, error)) (T, runtime.Acquisition, error) {
	return acquire(ctx, func() (T, runtime.Acquisition, error) {
		if factory == nil {
			var zero T

			return zero, runtime.Acquisition{}, runtime.ErrInvalidArgument
		}

		target, err := factory()
		if err != nil || ownership.IsNil(target) {
			return target, runtime.Acquisition{}, err
		}

		if managed, ok := any(target).(runtime.ManagedResource); ok {
			return target, ownership.ResolveAcquisition(managed), nil
		}

		return target, *runtime.NewAcquisition(target.Close), nil
	})
}

func acquire[T any](ctx context.Context, factory func() (T, runtime.Acquisition, error)) (_ T, _ runtime.Acquisition, err error) {
	var zero T

	permit, reporter, err := invocation.Authority(ctx)
	if err != nil {
		return zero, runtime.Acquisition{}, err
	}

	ticket, err := permit.ReserveContext(ctx)
	if err != nil {
		return zero, runtime.Acquisition{}, admissionError(err)
	}

	if err := ticket.Start(); err != nil {
		return zero, runtime.Acquisition{}, admissionError(err)
	}

	var candidate runtime.Acquisition
	committed := false
	defer func() {
		if committed {
			return
		}

		if err == nil {
			// Work is unwinding with a panic and has no return channel.
			reporter.Notify(ticket.AbortFactory(candidate, nil))
			return
		}

		err = ticket.AbortFactory(candidate, err)
	}()

	target, candidate, err := factory()
	if err != nil {
		return zero, runtime.Acquisition{}, ownership.WithCancellationCause(ctx, err)
	}

	if ownership.IsNil(target) {
		return zero, runtime.Acquisition{}, runtime.ErrInvalidAcquisition
	}

	if err := ticket.CommitAcquisition(candidate); err != nil {
		return zero, runtime.Acquisition{}, admissionError(err)
	}

	committed = true

	return target, candidate, nil
}

func admissionError(err error) error {
	if err == ownership.ErrUnavailable {
		return ErrExpiredAuthority
	}

	return err
}
