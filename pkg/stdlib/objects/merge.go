package objects

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Merge copies maps into an independent destination; later values replace earlier values.
// Successful factory construction transfers destination ownership to this call.
// Population failure closes a closable destination and joins cleanup errors;
// success transfers the result to the caller. Source maps remain borrowed.
func Merge(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
	return mergeObjects(ctx, args, runtime.MergeMapsInto)
}

// MergeMutable merges sources into the original target and returns that same map.
// Incoming values are cloned or copied; later sources win. Errors may leave
// earlier updates applied. A target without sources is returned unchanged.
// @param target {Map} Map to mutate.
// @param sources {Map|Map[], repeated} Zero or more maps, or one list of maps.
// @return {Map} The original mutated target.
func MergeMutable(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
	return mergeMutableObjects(ctx, args, runtime.MergeMapsInto)
}

// merge copies maps into an independent destination. Later values replace earlier values.
// @param values {Map|Map[], repeated} Variadic maps, or one list of maps.
// @return {Map} Shallow merge with cloned or copied values.
func mergeFQL(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
	return Merge(invocation.NewConstructionScope(ctx), args...)
}

func mergeObjects(ctx context.Context, args []runtime.Value, mergeInto func(context.Context, runtime.Map, ...runtime.Map) error) (runtime.Value, error) {
	if err := runtime.ValidateArgs(args, 1, runtime.MaxArgs); err != nil {
		return runtime.None, err
	}

	sources, listForm, err := normalizeMergeArgs(ownership.ConstructionRequest(ctx), args, 0)
	if err != nil {
		return runtime.None, err
	}

	if len(sources) == 0 {
		return runtime.NewObject(), nil
	}

	// The first source's factory transfers the destination to this operation
	// until it is returned. BuildCollection rolls it back once if population
	// fails or panics; every source remains borrowed.
	populated := false
	dst, err := runtime.BuildCollection(ctx, sources[0], func(ctx context.Context, dst runtime.Map) error {
		populated = true
		for index, src := range sources {
			if err := mergeInto(ctx, dst, src); err != nil {
				return mergeArgumentError(err, index, listForm, 0)
			}
		}

		return nil
	})
	if err != nil {
		if !populated {
			if failure, ok := err.(*ownership.CursorFailure); ok {
				err = &ownership.CursorFailure{
					Work:    mergeArgumentError(failure.Work, 0, listForm, 0),
					Cleanup: failure.Cleanup,
				}
			} else {
				err = mergeArgumentError(err, 0, listForm, 0)
			}
		}

		return runtime.None, err
	}

	return dst, nil
}

func mergeMutableObjects(ctx context.Context, args []runtime.Value, mergeInto func(context.Context, runtime.Map, ...runtime.Map) error) (runtime.Value, error) {
	if err := runtime.ValidateArgs(args, 1, runtime.MaxArgs); err != nil {
		return runtime.None, err
	}

	dst, err := runtime.CastArg[runtime.Map](args[0], 0)
	if err != nil {
		return runtime.None, err
	}

	sources, listForm, err := normalizeMergeArgs(ctx, args[1:], 1)
	if err != nil {
		return runtime.None, err
	}

	for index, src := range sources {
		if err := mergeInto(ctx, dst, src); err != nil {
			return runtime.None, mergeArgumentError(err, index, listForm, 1)
		}
	}

	return dst, nil
}
