//go:build ownx1_explicit

package workloads

import "github.com/MontFerret/ferret/v2/pkg/runtime"

// leaseSlot stores the handle's registration inside the handle, the way a
// module would, so that registering costs no allocation of its own.
type leaseSlot struct {
	lease  runtime.Lease
	leased bool
}

// SetLease records the registration made for the handle.
func (s *leaseSlot) SetLease(lease runtime.Lease) {
	s.lease = lease
	s.leased = true
}

func (s *leaseSlot) releaseLease() (bool, error) {
	if !s.leased {
		return false, nil
	}

	return true, s.lease.Release()
}
