package ownx1_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	fr "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func handles(t testing.TB, n int, c *counts) func(func(fr.Value)) error {
	t.Helper()

	compilerX := compiler.New(compiler.WithOptimizationLevel(compiler.O1))
	ctx := context.Background()
	query := fmt.Sprintf("RETURN (FOR i IN 1..%d RETURN [OPENX(i)])", n)
	p, err := compilerX.Compile(file.NewSource("items", query))
	if err != nil {
		t.Fatal(err)
	}

	fns := fr.NewFunctionsBuilder()
	fns.A1().Add("OPENX", func(_ context.Context, v fr.Value) (fr.Value, error) {
		return c.acquire(v), nil
	})
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsBuilder(fns)})
	if err != nil {
		t.Fatal(err)
	}

	m := vm.New(p)
	return func(inspect func(fr.Value)) error {
		v, err := m.Run(ctx, env)
		if err != nil {
			return err
		}

		if inspect != nil {
			inspect(v)
		}

		return c.finish()
	}
}
