package sdk

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Offer must be embedded in the returned view, never in the shared backend.
type Offer = lifetime.Offer

// Declare protects initialization and offers one fresh traversal or build.
func Declare[T any](ctx context.Context, mode Custody, init func(context.Context, Offer) (T, error)) (T, error) {
	return lifetime.Declare(ctx, mode, init)
}

// Forward accepts one declared return before running fallible wrapper code.
func Forward[T any](ctx context.Context, mode Custody, inner any, wrap func(context.Context, Offer) (T, error)) (T, error) {
	return lifetime.Forward(ctx, mode, inner, wrap)
}

// Lend exposes only Next, including for a still outstanding fresh offer.
func Lend(it runtime.Iterator) runtime.Iterator { return struct{ runtime.Iterator }{it} }

// ReadContext preserves the incoming read while charging the declared operation.
func ReadContext(private, request context.Context) context.Context {
	return lifetime.ReadContext(private, request)
}
