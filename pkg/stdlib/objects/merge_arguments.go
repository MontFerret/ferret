package objects

import (
	"context"
	"errors"
	"fmt"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func normalizeMergeArgs(ctx context.Context, args []runtime.Value, offset int) ([]runtime.Map, bool, error) {
	if len(args) == 1 {
		if list, ok := args[0].(runtime.List); ok {
			var sources []runtime.Map
			err := list.ForEach(ctx, func(_ context.Context, value runtime.Value, index runtime.Int) (runtime.Boolean, error) {
				source, ok := value.(runtime.Map)
				if !ok {
					return false, fmt.Errorf("item %d: %w", index, runtime.TypeErrorOf(value, runtime.TypeMap))
				}

				sources = append(sources, source)

				return true, nil
			})
			if err != nil {
				return nil, true, runtime.ArgError(err, offset)
			}

			return sources, true, nil
		}
	}

	sources := make([]runtime.Map, len(args))
	for index, value := range args {
		source, err := runtime.CastArg[runtime.Map](value, index+offset)
		if err != nil {
			return nil, false, err
		}

		sources[index] = source
	}

	return sources, false, nil
}

func mergeArgumentError(err error, index int, listForm bool, offset int) error {
	if listForm {
		return runtime.ArgError(fmt.Errorf("item %d: %w", index, err), offset)
	}

	return runtime.ArgError(err, index+offset)
}

// mergeOpenError attributes a failure before population to the first source,
// which declared and opened the destination. An admission refusal, such as a
// full account or unavailable authority, belongs to the call instead. A
// rollback failure stays outside the argument error.
func mergeOpenError(err error, listForm bool) error {
	if failure, ok := err.(*ownership.CursorFailure); ok {
		return &ownership.CursorFailure{
			Work:    mergeOpenError(failure.Work, listForm),
			Cleanup: failure.Cleanup,
		}
	}

	if errors.Is(err, runtime.ErrAcquisitionLimit) || errors.Is(err, runtime.ErrOwnershipUnavailable) {
		return err
	}

	return mergeArgumentError(err, 0, listForm, 0)
}
