package ownx1_test

import (
	"context"
	"errors"

	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	factory struct {
		source
		mode   string
		caller *batch
	}
	trial struct {
		f       *factory
		machine *vm.VM
		env     *vm.Environment
	}
)

func (f *factory) make(ctx context.Context, _ fr.Value) (fr.Value, error) {
	l, err := f.acquire()
	if err != nil {
		return nil, err
	}

	if f.mode == "Local" {
		defer l.Close() // The counter-only closer cannot fail on first use.

		return fr.True, nil
	}

	b := f.caller

	if f.mode == "Scope" {
		b, _ = ctx.Value(batchKey{}).(*batch)
	}

	if b == nil || b.add(l) != nil {
		return nil, errors.Join(errUnavailable, l.Close())
	}

	return l, nil
}

// Bracket execution and optional synchronous use, even on failure.
func (x *trial) run(consume func(fr.Value) error) (err error) {
	b := &batch{}
	ctx := context.Background()

	if x.f.mode == "Scope" {
		ctx = context.WithValue(ctx, batchKey{}, b)
	} else if x.f.mode == "Caller" {
		x.f.caller = b
	}

	defer func() {
		x.f.caller = nil

		if closeErr := b.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	v, err := x.machine.Run(ctx, x.env)
	if err == nil && consume != nil {
		err = consume(v)
	}

	return err
}
