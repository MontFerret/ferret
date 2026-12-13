package lab

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	benchGetter   struct{}
	benchScan     struct{ runtime.Value }
	benchIterator int
)

func (benchGetter) Get(_ context.Context, v runtime.Value) (runtime.Value, error) { return v, nil }

func (benchScan) Iterate(context.Context) (runtime.Iterator, error) { return new(benchIterator), nil }

func (i *benchIterator) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if *i == 8 {
		return nil, nil, io.EOF
	}

	*i++

	return runtime.Int(*i), runtime.ZeroInt, nil
}
