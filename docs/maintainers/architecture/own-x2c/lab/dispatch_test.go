package lab

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestSDK(t *testing.T) {
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctions(library(t))})
	must(t, err)
	m := machine(t, "RETURN [PICK(),PICK(1),PICK(1,2),PICK(1,2,3),PICK(1,2,3,4),PICK(1,2,3,4,5)]")
	out, err := Run(t.Context(), 1, nil, func(ctx context.Context) error {
		raw, err := m.Run(ctx, env)
		if err != nil {
			return err
		}

		defer func() { must(t, raw.Close()) }()
		for i := range 6 {
			v, err := raw.Root().(runtime.IndexReadable).At(ctx, runtime.Int(i))
			must(t, err)
			if v != runtime.Int(i) {
				t.Fatal(i, v)
			}
		}

		return nil
	})
	must(t, err)
	if out.book != nil {
		t.Fatal("eager ledger")
	}

	must(t, out.Close())
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func machine(t testing.TB, query string) *vm.VM {
	t.Helper()
	c, err := compiler.New()
	must(t, err)
	p, err := c.Compile(t.Context(), source.NewAnonymous(query))
	must(t, err)
	m, err := vm.New(p)
	must(t, err)
	t.Cleanup(func() { must(t, m.Close()) })

	return m
}

func identity(_ context.Context, i runtime.Int) (runtime.Int, error) { return i, nil }

func library(t testing.TB) *runtime.Functions {
	l := runtime.NewLibrary()
	must(t, sdk.RegisterFunctions(l,
		sdk.Func("pick", sdk.Bind0(func(context.Context) (runtime.Int, error) { return 0, nil })),
		sdk.Func("pick", sdk.Bind1(identity)),
		sdk.Func("pick", sdk.Bind2(func(context.Context, runtime.Int, runtime.Int) (runtime.Int, error) { return 2, nil })),
		sdk.Func("pick", sdk.Bind3(func(context.Context, runtime.Int, runtime.Int, runtime.Int) (runtime.Int, error) { return 3, nil })),
		sdk.Func("pick", sdk.Bind4(func(context.Context, runtime.Int, runtime.Int, runtime.Int, runtime.Int) (runtime.Int, error) {
			return 4, nil
		})),
		sdk.Func("pick", sdk.Bind(func(_ context.Context, x ...runtime.Int) (runtime.Int, error) { return runtime.Int(len(x)), nil }))))
	funcs, err := l.Build()
	must(t, err)

	return funcs
}
