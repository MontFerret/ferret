package measure

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func standalone() (context.Context, func() error) { return sdk.Standalone(context.Background(), 256) }
