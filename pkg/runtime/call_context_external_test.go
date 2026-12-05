package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// An external implementation can supply its own rejection policy.
type borrowingContext struct{ context.Context }

func (borrowingContext) Adopt(runtime.ManagedResource) error { return runtime.ErrOwnershipUnavailable }

func TestDirectFunctionCall(t *testing.T) {
	var identity runtime.Function1 = func(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) { return arg, nil }
	handle := runtime.NewAcquisition(func() error { return nil })
	for _, ctx := range []runtime.CallContext{borrowingContext{t.Context()}, runtime.NewDirectCallContext(t.Context())} {
		loan := runtime.NewArray(0)
		got, err := identity(ctx, loan)
		if err != nil || got != loan {
			t.Fatalf("identity = %v, %v", got, err)
		}
		if err := ctx.Adopt(handle); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("direct admission = %v", err)
		}
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
}
