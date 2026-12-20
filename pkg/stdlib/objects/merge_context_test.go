package objects_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/objects"
)

// A host traversal may supply its own context to the visitor. Even if it
// wraps a saved registered call, the next implicit callback has no permit.
func TestMergeConstructionRequest(t *testing.T) {
	for name, merge := range map[string]runtime.Function{"merge": objects.Merge, "deep": objects.MergeDeep} {
		t.Run(name, func(t *testing.T) {
			owner, err := ownership.NewExecution(1)
			if err != nil {
				t.Fatal(err)
			}

			ctx := invocation.Isolate(t.Context())
			permit := owner.PermitContext(ctx)
			host := invocation.BindExecution(ctx, permit, nil)
			var visits []string
			inspect := func(op string, want any) func(context.Context) {
				return func(c context.Context) {
					visits = append(visits, op)
					if _, _, err := invocation.Authority(c); !errors.Is(err, ownership.ErrMissing) || c.Value(mergeContextKey{}) != want || c.Done() != ctx.Done() {
						t.Errorf("%s: authority=%v value=%v", op, err, c.Value(mergeContextKey{}))
					}
				}
			}

			src := &configuredMap{Object: runtime.NewObject()}
			src.onForEach = func(c context.Context, visit runtime.KeyReadablePredicate) error {
				inspect("traverse", nil)(c)
				value := &mergeCloneProbe{runtime.Int(1), inspect("clone", 42)}
				_, err := visit(context.WithValue(host, mergeContextKey{}, 42), value, runtime.String("k"))

				return err
			}
			src.onNew = func(dst *configuredMap) {
				dst.onSet = func(c context.Context, k, v runtime.Value) error {
					inspect("set", 42)(c)

					return dst.Object.Set(c, k, v)
				}
			}
			args := &mergeSourceList{runtime.NewArrayWith(src), inspect("normalize", nil)}
			result, err := merge(host, args)
			if err != nil || result != src.created || !slices.Equal(visits, []string{"normalize", "traverse", "clone", "set"}) {
				t.Fatalf("merge=%T error=%v visits=%v", result, err, visits)
			}

			if err := src.created.Close(); err != nil {
				t.Fatal(err)
			}

			permit.Seal()
			if err := owner.Drain(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
