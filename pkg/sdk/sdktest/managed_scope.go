package sdktest

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// ManagedScope owns acquisitions made by isolated test callbacks.
type ManagedScope struct {
	owner ownership.Owner
}

// NewManagedScope creates an isolated test owner with a positive resource
// budget. Test cleanup closes the scope if it has not already been closed.
func NewManagedScope(t testing.TB, capacity int) *ManagedScope {
	t.Helper()

	owner, err := ownership.NewExecution(capacity)
	if err != nil {
		t.Fatalf("sdktest: create managed scope: %v", err)
	}

	scope := &ManagedScope{owner: owner}
	t.Cleanup(func() {
		t.Helper()

		if err := scope.Close(); err != nil {
			t.Errorf("sdktest: close managed scope: %v", err)
		}
	})

	return scope
}

// Invoke runs one callback with managed admission authority until it returns
// or unwinds. Join any callback workers before leaving the callback. Accepted
// acquisitions belong to the scope, even if the callback returns an error or
// panics. A closed scope cannot accept any more acquisitions.
func (s *ManagedScope) Invoke(ctx context.Context, callback runtime.Function0) (runtime.Value, error) {
	return invocation.Invoke(ctx, s.owner, func(call runtime.CallContext) (runtime.Value, error) {
		return callback(call)
	})
}

// Close seals admission and releases accepted resources in reverse admission
// order. Call Close after the callbacks and their workers finish. The first
// close returns any cleanup errors. Repeated calls perform no cleanup.
func (s *ManagedScope) Close() error {
	return s.owner.Drain()
}
