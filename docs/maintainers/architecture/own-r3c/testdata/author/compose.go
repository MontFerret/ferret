package author

import (
	"context"

	host "github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-r3b/testdata/author"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Now describes a completed read or existing loan.
func Now[T any](v T) Step[T] { return Step[T]{value: v} }

// Later describes work for explicit execution by an owner.
func Later[T any](run func(context.Context, host.Scope) (T, error)) Step[T] {
	if run == nil {
		panic("missing operation")
	}

	return Step[T]{run: run}
}

// Open reserves before constructing even a non-Value cursor or stream.
// Keep the typed result inaccessible on any rejection.
func Open[T any](s host.Scope, create func(context.Context) (T, *runtime.Acquisition, error)) (T, *runtime.Acquisition, error) {
	var v T

	if s == nil {
		return v, nil, runtime.ErrOwnershipUnavailable
	}

	p, err := s.Open(func(ctx context.Context) (host.Product, error) {
		value, grant, err := create(ctx)
		v = value

		return host.Product{Grant: grant}, err
	})

	if err != nil {
		var zero T

		return zero, nil, err
	}

	return v, p.Grant, nil
}

// Native bridges the separate callback return ABI. An ordinary function
// can forward a producer's result without receiving its authority.
func Native(step Step[runtime.Value], err error) (host.Outcome, error) {
	if err != nil {
		return host.Outcome{}, err
	}

	if v, ok := step.Immediate(); ok {
		return host.Outcome{Value: v}, nil
	}

	return host.Outcome{Run: step.Within}, nil
}

// Read uses exactly one route. Unadapted ordinary getters must be loan-only.
func Read(ctx context.Context, src runtime.KeyReadable, key runtime.Value) (Step[runtime.Value], error) {
	if p, ok := src.(KeyProducer); ok {
		return p.GetStep(ctx, key)
	}

	v, err := src.Get(ctx, key)

	return Now(v), err
}

func Index(ctx context.Context, src runtime.IndexReadable, i runtime.Int) (Step[runtime.Value], error) {
	if p, ok := src.(IndexProducer); ok {
		return p.AtStep(ctx, i)
	}

	v, err := src.At(ctx, i)

	return Now(v), err
}

// At mirrors arrays::AT's bounds behavior for a non-acquiring Length.
func At(ctx context.Context, src runtime.List, i runtime.Int) (host.Outcome, error) {
	if i < 0 {
		return host.Outcome{Value: runtime.None}, nil
	}

	n, err := src.Length(ctx)
	if err != nil {
		return host.Outcome{}, err
	}

	if i >= n {
		return host.Outcome{Value: runtime.None}, nil
	}

	return Native(Index(ctx, src, i))
}
