package measure

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/own"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

const bulkCommit = true

// F exposes the budget as a process default. Match X's VM and standalone limits.
func init() { own.DefaultLimit = 256 }

func standalone() (context.Context, func() error) { return sdk.Standalone(context.Background()) }
func private(ctx context.Context) (*lease, sdk.Grant, error) {
	return sdk.AcquireGrant(ctx, open)
}
func lazy(saved, _ context.Context) (*lease, error)       { return sdk.Acquire(saved, open) }
func destination(ctx context.Context) (*lease, error)     { return sdk.Acquire(ctx, open) }
func releaseScratch(_ context.Context, g sdk.Grant) error { return g.Release() }
