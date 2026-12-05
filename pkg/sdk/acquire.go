package sdk

import (
	"errors"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Acquire reserves capacity before calling factory and admits its fresh
// canonical acquisition. Ferret takes responsibility for an accepted resource.
// The factory cleans up its partial work if it returns an error or panics.
// An unavailable or exhausted invocation prevents factory execution.
func Acquire[T runtime.ManagedResource](ctx runtime.CallContext, factory func() (T, error)) (T, error) {
	target, _, err := acquire(ctx, factory)

	return target, err
}

// AcquireHost admits a fresh Go closer and returns it as a managed host value.
// A managed target supplies its existing acquisition. An ordinary closer must
// be fresh and exclusively held because the SDK cannot detect physical aliases.
// The factory cleans up its partial work if it returns an error or panics.
// An unavailable or exhausted invocation prevents factory execution.
func AcquireHost[T io.Closer](ctx runtime.CallContext, factory func() (T, error)) (*HostResource[T], error) {
	target, handle, err := acquire(ctx, factory)
	if err != nil {
		return nil, err
	}

	return newHostResource(target, handle), nil
}

func acquire[T io.Closer](ctx runtime.CallContext, factory func() (T, error)) (target T, handle runtime.Acquisition, err error) {
	var zero T

	ticket, err := invocation.Reserve(ctx)
	if err != nil {
		return zero, runtime.Acquisition{}, err
	}

	if err := ticket.Start(); err != nil {
		return zero, runtime.Acquisition{}, err
	}

	var candidate runtime.Acquisition
	var factoryErr error
	committed := false
	defer func() {
		if committed {
			return
		}

		revoked, cleanup := ticket.RollbackFactory(candidate)
		// Factory errors skip commit. Observe revocation at refund instead.
		if factoryErr != nil && revoked {
			err = errors.Join(err, runtime.ErrOwnershipUnavailable)
		}
		if cleanup != nil {
			err = errors.Join(err, cleanup)
		}
	}()

	target, factoryErr = factory()
	if factoryErr != nil {
		return zero, runtime.Acquisition{}, factoryErr
	}

	if managed, ok := any(target).(runtime.ManagedResource); ok {
		candidate = ownership.ResolveAcquisition(managed)
	} else if !ownership.IsNilCloser(target) {
		candidate = *runtime.NewAcquisition(target.Close)
	}

	// Commit the validated snapshot. Rejected late factory output still needs
	// validation to establish whether this ticket has rollback authority.
	if err := ticket.CommitAcquisition(candidate); err != nil {
		return zero, runtime.Acquisition{}, err
	}

	committed = true

	return target, candidate, nil
}
