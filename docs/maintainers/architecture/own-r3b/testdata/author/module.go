package author

import (
	"context"

	api "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3a/testdata/api"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Register uses the same outcome ABI for fixed and variadic callbacks. Factories
// are owner-blind recipes; the module definition is shareable across executions.
func Register(reg api.Registry[Outcome], database Factory, begin func(runtime.Value) Factory) {
	reg.Add1("IDENTITY", func(_ context.Context, arg runtime.Value) (Outcome, error) { return Outcome{Value: arg}, nil })
	reg.Add1("SEVEN", func(context.Context, runtime.Value) (Outcome, error) { return Outcome{Value: runtime.Int(7)}, nil })
	reg.Add1("OPEN", func(context.Context, runtime.Value) (Outcome, error) { return Fresh(database), nil })
	reg.Add1("BEGIN", func(_ context.Context, db runtime.Value) (Outcome, error) { return Fresh(begin(db)), nil })
	reg.AddVariadic("MAYBE", func(_ context.Context, args ...runtime.Value) (Outcome, error) {
		if len(args) != 2 {
			return Outcome{}, runtime.ErrInvalidArgument
		}
		if args[1] != runtime.True {
			return Outcome{Value: args[0]}, nil
		}
		return Transaction(database, begin), nil
	})
}
