package invocation_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type freshCleanupContextCursor struct{ *runtime.Array }

func (c freshCleanupContextCursor) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		return nil, runtime.ErrInvalidOperation
	}), nil
}

func TestCleanupContextPreservesManagedAuthority(t *testing.T) {
	scope := cleanup.NewScope(nil)
	var retained runtime.CallContext
	_, err := invocation.Invoke(t.Context(), execution(t, 1), func(issued runtime.CallContext) (runtime.Value, error) {
		scoped := invocation.WithCleanupScope(issued, scope)
		if !invocation.SameAuthority(scoped, issued) || !ownership.DerivesFromManaged(scoped) ||
			cleanup.ScopeOf(scoped) != scope {
			t.Fatal("issued context lost its permit, origin, or diagnostic scope")
		}
		retained = scoped.(runtime.CallContext)
		ticket, err := invocation.Reserve(retained)
		check(t, err, nil)
		check(t, ticket.Cancel(), nil)

		for _, derived := range []context.Context{context.WithoutCancel(issued), context.WithoutCancel(scoped)} {
			view := invocation.WithCleanupScope(derived, cleanup.NewScope(nil))
			if _, ok := view.(runtime.CallContext); ok || !ownership.DerivesFromManaged(view) {
				t.Fatal("diagnostic view changed the derived context's capabilities")
			}
			_, err = runtime.OpenCursor(view, freshCleanupContextCursor{runtime.NewArray(0)})
			check(t, err, runtime.ErrOwnershipUnavailable)
		}
		direct := runtime.NewDirectCallContext(scoped)
		directView := invocation.WithCleanupScope(direct, cleanup.NewScope(nil))
		if ownership.DerivesFromManaged(directView) || invocation.SameAuthority(directView, issued) {
			t.Fatal("diagnostic view unmasked the managed parent of the standalone boundary")
		}
		_, err = runtime.OpenCursor(directView, freshCleanupContextCursor{runtime.NewArray(0)})
		check(t, err, runtime.ErrInvalidOperation)

		return runtime.None, nil
	})
	check(t, err, nil)
	_, err = invocation.Reserve(retained)
	check(t, err, runtime.ErrOwnershipUnavailable)
	check(t, retained.Adopt(runtime.NewAcquisition(func() error { return nil })), runtime.ErrOwnershipUnavailable)
}
