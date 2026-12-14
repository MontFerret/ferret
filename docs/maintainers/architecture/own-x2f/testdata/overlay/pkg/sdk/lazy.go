package sdk

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
)

// AcquirePrivate opens lazy cursor state under its original Iterate lifetime.
// The factory gets the actual Next request. Both paths must be live under one root.
func AcquirePrivate[T any](saved, request context.Context, open func(context.Context) (T, func() error, error)) (T, error) {
	return lifetime.AcquirePrivate(saved, request, open)
}
