package objects_test

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	mergeContextKey struct{}

	mergeSourceList struct {
		runtime.List
		inspect func(context.Context)
	}

	mergeCloneProbe struct {
		runtime.Value
		inspect func(context.Context)
	}

	declaredMergeSource struct {
		runtime.Map
		open func(context.Context) (runtime.Map, error)
	}
)

func (l *mergeSourceList) ForEach(ctx context.Context, visit runtime.IndexReadablePredicate) error {
	l.inspect(ctx)

	return l.List.ForEach(ctx, visit)
}

func (p *mergeCloneProbe) Clone(ctx context.Context) (runtime.Cloneable, error) {
	p.inspect(ctx)

	clone := *p

	return &clone, nil
}

func (m *declaredMergeSource) Destination(context.Context) (runtime.DestinationGrant[runtime.Map], error) {
	return runtime.ManagedDestination(m.open), nil
}
