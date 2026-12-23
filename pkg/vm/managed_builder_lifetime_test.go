package vm

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/rnd"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

// Each registered builder returns a live destination to the host even when
// the only value that reaches the result root is a scalar.
func TestManagedBuilderLifetime(t *testing.T) {
	for _, tc := range []struct {
		expr string
		maps bool
	}{
		{"collections::reverse(@src)", false},
		{"random::shuffle(@src)", false},
		{"object::merge(@src, @right)", true},
		{"object::merge(@sources)", true},
		{"object::merge_deep(@src, @right)", true},
		{"object::merge_deep(@sources)", true},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			var src runtime.Value
			var opened, held runtime.Collection
			var starts, releases int
			release := func() error {
				releases++

				return nil
			}
			if tc.maps {
				src = &constructionMap{runtime.NewObject(), runtime.ManagedDestination(func(context.Context) (runtime.Map, error) {
					starts++
					dst := &builtMap{runtime.NewObject(), release}
					opened = dst

					return dst, nil
				})}
			} else {
				src = &constructionList{runtime.NewArrayWith(runtime.Int(9)), runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
					starts++
					dst := &builtList{runtime.NewArray(1), release}
					opened = dst

					return dst, nil
				})}
			}

			right := runtime.NewObjectWith(map[string]runtime.Value{"extra": runtime.Int(9)})
			env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src),
				WithParam("right", right), WithParam("sources", runtime.NewArrayWith(src, right)),
				WithFunction("savex", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
					held = args[0].(runtime.Collection)

					return runtime.Int(19), nil
				}))
			m := mustNewVM(t, mustCompileAt(t, compiler.Full, "RETURN savex("+tc.expr+")"), WithResourceLimit(1))
			ctx := rnd.WithContext(t.Context(), rnd.NewSeed(42))
			out, err := m.Run(ctx, env)
			requireManaged(t, err)
			defer out.Close()

			requireManaged(t, m.Close())
			if out.Root() != runtime.Int(19) || starts != 1 || held == nil || held != opened || releases != 0 {
				t.Fatalf("root=%v starts=%d held=%T releases=%d", out.Root(), starts, held, releases)
			}

			if tc.maps {
				v, found, err := held.(runtime.Map).Lookup(ctx, runtime.String("extra"))
				if err != nil || !found || v != runtime.Int(9) {
					t.Fatalf("saved map value=%v found=%t err=%v", v, found, err)
				}
			} else if v, err := held.(runtime.List).At(ctx, 0); err != nil || v != runtime.Int(9) {
				t.Fatalf("saved list value=%v err=%v", v, err)
			}

			for range 2 {
				requireManaged(t, out.Close())
				if releases != 1 {
					t.Fatalf("destination released %d times", releases)
				}
			}
		})
	}
}
