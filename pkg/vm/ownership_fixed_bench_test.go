package vm_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func BenchmarkOwnershipFixedRaw(b *testing.B) {
	benchmarkFixedRaw(b)
}

func benchmarkFixedRaw(b *testing.B, opts ...vm.Option) {
	ctx := context.Background()
	c, err := compiler.New()
	if err != nil {
		b.Fatal(err)
	}
	p, err := c.Compile(ctx, source.NewAnonymous("RETURN @groups + 1"))
	if err != nil {
		b.Fatal(err)
	}
	m, err := vm.NewWith(p, opts...)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := m.Close(); err != nil {
			b.Error(err)
		}
	})
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithNamespace(stdlib.New()), vm.WithParam("groups", runtime.Int(17))})
	if err != nil {
		b.Fatal(err)
	}
	run := func() {
		out, err := m.Run(ctx, env)
		if err != nil {
			b.Fatal(err)
		}
		if out.Root() != runtime.Int(18) {
			b.Fatal("wrong root")
		}
		if err := out.Close(); err != nil {
			b.Fatal(err)
		}
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}
