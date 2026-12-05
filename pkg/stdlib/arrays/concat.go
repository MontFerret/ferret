package arrays

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Concat concatenates arrays in input order, retaining duplicates.
// @param arrays {Any[], repeated} List of arrays to combine.
// @return {Any[]} All array elements combined in input order.
func Concat(ctx runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
	if err := runtime.ValidateArgs(args, 2, runtime.MaxArgs); err != nil {
		return runtime.None, err
	}

	list, err := runtime.CastArgAt[runtime.List](args, 0)
	if err != nil {
		return runtime.None, err
	}

	firstSize, err := list.Length(ctx)
	if err != nil {
		return runtime.None, err
	}

	capacity := runtime.CapacityHint(firstSize, len(args), 0)

	if capacity == 0 {
		capacity = len(args) * 5
	}

	result := runtime.NewArray(capacity)

	for i, arg := range args {
		currList, err := runtime.CastArg[runtime.List](arg, i)
		if err != nil {
			return runtime.None, err
		}

		err = currList.ForEach(ctx, func(ctx context.Context, value runtime.Value, idx runtime.Int) (runtime.Boolean, error) {
			return true, result.Append(ctx, value)
		})
		if err != nil {
			return runtime.None, err
		}
	}

	return result, nil
}
