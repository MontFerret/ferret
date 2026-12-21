package collections

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Reverse reverses Unicode code points in a string or indexed elements in a list.
// Lists construct an independent outer list through their factory, preserving
// implementation family and backend configuration. Elements remain borrowed.
// Failed or canceled construction is handled by the factory; subsequent failures
// close the incomplete destination and preserve cleanup errors. Success transfers
// destination ownership to the caller. The source and its elements are not closed.
func Reverse(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
	switch col := arg.(type) {
	case runtime.String:
		runes := []rune(string(col))
		size := len(runes)

		// Reverse
		for i := 0; i < size/2; i++ {
			runes[i], runes[size-1-i] = runes[size-1-i], runes[i]
		}

		return runtime.NewString(string(runes)), nil
	case runtime.List:
		return reverseList(ctx, col)
	default:
		return runtime.None, runtime.TypeErrorOf(arg, runtime.TypeList, runtime.TypeString)
	}
}

// reverse reverses Unicode code points or list elements, preserving the list family.
// @param value {String | List} The string or indexed list to reverse.
// @return {String | List} A reversed string or new list of the source's implementation family.
func reverseFQL(ctx context.Context, arg runtime.Value) (runtime.Value, error) {
	return Reverse(invocation.NewConstructionScope(ctx), arg)
}

func reverseList(ctx context.Context, col runtime.List) (runtime.Value, error) {
	size, err := col.Length(ownership.ConstructionRequest(ctx))
	if err != nil {
		return runtime.None, err
	}

	if size < 0 {
		return runtime.None, runtime.Error(runtime.ErrInvalidOperation, "negative list length")
	}

	// The factory transfers the destination to this operation until it is
	// returned; BuildCollection rolls it back once if population fails or
	// panics, keeping the source and its elements borrowed.
	result, err := runtime.BuildCollection(ctx, col, func(ctx context.Context, result runtime.List) error {
		src, nativeSrc := col.(*runtime.Array)
		dst, nativeDst := result.(*runtime.Array)
		if nativeSrc && nativeDst {
			return reverseArray(ctx, src, dst, size)
		}

		for i := size; i > 0; i-- {
			item, err := col.At(ctx, i-1)
			if err != nil {
				return err
			}

			if err := result.Append(ctx, item); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return runtime.None, err
	}

	return result, nil
}

// Keep both calls inline for native arrays. Construction and cleanup still
// belong to BuildCollection, and wrappers keep their own At and Append.
func reverseArray(ctx context.Context, src, dst *runtime.Array, size runtime.Int) error {
	for i := size; i > 0; i-- {
		item, err := src.At(ctx, i-1)
		if err != nil {
			return err
		}

		if err := dst.Append(ctx, item); err != nil {
			return err
		}
	}

	return nil
}
