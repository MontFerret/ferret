package partner

import (
	"context"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"io"
	"testing"
)

type (
	custom   interface{ Describe(context.Context) string }
	provider interface {
		Fetch(context.Context) (runtime.Iterator, error)
	}
	cursor struct {
		sdk.Offer
		op         context.Context
		used       bool
		hostSource *hostSource
	}
	hostSource struct {
		lazy          bool
		opens, closes int
	}
	forwarding struct {
		runtime.Iterator
		sdk.Offer
		custom
	}
)

func (c *cursor) Describe(context.Context) string { return "host" }
func (c *cursor) open(ctx context.Context) error {
	_, _, e := sdk.AcquireGrant(ctx, sdk.Private, func(context.Context) (int, func() error, error) {
		s := c.hostSource
		s.opens++
		return 1, func() error { s.closes++; return nil }, nil
	})
	return e
}
func (c *cursor) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	if c.used {
		return nil, nil, io.EOF
	}
	c.used = true
	if c.hostSource.lazy {
		if err := c.open(sdk.ReadContext(c.op, ctx)); err != nil {
			return nil, nil, err
		}
	}
	return runtime.Int(1), runtime.Int(0), nil
}
func (s *hostSource) Fetch(ctx context.Context) (runtime.Iterator, error) {
	return sdk.Declare(ctx, sdk.Private, func(op context.Context, o sdk.Offer) (runtime.Iterator, error) {
		c := &cursor{Offer: o, op: op, hostSource: s}
		if !s.lazy {
			if err := c.open(op); err != nil {
				return nil, err
			}
		}
		return c, nil
	})
}
func (s *hostSource) Iterate(ctx context.Context) (runtime.Iterator, error) {
	var p provider = s
	it, e := p.Fetch(ctx)
	if e != nil {
		return nil, e
	}
	return sdk.Forward(ctx, sdk.Private, it, func(_ context.Context, o sdk.Offer) (runtime.Iterator, error) {
		return forwarding{it, o, it.(custom)}, nil
	})
}

func TestExternal(t *testing.T) {
	for _, lazy := range []bool{false, true} {
		c, end := sdk.Standalone(t.Context(), 1)
		s := &hostSource{lazy: lazy}
		it, e := s.Iterate(c)
		if e != nil || it.(custom).Describe(c) != "host" {
			t.Fatal(e)
		}
		if _, ok := sdk.Lend(it).(custom); ok {
			t.Fatal("generic loan advertised unknown capability")
		}
		err := runtime.ForEach(c, transfer{it}, func(_ context.Context, v, _ runtime.Value) (runtime.Boolean, error) { return false, nil })
		if err != nil || s.opens != 1 || s.closes != 1 {
			t.Fatal(err, s)
		}
		if err = end(); err != nil || s.closes != 1 {
			t.Fatal(err, s)
		}
	}
}

type transfer struct{ runtime.Iterator }

func (t transfer) Iterate(context.Context) (runtime.Iterator, error) { return t.Iterator, nil }
