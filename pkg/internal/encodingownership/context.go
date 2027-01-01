// Package encodingownership carries synchronous resource adoption during native
// output materialization without making ownership part of the public codec API.
package encodingownership

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	valueAdopterKey        struct{}
	explicitTraversal      struct{}
	afterFuncHook          interface{ AfterFunc(func()) func() bool }
	traversalWithAfterFunc struct {
		context.Context
		afterFuncHook
	}
)

// WithValueAdopter lends adopt to codecs for this materialization only. Codecs
// must not retain it or call it after returning. It registers ownership without
// encoding, closing resources, or observing cancellation. The callback's second
// argument requests discovery of concrete stored descendants rather than direct
// registration.
func WithValueAdopter(ctx context.Context, adopt func(runtime.Value, bool)) context.Context {
	if ctx == nil {
		return nil
	}

	return context.WithValue(ctx, valueAdopterKey{}, adopt)
}

// WithoutValueAdopter hides a lent adopter from values that the current encoding
// keeps private. Any other context is returned unchanged.
func WithoutValueAdopter(ctx context.Context) context.Context {
	if adopt, _ := TraversalFromContext(ctx); adopt == nil {
		return ctx
	}

	return withPolicy(ctx, nil)
}

// TraversalFromContext reads the operation policy once at codec entry.
func TraversalFromContext(ctx context.Context) (adopt func(runtime.Value, bool), explicit bool) {
	if ctx != nil {
		switch policy := ctx.Value(valueAdopterKey{}).(type) {
		case func(runtime.Value, bool):
			return policy, false
		case explicitTraversal:
			return nil, true
		}
	}
	return nil, false
}

// WithExplicitTraversal marks an isolated result's encoding operation.
func WithExplicitTraversal(ctx context.Context) context.Context {
	if ctx == nil {
		return nil
	}

	return withPolicy(ctx, explicitTraversal{})
}

// withPolicy keeps the parent's optional AfterFunc hook visible.
func withPolicy(ctx context.Context, policy any) context.Context {
	marked := context.WithValue(ctx, valueAdopterKey{}, policy)
	if parent, ok := ctx.(afterFuncHook); ok {
		return traversalWithAfterFunc{marked, parent}
	}

	return marked
}
