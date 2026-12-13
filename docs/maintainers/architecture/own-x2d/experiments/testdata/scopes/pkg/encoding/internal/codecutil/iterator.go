package codecutil

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type Iterator struct {
	Iterator runtime.Iterator
	Context  context.Context
	h        *lifetime.Boundary
}

func NewIterator(ctx context.Context, src runtime.Iterable) (out Iterator, err error) {
	ctx, h := lifetime.Open(ctx, false)
	handed := false
	defer func() {
		if !handed {
			err = lifetime.Join(err, h.End())
		}
	}()
	it, err := src.Iterate(ctx)
	if err != nil {
		return out, err
	}
	handed = true
	return Iterator{it, ctx, h}, nil
}

func (it *Iterator) Close() error { return it.h.End() }
