package author

import (
	"context"

	api "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3a/testdata/api"
	r3b "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Producers supply the same factories to both authoring examples.
type Producers struct {
	Open   r3b.Factory
	Begin  func(runtime.Value) r3b.Factory
	Cursor r3b.Factory
}

// RegisterValue keeps ordinary bodies and signatures after the context move.
func (p Producers) RegisterValue(reg api.Registry[runtime.Value]) {
	reg.Add1("SEVEN", scalar)
	reg.Add1("IDENTITY", identity)
	reg.AddVariadic("MAYBE", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
		if len(args) != 2 {
			return nil, runtime.ErrInvalidArgument
		}

		if args[1] != runtime.True {
			return args[0], nil
		}

		return Request(r3b.Fresh(p.Open).Run), nil
	})
	reg.Add1("PAIR", func(context.Context, runtime.Value) (runtime.Value, error) {
		return Request(r3b.Transaction(p.Open, p.Begin).Run), nil
	})
	reg.Add1("COUNT_CURSOR", func(context.Context, runtime.Value) (runtime.Value, error) {
		return Request(r3b.CountCursor(p.Cursor).Run), nil
	})
}

// RegisterOutcome uses the same fixed and variadic registration forms.
func (p Producers) RegisterOutcome(reg api.Registry[r3b.Outcome]) {
	reg.Add1("SEVEN", liftOne(scalar))
	reg.Add1("IDENTITY", liftOne(identity))
	reg.AddVariadic("MAYBE", func(_ context.Context, args ...runtime.Value) (r3b.Outcome, error) {
		if len(args) != 2 {
			return r3b.Outcome{}, runtime.ErrInvalidArgument
		}

		if args[1] != runtime.True {
			return r3b.Outcome{Value: args[0]}, nil
		}

		return r3b.Fresh(p.Open), nil
	})
	reg.Add1("PAIR", func(context.Context, runtime.Value) (r3b.Outcome, error) {
		return r3b.Transaction(p.Open, p.Begin), nil
	})
	reg.Add1("COUNT_CURSOR", func(context.Context, runtime.Value) (r3b.Outcome, error) {
		return r3b.CountCursor(p.Cursor), nil
	})
}

func scalar(context.Context, runtime.Value) (runtime.Value, error) {
	return runtime.Int(7), nil
}

func identity(_ context.Context, v runtime.Value) (runtime.Value, error) {
	return v, nil
}

func liftOne(fn api.One[runtime.Value]) api.One[r3b.Outcome] {
	return func(ctx context.Context, v runtime.Value) (r3b.Outcome, error) {
		out, err := fn(ctx, v)
		return r3b.Outcome{Value: out}, err
	}
}
