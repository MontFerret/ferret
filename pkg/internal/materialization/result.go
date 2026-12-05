// Package materialization stages detached result ownership for the VM handoff.
// Production VM results continue to use the legacy owner until Task 2.7e.
package materialization

import (
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// Result borrows its root and owns the execution's handed-off acquisitions.
	// Serialize result operations. Copies refer to the same terminal state.
	Result      struct{ state *resultState }
	resultState struct {
		root         runtime.Value
		owner        ownership.Owner
		materialized bool
		closed       bool
	}
)

// Detach transfers one execution ledger and its existing budget to a result.
func Detach(root runtime.Value, execution ownership.Owner) (*Result, error) {
	owner, err := execution.Handoff()
	if err != nil {
		return nil, err
	}
	if root == nil {
		root = runtime.None
	}
	return &Result{&resultState{root: root, owner: owner}}, nil
}

// Root lends the value while the result and its external lenders are open.
func (r *Result) Root() runtime.Value {
	if !r.open() {
		return runtime.None
	}
	return r.state.root
}

func (r *Result) open() bool { return r != nil && r.state != nil && !r.state.closed }

// Adopt accepts a canonical acquisition the caller has authority to transfer.
func (r *Result) Adopt(resource runtime.ManagedResource) error {
	if !r.open() {
		return runtime.ErrOwnershipUnavailable
	}
	permit := r.state.owner.Permit()
	defer permit.Revoke()
	return permit.Adopt(resource)
}

// Close invalidates inspection before attempting releases. Repeated calls return nil.
func (r *Result) Close() error {
	if !r.open() {
		return nil
	}
	s := r.state
	s.closed = true
	s.root = runtime.None
	return s.owner.Drain()
}
