package encodingownership_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestValueAdopterContextPreservesOperationLifetime(t *testing.T) {
	type key struct{}
	parent, cancel := context.WithCancel(context.WithValue(t.Context(), key{}, "caller"))
	defer cancel()
	var adopted runtime.Value
	ctx := encodingownership.WithValueAdopter(parent, func(value runtime.Value, _ bool) { adopted = value })
	parentAdopt, parentExplicit := encodingownership.TraversalFromContext(parent)
	if ctx.Value(key{}) != "caller" || ctx.Done() != parent.Done() || parentAdopt != nil || parentExplicit {
		t.Fatal("adoption changed or escaped the operation context")
	}

	cancel()
	adopt, explicit := encodingownership.TraversalFromContext(ctx)
	if explicit || adopt == nil {
		t.Fatal("lost legacy traversal")
	}
	adopt(runtime.Int(1), true)
	if adopted != runtime.Int(1) || ctx.Err() != context.Canceled {
		t.Fatal("cancellation prevented ownership registration")
	}

	empty, explicit := encodingownership.TraversalFromContext(nil)
	if encodingownership.WithValueAdopter(nil, nil) != nil || empty != nil || explicit {
		t.Fatal("nil context was replaced")
	}
}

type traversalParent struct {
	context.Context
	calls int
}

func (p *traversalParent) AfterFunc(f func()) func() bool {
	p.calls++
	return context.AfterFunc(p.Context, f)
}

func TestExplicitTraversalPreservesOptionalAfterFunc(t *testing.T) {
	parent := &traversalParent{Context: t.Context()}
	for _, c := range []context.Context{parent, t.Context()} {
		marked := encodingownership.WithExplicitTraversal(c)
		hook, hasHook := marked.(interface{ AfterFunc(func()) func() bool })
		if hasHook != (c == parent) {
			t.Fatal("changed parent's optional AfterFunc availability")
		}
		if hasHook && !hook.AfterFunc(func() { t.Error("stopped callback ran") })() {
			t.Fatal("failed to stop callback")
		}
	}
	if parent.calls != 1 {
		t.Fatalf("parent registrations %d", parent.calls)
	}
}

func TestWithoutValueAdopterKeepsCancellation(t *testing.T) {
	type key struct{}
	parent, cancel := context.WithCancel(context.WithValue(t.Context(), key{}, "caller"))
	defer cancel()

	for _, ctx := range []context.Context{parent, encodingownership.WithExplicitTraversal(parent)} {
		if encodingownership.WithoutValueAdopter(ctx) != ctx {
			t.Fatal("replaced a context without an adopter")
		}
	}

	masked := encodingownership.WithoutValueAdopter(encodingownership.WithValueAdopter(parent, func(runtime.Value, bool) {}))
	if adopt, explicit := encodingownership.TraversalFromContext(masked); adopt != nil || explicit {
		t.Fatal("masked context still carries a policy")
	}

	cancel()
	if masked.Value(key{}) != "caller" || masked.Done() != parent.Done() || masked.Err() != context.Canceled {
		t.Fatal("masking changed the operation context")
	}
}
