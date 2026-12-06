package codecutil_test

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	acquiredIterator struct {
		ctx      context.Context
		iterator runtime.Iterator
		err      error
		marker   any
		closes   *int
	}

	identifiedIterator struct {
		acquiredIterator
		id uint64
	}
	managedIterator struct {
		acquiredIterator
		handle *runtime.Acquisition
	}
)

func (v acquiredIterator) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if v.ctx != nil && v.ctx != ctx {
		panic("lost iterator context")
	}

	if v.iterator == nil {
		return v, v.err
	}

	return v.iterator, v.err
}

func (v acquiredIterator) Next(context.Context) (runtime.Value, runtime.Value, error) {
	return runtime.None, runtime.None, io.EOF
}

func (v acquiredIterator) Close() error {
	*v.closes += 1

	return nil
}

func (v identifiedIterator) ResourceID() uint64 {
	return v.id
}

func (v managedIterator) Acquisition() *runtime.Acquisition { return v.handle }

func (v managedIterator) ResourceID() uint64 { return v.handle.ResourceID() }

func (v managedIterator) Close() error { return v.handle.Close() }

// grantedIterable declares its cursor grant and records the contexts it sees.
type grantedIterable struct {
	acquiredIterator
	grant    func(ctx context.Context) (runtime.CursorGrant, error)
	grantCtx context.Context
}

func (v *grantedIterable) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	v.grantCtx = ctx

	return v.grant(ctx)
}
