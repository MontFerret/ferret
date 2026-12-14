package qual

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func private[T any](c context.Context, f func(context.Context) (T, func() error, error)) (T, error) {
	v, _, e := sdk.AcquireGrant(c, sdk.Private, f)
	return v, e
}
func scope(c context.Context) (context.Context, *lifetime.Boundary) { return lifetime.Open(c, false) }
