package ownx1_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func handles(t testing.TB, n int, c *counts) func(func(fr.Value)) error {
	t.Helper()

	compilerX, err := compiler.New(compiler.WithOptimizationLevel(compiler.Full))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	query := fmt.Sprintf("RETURN (FOR i IN 1..%d RETURN [OPENX(i)])", n)
	p, err := compilerX.Compile(ctx, source.New("items", query))
	if err != nil {
		t.Fatal(err)
	}

	fns := fr.NewFunctionsBuilder()
	fns.A1().Add("OPENX", func(_ fr.CallContext, v fr.Value) (fr.Value, error) {
		return c.acquire(v), nil
	})
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsBuilder(fns)})
	if err != nil {
		t.Fatal(err)
	}

	m, err := vm.New(p)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	})

	return func(inspect func(fr.Value)) error {
		r, err := m.Run(ctx, env)
		if err != nil {
			return err
		}

		if inspect != nil {
			inspect(r.Root())
		}

		if err := r.Close(); err != nil {
			return err
		}
		return c.finish()
	}
}
