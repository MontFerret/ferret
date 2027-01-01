package partner

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

const tree = "G"

var baseline = expectation{order: "CBA", isB: false, typed: "unavailable"}

func register(ctx context.Context, res *vm.Result, d *closer) error {
	return vm.TransferToResult(ctx, res, sdk.NewGrant(d.Close))
}

// Public type absence is verified separately by go doc. The common test
// still runs errors.Is for both sentinels against the real close error.
func typedStatus(error, error) string { return "unavailable" }
