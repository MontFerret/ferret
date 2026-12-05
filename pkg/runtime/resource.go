package runtime

import (
	"io"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

type (
	// Resource participates in legacy VM ownership tracking. Its ID must be
	// stable and unique among concurrently tracked legacy resources.
	Resource interface {
		io.Closer
		ResourceID() uint64
	}

	// ManagedResource exposes one canonical acquisition across aliases.
	// ResourceID must agree with the handle. Accessors on a valid resource
	// must be stable and side-effect free. Close must delegate to the handle.
	ManagedResource interface {
		Resource
		Acquisition() *Acquisition
	}

	// Acquisition is an opaque, copyable handle for one release obligation.
	// Its zero value is invalid. Close releases a producer-owned acquisition
	// once and rejects a live Ferret-owned acquisition.
	Acquisition = ownership.Acquisition

	// CleanupPanic carries the original release panic and its captured stack.
	CleanupPanic = ownership.CleanupPanic
)

var (
	// ErrInvalidAcquisition identifies an invalid canonical handle.
	ErrInvalidAcquisition = ownership.ErrInvalid
	// ErrAcquisitionOwned identifies a claim or close attempted without owner authority.
	ErrAcquisitionOwned = ownership.ErrOwned
	// ErrAcquisitionSettled identifies an acquisition already released.
	ErrAcquisitionSettled = ownership.ErrSettled
	// ErrOwnershipUnavailable identifies absent or revoked invocation authority.
	ErrOwnershipUnavailable = ownership.ErrUnavailable
	// ErrAcquisitionLimit identifies an exhausted acquisition budget.
	ErrAcquisitionLimit = ownership.ErrLimit
)

// NewAcquisition binds one fresh release action. Passing nil yields an
// invalid handle. Independent leases require separate handles.
func NewAcquisition(release func() error) *Acquisition {
	return ownership.NewAcquisition(release)
}
