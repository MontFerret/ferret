package vm_test

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// Both loans are declared so the old and new paths do the same work. A
// private scan passes its callback's request into a second, short count.
func BenchmarkOwnershipNestedTraversal(b *testing.B) {
	ctx := context.Background()
	outer := &traversalBenchSource{Value: runtime.String("outer"), values: []runtime.Value{runtime.True}}
	inner := &traversalBenchSource{Value: runtime.String("inner"), values: make([]runtime.Value, 8)}
	outer.loan.source = outer
	inner.loan.source = inner
	for i := range inner.values {
		inner.values[i] = runtime.Int(i)
	}

	call := vm.WithFunction("nestedx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
		var n runtime.Value
		err := sdk.WithPrivate(ctx, func(private context.Context) error {
			return runtime.ForEach(private, outer, func(request context.Context, _, _ runtime.Value) (runtime.Boolean, error) {
				var err error
				n, err = collections.Count(request, inner)

				return true, err
			})
		})

		return n, err
	})
	c, err := compiler.New(compiler.WithOptimizationLevel(compiler.Full))
	if err != nil {
		b.Fatal(err)
	}
	p, err := c.Compile(ctx, source.NewAnonymous("RETURN nestedx()"))
	if err != nil {
		b.Fatal(err)
	}
	m, err := vm.NewWith(p, vm.WithResourceLimit(1))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := m.Close(); err != nil {
			b.Error(err)
		}
	})
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{call})
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		out, err := m.Run(ctx, env)
		if err != nil {
			b.Fatal(err)
		}
		if out.Root() != runtime.Int(8) {
			b.Fatalf("count=%v", out.Root())
		}
		if err := out.Close(); err != nil {
			b.Fatal(err)
		}
	}
	for _, src := range []*traversalBenchSource{outer, inner} {
		if src.grants != b.N || src.reads != b.N*(len(src.values)+1) || src.starts != 0 || src.releases != 0 {
			b.Fatalf("unexpected work for %s: %+v", src.String(), src)
		}
	}
}
