// This downstream-style module builds against the sketches, including direct
// Go calls and a materializer that executes after the originating VM has gone.
package sketch_test

import (
	"context"
	"fmt"

	api "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3a/testdata/api"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func scalar(_ context.Context, _ runtime.Value) (runtime.Value, error) { return runtime.Int(7), nil }
func echo(_ context.Context, v runtime.Value) (runtime.Value, error)   { return v, nil }

func registerBound(reg api.Registry[runtime.Value], files api.Files) {
	reg.Add1("seven", scalar)
	reg.Add1("identity", echo)
	reg.AddVariadic("maybe", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("expected input and open flag")
		}
		if args[1] != runtime.True {
			return args[0], nil
		}
		fresh, err := files.Open(ctx, args[0])
		if err != nil {
			return nil, err
		}
		return runtime.NewArrayWith(args[0], fresh), nil
	})
	reg.Add1("hasRows", func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
		var present runtime.Value
		err := files.WithCursor(ctx, v, func(it runtime.Iterator) error {
			var err error
			present, err = hasRow(ctx, it)
			return err
		})
		return present, err
	})
}

// Ordinary functions, including context-aware I/O, can use the same adapter.
// Use it only when their returned value declares no new release obligation.
func ordinary(fn api.One[runtime.Value]) api.One[api.Outcome] {
	return func(ctx context.Context, v runtime.Value) (api.Outcome, error) {
		out, err := fn(ctx, v)
		return api.Outcome{Value: out}, err
	}
}
func registerCommands(reg api.Registry[api.Outcome], provider api.Provider) {
	reg.Add1("seven", ordinary(scalar))
	reg.Add1("identity", ordinary(echo))
	reg.AddVariadic("maybe", func(_ context.Context, args ...runtime.Value) (api.Outcome, error) {
		if len(args) != 2 {
			return api.Outcome{}, fmt.Errorf("expected input and open flag")
		}
		loan := args[0]
		if args[1] != runtime.True {
			return api.Outcome{Value: loan}, nil
		}
		return api.Outcome{Request: &api.Request{Open: provider.File(loan), After: func(_ context.Context, fresh runtime.Value) (runtime.Value, error) {
			return runtime.NewArrayWith(loan, fresh), nil
		}}}, nil
	})
	reg.Add1("hasRows", func(_ context.Context, v runtime.Value) (api.Outcome, error) {
		return api.Outcome{Request: &api.Request{Open: provider.Cursor(v), Private: true, After: func(ctx context.Context, v runtime.Value) (runtime.Value, error) {
			return hasRow(ctx, v.(runtime.Iterator))
		}}}, nil
	})
}
func hasRow(ctx context.Context, it runtime.Iterator) (runtime.Value, error) {
	_, _, err := it.Next(ctx)
	if runtime.IsIteratorEOF(err) {
		return runtime.False, nil
	}
	if err != nil {
		return nil, err
	}
	return runtime.True, nil
}
func directBound(ctx context.Context, files api.Files, v runtime.Value) (runtime.Value, error) {
	return files.Open(ctx, v)
}
func directCommand(ctx context.Context, scope api.Commands, fn api.One[api.Outcome], v runtime.Value) (runtime.Value, error) {
	out, err := fn(ctx, v)
	if err != nil {
		return nil, err
	}
	return scope.Apply(ctx, out)
}

// Binding supplies result-local Files or Commands. The raw disposer owns the
// accepted file even if the encoder fails or panics on its next instruction.
func materializeBound(ctx context.Context, files api.Files, root runtime.Value, encode api.One[runtime.Value]) (runtime.Value, error) {
	v, err := files.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	return encode(ctx, v)
}
func materializeCommand(ctx context.Context, scope api.Commands, provider api.Provider, root runtime.Value, encode api.One[runtime.Value]) (runtime.Value, error) {
	return scope.Apply(ctx, api.Outcome{Request: &api.Request{Open: provider.File(root), After: encode}})
}
