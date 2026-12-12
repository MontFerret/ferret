package ownx1_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/file"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func plain(t testing.TB, w workload) func(func(runtime.Value)) error {
	return withBoundary(t, w, false)
}

func withBoundary(t testing.TB, w workload, install bool) func(func(runtime.Value)) error {
	t.Helper()

	prog, err := compiler.New(compiler.WithOptimizationLevel(compiler.O1)).Compile(file.NewSource("x1", w.query))
	if err != nil {
		t.Fatal(err)
	}

	fns := runtime.NewFunctionsBuilder()
	fns.A1().Add("FIXEDX", fixed)
	fns.Var().Add("ECHOX", echo)
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunctionsBuilder(fns)})
	if err != nil {
		t.Fatal(err)
	}

	instance := vm.New(prog)

	return func(inspect func(runtime.Value)) error {
		if w.name == "FreshVM" {
			instance = vm.New(prog)
		}

		ctx := context.Background()

		if install {
			b := &batch{}
			defer b.Close()
			ctx = context.WithValue(ctx, batchKey{}, b)
		}

		value, err := instance.Run(ctx, env)
		if err == nil && inspect != nil {
			inspect(value)
		}

		return err
	}
}

func BenchmarkInstalled(b *testing.B) {
	for _, w := range ordinary() {
		b.Run(w.name, func(b *testing.B) {
			run := withBoundary(b, w, true)
			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if err := run(nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
