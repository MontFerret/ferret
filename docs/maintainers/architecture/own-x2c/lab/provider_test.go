package lab

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	view struct {
		runtime.Value
		closed bool
	}
	provider struct {
		*runtime.Array
		loan        *view
		views       []*view
		nextFailure error
		stored      runtime.Value
		panicSet    bool
		destination *provider
	}
)

var (
	_ runtime.KeyReadable           = (*provider)(nil)
	_ runtime.KeyLookup             = (*provider)(nil)
	_ runtime.IndexReadable         = (*provider)(nil)
	_ runtime.IndexLookup           = (*provider)(nil)
	_ runtime.KeyWritable           = (*provider)(nil)
	_ runtime.Queryable             = (*provider)(nil)
	_ runtime.Cloneable             = (*provider)(nil)
	_ runtime.Factory[runtime.List] = (*provider)(nil)
)

func (v *view) Close() error {
	if v.closed {
		panic("double close")
	}

	v.closed = true

	return nil
}

func (p *provider) open(context.Context) (*view, func() error, error) {
	v := &view{Value: runtime.Int(len(p.views) + 1)}
	p.views = append(p.views, v)

	return v, v.Close, nil
}

func (p *provider) Get(ctx context.Context, k runtime.Value) (runtime.Value, error) {
	if k == runtime.ZeroInt {
		return p.loan, nil
	}

	return Acquire(ctx, p.open)
}

func (p *provider) Lookup(ctx context.Context, k runtime.Value) (runtime.Value, bool, error) {
	if k == runtime.Int(-1) {
		return runtime.None, false, nil
	}

	if k == runtime.Int(-2) {
		return runtime.None, true, nil
	}

	if k == runtime.Int(-3) {
		return nil, false, errWork
	}

	v, err := p.Get(ctx, k)

	return v, err == nil, err
}

func (p *provider) At(ctx context.Context, i runtime.Int) (runtime.Value, error) {
	if p.nextFailure != nil {
		return nil, p.nextFailure
	}

	return p.Get(ctx, i)
}

func (p *provider) LookupAt(ctx context.Context, i runtime.Int) (runtime.Value, bool, error) {
	return p.Lookup(ctx, i)
}

func (p *provider) Set(ctx context.Context, k, v runtime.Value) error {
	opened, err := Acquire(ctx, p.open)
	if err != nil {
		return err
	}

	p.stored = opened
	if p.panicSet {
		panic(errWork)
	}

	return errWork
}

func (p *provider) Clone(ctx context.Context) (runtime.Cloneable, error) {
	v, err := Acquire(ctx, p.open)
	if err != nil {
		return nil, err
	}

	return &provider{Array: runtime.NewArrayWith(v), loan: v}, nil
}

func (p *provider) New(ctx context.Context) (runtime.List, error) {
	v, err := Stage(ctx, p.open)
	if err != nil {
		return nil, err
	}

	p.destination = &provider{Array: runtime.NewArray(0), loan: v}

	return p.destination, nil
}

func (p *provider) Query(ctx context.Context, q runtime.Query) (runtime.List, error) {
	v, err := Acquire(ctx, p.open)
	if err != nil {
		return nil, err
	}

	if q.Expression == "outer" {
		child, err := p.QueryOne(ctx, runtime.Query{})
		if err != nil {
			return nil, err
		}

		return runtime.NewArrayWith(v, child), nil
	}

	return runtime.NewArrayWith(v), nil
}

func (p *provider) QueryOne(ctx context.Context, q runtime.Query) (runtime.Value, error) {
	return runtime.DefaultQueryOne(ctx, q, p.Query)
}

func (p *provider) QueryCount(ctx context.Context, q runtime.Query) (runtime.Int, error) {
	return runtime.DefaultQueryCount(ctx, q, p.Query)
}

func (p *provider) QueryExists(ctx context.Context, q runtime.Query) (runtime.Boolean, error) {
	return runtime.DefaultQueryExists(ctx, q, p.Query)
}

type (
	traversal struct {
		runtime.Value
		source          *provider
		loan, freshRows bool
		cursor          *cursor
	}
	cursor struct {
		parent        *traversal
		reads, closed int
		fault         error
	}
)

func (s *traversal) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if s.loan {
		return s.cursor, nil
	}

	c, _, err := Private(ctx, func(context.Context) (*cursor, func() error, error) {
		s.cursor = &cursor{parent: s}

		return s.cursor, s.cursor.Close, nil
	})

	return c, err
}

func (c *cursor) Next(ctx context.Context) (runtime.Value, runtime.Value, error) {
	if c.closed != 0 {
		return nil, nil, ErrSettled
	}

	if c.reads == 2 {
		return nil, nil, io.EOF
	}

	c.reads++
	if c.fault != nil {
		return nil, nil, c.fault
	}

	if !c.parent.freshRows {
		return runtime.Int(c.reads), runtime.Int(c.reads), nil
	}

	v, err := Acquire(ctx, c.parent.source.open)
	if err != nil {
		return nil, nil, err
	}

	k, err := Acquire(ctx, c.parent.source.open)

	return v, k, err
}

func (c *cursor) Close() error { c.closed++; return nil }
