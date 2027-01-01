// Package materialization owns detached execution accounts and their single
// optional conversion. The VM lends the root independently of its shape.
package materialization

import (
	"context"
	"sync"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// Result borrows its root and owns the execution's handed-off acquisitions.
	// Copies refer to the same terminal state.
	Result struct{ state *resultState }

	resultState struct {
		root         runtime.Value
		owner        ownership.Owner
		reporter     invocation.Reporter
		mu           sync.Mutex
		materialized bool
		busy         bool
		closed       bool
	}
)

// Detach transfers one execution ledger and its existing budget to a result.
func Detach(root runtime.Value, execution ownership.Owner) (*Result, error) {
	result, err := DetachWithReporter(root, execution, nil)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// DetachWithReporter captures the originating run's sink for later conversion.
// The caller seals and joins the execution permit before detaching.
func DetachWithReporter(root runtime.Value, execution ownership.Owner, reporter invocation.Reporter) (Result, error) {
	owner, err := execution.Handoff()
	if err != nil {
		return Result{}, err
	}

	if root == nil {
		root = runtime.None
	}

	return Result{&resultState{root: root, owner: owner, reporter: reporter}}, nil
}

// Bound reports whether this handle was issued by a handoff. It stays bound
// after Close so a stale managed handle can never become a legacy result.
func (r Result) Bound() bool {
	return r.state != nil
}

// Root lends the value while the result and its external lenders are open.
func (r *Result) Root() runtime.Value {
	if r == nil || r.state == nil {
		return runtime.None
	}

	s := r.state
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.root
}

// Adopt is the isolated materializer's original handle admission. Only the
// checked Transfer operation is exposed by the raw VM.
func (r *Result) Adopt(resource runtime.ManagedResource) error {
	if r == nil || r.state == nil {
		return runtime.ErrOwnershipUnavailable
	}

	permit := r.state.owner.Permit()
	defer permit.Revoke()

	return permit.Adopt(resource)
}

// Transfer accepts an existing offer only before conversion. Accessors may
// call back into Root or Close, so the busy flag spans the unlocked call.
func (r *Result) Transfer(ctx context.Context, resource runtime.ManagedResource) error {
	s, err := r.begin(false)
	if err != nil {
		return err
	}
	defer s.finish()

	if ctx == nil {
		return runtime.ErrInvalidArgument
	}

	permit := s.owner.PermitContext(ctx)
	defer permit.Seal()

	return permit.Adopt(resource)
}

// Close invalidates inspection before attempting releases. Reentrant and
// repeated calls return nil. A busy result remains open for a later close.
func (r *Result) Close() error {
	if r == nil || r.state == nil {
		return nil
	}

	s := r.state
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}

	if s.busy {
		s.mu.Unlock()
		return ownership.ErrBusy
	}

	s.closed = true
	s.root = runtime.None
	s.reporter = nil
	s.mu.Unlock()

	return s.owner.Drain()
}

func (r *Result) begin(convert bool) (*resultState, error) {
	if r == nil || r.state == nil {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "result is unavailable")
	}

	s := r.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.busy {
		return nil, ownership.ErrBusy
	}

	if s.closed || s.materialized {
		return nil, runtime.Error(runtime.ErrInvalidOperation, "result is closed or already materialized")
	}

	s.busy = true
	s.materialized = convert

	return s, nil
}

func (s *resultState) finish() {
	s.mu.Lock()
	s.busy = false
	s.mu.Unlock()
}
