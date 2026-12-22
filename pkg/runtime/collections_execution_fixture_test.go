package runtime_test

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	declaredListFactory struct {
		runtime.Factory[runtime.List]
		declare func(context.Context) runtime.DestinationGrant[runtime.List]
	}

	claimedList struct {
		runtime.List
		runtime.ManagedResource
	}
)

func (f declaredListFactory) Destination(ctx context.Context) (runtime.DestinationGrant[runtime.List], error) {
	return f.declare(ctx), nil
}

// A canonical claim must always win over the view's Close, even on refusal.
func (*claimedList) Close() error { panic("closed the view instead of its acquisition") }
