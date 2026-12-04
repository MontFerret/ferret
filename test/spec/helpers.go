package spec

import (
	"context"
	"strings"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// RegisterForWhileHelpers registers one environment's FOR WHILE host fixtures.
func RegisterForWhileHelpers(builder runtime.FunctionDefs) {
	var counter int
	initialized := false
	initialize := func(initial int) {
		if !initialized {
			initialized = true
			counter = initial
		}
	}

	builder.Var().
		Add("UNTIL", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
			initialize(0)
			if counter < int(runtime.ToIntSafe(ctx, args[0])) {
				counter++

				return runtime.True, nil
			}

			return runtime.False, nil
		}).
		Add("W_POP", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
			list, err := runtime.CastList(args[0])

			if err != nil {
				return runtime.False, err
			}

			size, _ := list.Length(ctx)

			if size > 0 {
				_, err := list.RemoveAt(ctx, 0)

				if err != nil {
					return runtime.False, err
				}

				return runtime.True, nil
			}

			return runtime.False, nil
		}).
		Add("COUNTER", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			initialize(-1)
			counter++

			return runtime.Int(counter), nil
		})
}

func WithParam(name string, value any) vm.EnvironmentOption {
	parsed, err := runtime.ValueOf(value)

	if err != nil {
		panic(err)
	}

	return vm.WithParam(name, parsed)
}

func joinExpression(exp string) string {
	res := strings.TrimSpace(exp)
	res = strings.ReplaceAll(res, "\n", " ")
	res = strings.ReplaceAll(res, "\t", " ")
	// Replace multiple spaces with a single space
	res = strings.Join(strings.Fields(res), " ")

	return res
}

func joinBytecode(bc []bytecode.Instruction) string {
	var builder strings.Builder

	for i, b := range bc {
		builder.WriteString(strings.ReplaceAll(b.String(), " ", "_"))

		if i != len(bc)-1 {
			builder.WriteString("__")
		}
	}

	return builder.String()
}
