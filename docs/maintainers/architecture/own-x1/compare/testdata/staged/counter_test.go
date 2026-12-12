package staged_test

import (
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

type (
	counts struct {
		opens, closes int
	}

	counterCloser struct {
		total  *counts
		closed bool
	}
)

func (c *counterCloser) Close() error {
	if c.closed {
		return errors.New("duplicate physical release")
	}
	c.closed = true
	c.total.closes++

	return nil
}

func (c *counts) acquire(ctx runtime.CallContext) (*sdk.HostResource[*counterCloser], error) {
	return sdk.AcquireHost(ctx, func() (*counterCloser, error) {
		c.opens++

		return &counterCloser{total: c}, nil
	})
}
