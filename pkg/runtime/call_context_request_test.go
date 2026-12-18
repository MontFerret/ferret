package runtime_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type afterFuncContext struct {
	context.Context
}

func (c afterFuncContext) AfterFunc(fn func()) func() bool {
	return context.AfterFunc(c.Context, fn)
}

// The direct-boundary fast path must answer exactly as the Value lookup it
// skips: a direct call context masks CursorIsolation, so it is never managed.
func TestManagedCursorRequestDirectBoundary(t *testing.T) {
	owner := newExecution(t, 1)
	parent := invocation.Isolate(t.Context())
	permit := owner.PermitContext(parent)
	defer func() {
		permit.Seal()
		if err := owner.Drain(); err != nil {
			t.Error(err)
		}
	}()

	issued := invocation.BindExecution(parent, permit, nil)
	cases := map[string]context.Context{
		"background":   runtime.NewDirectCallContext(context.Background()),
		"valued":       runtime.NewDirectCallContext(context.WithValue(t.Context(), presentationKey{}, 42)),
		"after func":   runtime.NewDirectCallContext(afterFuncContext{t.Context()}),
		"issued":       runtime.NewDirectCallContext(issued),
		"derived":      context.WithValue(runtime.NewDirectCallContext(issued), presentationKey{}, 42),
		"plain parent": context.WithValue(t.Context(), presentationKey{}, 42),
	}

	for name, ctx := range cases {
		t.Run(name, func(t *testing.T) {
			if _, issuer := ctx.(ownership.CursorIssuer); issuer || ctx.Value(ownership.CursorIsolation) != nil {
				t.Fatal("the Value path classifies the context as managed")
			}

			request, managed := ownership.ManagedCursorRequest(ctx)
			if managed || request != ctx {
				t.Fatalf("managed=%v, request replaced=%v", managed, request != ctx)
			}
		})
	}

	derived := context.WithValue(issued, presentationKey{}, 42)
	for name, ctx := range map[string]context.Context{"issuer": issued, "derived issuer": derived} {
		if _, managed := ownership.ManagedCursorRequest(ctx); !managed {
			t.Errorf("%s: managed request not recognized", name)
		}
	}
}
