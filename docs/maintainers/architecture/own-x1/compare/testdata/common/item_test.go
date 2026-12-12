package ownx1_test

import (
	"errors"

	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
)

func (c *counts) acquire(arg fr.Value) *item {
	c.opened++

	it := &item{Int: arg.(fr.Int), c: c}
	c.batch = append(c.batch, it)
	return it
}

func (i *item) Copy() fr.Value { return i }

func (i *item) Close() error {
	if i.done {
		return errors.New("repeated close")
	}

	i.done = true
	i.c.closed++

	return nil
}

// All three current snapshots retire direct ownership on array insertion.
// Assert the actual boundary before supplying the missing caller-side release.
func (c *counts) finish() error {
	for _, v := range c.batch {
		if err := v.Close(); err != nil {
			return err
		}
	}

	clear(c.batch)
	c.batch = c.batch[:0]

	return nil
}
