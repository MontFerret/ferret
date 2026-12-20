package vm

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

// BenchmarkOwnershipConstruction includes a complete execution, output checks
// and disposal. Fresh measures the opt-in path with one charge per result.
func BenchmarkOwnershipConstruction(b *testing.B) {
	for _, path := range []struct {
		name           string
		managed, fresh bool
	}{
		{"Plain/Default", false, false},
		{"Plain/Managed", true, false},
		{"Fresh/Managed", true, true},
	} {
		for _, op := range []struct {
			name, query string
			maps        bool
		}{
			{"Reverse", "RETURN collections::reverse(@src)", false},
			{"Shuffle", "RETURN random::shuffle(@src)", false},
			{"Merge", "RETURN object::merge(@src, @right)", true},
			{"Deep", "RETURN object::merge_deep(@src, @right)", true},
		} {
			for _, size := range []int{4, 256} {
				b.Run(fmt.Sprintf("%s/%s/n=%d", path.name, op.name, size), func(b *testing.B) {
					ctx := rnd.WithContext(b.Context(), rnd.NewSeed(42))
					prog := mustCompileAt(b, compiler.Full, op.query)

					var opts []Option
					if path.managed {
						opts = append(opts, WithResourceLimit(1))
					}

					m, err := NewWith(prog, opts...)
					requireManaged(b, err)

					b.Cleanup(func() {
						requireManaged(b, m.Close())
					})

					releases := 0
					var release func() error
					if path.fresh {
						release = func() error {
							releases++

							return nil
						}
					}

					input := constructionInput(op.maps, size, release)
					right := runtime.NewObjectWith(map[string]runtime.Value{"branch": runtime.NewObjectWith(map[string]runtime.Value{"right": runtime.Int(2)})})
					env, err := NewEnvironment([]EnvironmentOption{
						WithNamespace(stdlib.New()), WithParam("src", input), WithParam("right", right),
					})
					requireManaged(b, err)

					run := func() {
						out, err := m.Run(ctx, env)
						if err != nil {
							b.Fatal(err)
						}

						checkConstructionOutput(b, ctx, out.Root(), op.name, runtime.Int(size))
						if err := out.Close(); err != nil {
							b.Fatal(err)
						}
					}

					run()
					b.ReportAllocs()
					for b.Loop() {
						run()
					}

					if path.fresh && releases != b.N+1 {
						b.Fatalf("releases = %d, want %d", releases, b.N+1)
					}
				})
			}
		}
	}
}

func constructionInput(maps bool, size int, release func() error) runtime.Value {
	if maps {
		values := map[string]runtime.Value{"branch": runtime.NewObjectWith(map[string]runtime.Value{"left": runtime.Int(1)})}
		for i := 1; i < size; i++ {
			values[strconv.Itoa(i)] = runtime.Int(i)
		}

		src := runtime.NewObjectWith(values)
		if release == nil {
			return src
		}

		return &constructionMap{src, runtime.ManagedDestination(func(context.Context) (runtime.Map, error) {
			return &builtMap{runtime.NewObject(), release}, nil
		})}
	}

	values := make([]runtime.Value, size)
	for i := range values {
		values[i] = runtime.Int(i)
	}

	src := runtime.NewArrayWith(values...)
	if release == nil {
		return src
	}

	return &constructionList{src, runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
		return &builtList{runtime.NewArray(size), release}, nil
	})}
}

func checkConstructionOutput(b *testing.B, ctx context.Context, root runtime.Value, op string, size runtime.Int) {
	n, err := root.(runtime.Collection).Length(ctx)
	if err != nil || n != size {
		b.Fatalf("length = %d, %v", n, err)
	}

	if list, ok := root.(runtime.List); ok {
		first, err := list.At(ctx, 0)
		if err != nil || first.(runtime.Int) < 0 || first.(runtime.Int) >= n || op == "Reverse" && first != n-1 {
			b.Fatalf("first = %v, %v", first, err)
		}

		return
	}

	branch, ok, err := root.(runtime.Map).Lookup(ctx, runtime.String("branch"))
	if err != nil || !ok {
		b.Fatalf("branch = %v, %v", branch, err)
	}

	right, found, err := branch.(runtime.Map).Lookup(ctx, runtime.String("right"))
	if err != nil || !found || right != runtime.Int(2) {
		b.Fatalf("right = %v, %v, %v", right, found, err)
	}

	left, found, err := branch.(runtime.Map).Lookup(ctx, runtime.String("left"))
	if err != nil || found != (op == "Deep") || found && left != runtime.Int(1) {
		b.Fatalf("left = %v, %v, %v", left, found, err)
	}
}
