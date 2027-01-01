package vm_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func BenchmarkOwnershipFixedManaged(b *testing.B) {
	benchmarkFixedRaw(b, vm.WithResourceLimit(3))
}

func BenchmarkOwnershipPublication(b *testing.B) {
	ctx := context.Background()
	c, err := compiler.New()
	if err != nil {
		b.Fatal(err)
	}

	program, err := c.Compile(ctx, source.NewAnonymous("RETURN publishx()"))
	if err != nil {
		b.Fatal(err)
	}

	m, err := vm.NewWith(program, vm.WithResourceLimit(3))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := m.Close(); err != nil {
			b.Error(err)
		}
	})

	var starts, releases int
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("publishx",
		func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
			return sdk.Acquire(ctx, func(context.Context) (runtime.Int, func() error, error) {
				starts++

				return 18, func() error {
					releases++

					return nil
				}, nil
			})
		})})
	if err != nil {
		b.Fatal(err)
	}

	run := func() {
		out, err := m.Run(ctx, env)
		if err != nil || out.Root() != runtime.Int(18) || starts != releases+1 {
			b.Fatalf("run=%v, err=%v, starts=%d, releases=%d", out.Root(), err, starts, releases)
		}

		if err := out.Close(); err != nil || releases != starts {
			b.Fatalf("close=%v, starts=%d, releases=%d", err, starts, releases)
		}
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
	if starts != b.N+1 {
		b.Fatalf("starts=%d, want %d", starts, b.N+1)
	}
}
