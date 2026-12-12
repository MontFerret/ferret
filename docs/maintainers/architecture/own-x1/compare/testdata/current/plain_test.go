package ownx1_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func plain(t testing.TB, w workload) func(func(runtime.Value)) error {
	t.Helper()

	c, err := compiler.New(compiler.WithOptimizationLevel(compiler.Full))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	p, err := c.Compile(ctx, source.New("x1", w.query))
	if err != nil {
		t.Fatal(err)
	}

	fns := runtime.NewFunctionsBuilder()
	fns.A1().Add("FIXEDX", func(ctx runtime.CallContext, v runtime.Value) (runtime.Value, error) {
		return fixed(ctx, v)
	})
	fns.Var().Add("ECHOX", func(ctx runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
		return echo(ctx, args...)
	})
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsBuilder(fns)})
	if err != nil {
		t.Fatal(err)
	}

	instance, err := vm.New(p)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := instance.Close(); err != nil {
			t.Error(err)
		}
	})

	return func(inspect func(runtime.Value)) error {
		m := instance

		if w.name == "FreshVM" {
			fresh, err := vm.New(p)
			if err != nil {
				return err
			}

			m = fresh
		}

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

		if w.name == "FreshVM" {
			return m.Close()
		}

		return nil
	}
}
