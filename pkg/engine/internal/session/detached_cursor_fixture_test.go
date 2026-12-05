package session

import (
	"context"
	"io"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// grantIterable declares its cursor grant and records legacy traversals.
	grantIterable struct {
		runtime.Value
		grant    func(ctx context.Context) (runtime.CursorGrant, error)
		iterates int
	}

	// countedCursor yields one item and records its reads and releases.
	countedCursor struct {
		item   runtime.Value
		nexts  int
		closes int
	}
)

func (v *grantIterable) Iterate(context.Context) (runtime.Iterator, error) {
	v.iterates++

	return &countedCursor{item: runtime.String("legacy")}, nil
}

func (v *grantIterable) CursorGrant(ctx context.Context) (runtime.CursorGrant, error) {
	return v.grant(ctx)
}

func (c *countedCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	c.nexts++
	if c.nexts > 1 {
		return runtime.None, runtime.None, io.EOF
	}

	return c.item, runtime.None, nil
}

func (c *countedCursor) Close() error {
	c.closes++

	return nil
}

// rowCursor is a fresh closable cursor over fixed rows.
type rowCursor struct {
	rows []runtime.Value
	pos  int
}

func (c *rowCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if c.pos >= len(c.rows) {
		return runtime.None, runtime.None, io.EOF
	}

	c.pos++

	return c.rows[c.pos-1], runtime.None, nil
}

func (c *rowCursor) Close() error { return nil }
