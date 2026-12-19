package measure

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

const bulkCommit = false

func private(ctx context.Context) (*lease, sdk.Grant, error) {
	return sdk.AcquireGrant(ctx, sdk.Private, open)
}
func lazy(saved, request context.Context) (*lease, error) {
	return sdk.AcquirePrivate(saved, request, open)
}
func destination(ctx context.Context) (*lease, error) {
	p, _, err := sdk.AcquireGrant(ctx, sdk.Destination, open)
	return p, err
}
func releaseScratch(ctx context.Context, g sdk.Grant) error { return g.Release(ctx) }
