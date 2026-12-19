//go:build ownx1_explicit

package harness

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Explicit reports whether acquisition sites register with the execution scope.
const Explicit = true

// acquired registers a freshly opened resource with the execution scope of
// the run that ctx belongs to. It requires a Ferret build that carries the
// OWN.X1 P2 prototype (runtime.Own).
func acquired(ctx context.Context, closer io.Closer) {
	lease, err := runtime.Own(ctx, closer)
	if err != nil {
		// Ownership did not transfer; the acquirer must release.
		_ = closer.Close()

		return
	}

	// A handle keeps its registration so that it can release itself early.
	switch target := closer.(type) {
	case interface{ SetLease(runtime.Lease) }:
		target.SetLease(lease)
	case interface{ SetRelease(func() error) }:
		target.SetRelease(lease.Release)

		if movable, ok := closer.(interface{ SetForget(func() bool) }); ok {
			movable.SetForget(lease.Forget)
		}
	}
}

// lateAcquired registers like acquired. When the run is already settled the
// registration is refused and the acquirer releases the resource itself.
func lateAcquired(ctx context.Context, closer io.Closer) {
	acquired(ctx, closer)
}
