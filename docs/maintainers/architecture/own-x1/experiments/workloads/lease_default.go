//go:build !ownx1_explicit

package workloads

// leaseSlot is empty when the runtime under test has no registrations to
// hold: the handle is released by calling Close on it.
type leaseSlot struct{}

func (leaseSlot) releaseLease() (bool, error) {
	return false, nil
}
