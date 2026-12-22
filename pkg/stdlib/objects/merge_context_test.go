package objects_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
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

// A derived host request has lost collection authority. That refusal belongs
// to the call in both argument forms. An opener failure still belongs to the
// first source.
func TestMergeAdmissionAttribution(t *testing.T) {
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}

	ctx := invocation.Isolate(t.Context())
	permit := owner.PermitContext(ctx)
	derived := context.WithValue(invocation.BindExecution(ctx, permit, nil), mergeContextKey{}, 42)
	opens := 0
	failed := errors.New("open failed")
	refused := &declaredMergeSource{runtime.NewObject(), func(context.Context) (runtime.Map, error) {
		opens++

		return runtime.NewObject(), nil
	}}
	broken := &declaredMergeSource{runtime.NewObject(), func(context.Context) (runtime.Map, error) {
		return nil, failed
	}}

	for name, merge := range map[string]runtime.Function{"merge": objects.Merge, "deep": objects.MergeDeep} {
		for _, list := range []bool{false, true} {
			call := func(c context.Context, src runtime.Value) (runtime.Value, error) {
				if list {
					return merge(c, runtime.NewArrayWith(src))
				}

				return merge(c, src)
			}

			out, err := call(derived, refused)
			if out != runtime.None || !errors.Is(err, runtime.ErrOwnershipUnavailable) || opens != 0 {
				t.Fatalf("%s list=%t: out=%v err=%v opens=%d", name, list, out, err, opens)
			}

			if pos, ok, _ := runtime.InvalidArgumentDetails(err); ok {
				t.Fatalf("%s list=%t: refusal attributed to argument %d: %v", name, list, pos, err)
			}

			out, err = call(context.Background(), broken)
			pos, ok, cause := runtime.InvalidArgumentDetails(err)
			if out != runtime.None || !ok || pos != 0 || !errors.Is(cause, failed) {
				t.Fatalf("%s list=%t: out=%v argument=%d found=%t err=%v", name, list, out, pos, ok, err)
			}
		}
	}

	permit.Seal()
	if err := owner.Drain(); err != nil {
		t.Fatal(err)
	}
}

func TestMergeNewErrorAttribution(t *testing.T) {
	_, denied := sdk.Acquire(t.Context(), func(context.Context) (int, func() error, error) {
		t.Fatal("standalone SDK acquisition unexpectedly started")

		return 0, nil, nil
	})
	if !errors.Is(denied, sdk.ErrMissingAuthority) {
		t.Fatalf("expected SDK denial, got %v", denied)
	}

	for name, work := range map[string]error{
		"wrapped denial": fmt.Errorf("loading backend metadata: %w", denied),
		"joined limit":   errors.Join(errors.New("backend failed"), runtime.ErrAcquisitionLimit),
		"ordinary":       errors.New("backend failed"),
	} {
		for mergeName, merge := range map[string]runtime.Function{"merge": objects.Merge, "deep": objects.MergeDeep} {
			for _, list := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/list=%t", name, mergeName, list), func(t *testing.T) {
					src := &configuredMap{Object: runtime.NewObject(), newErr: work}
					var arg runtime.Value = src
					if list {
						arg = runtime.NewArrayWith(src)
					}

					out, err := merge(t.Context(), arg)
					pos, ok, cause := runtime.InvalidArgumentDetails(err)
					if out != runtime.None || src.creations != 1 || !ok || pos != 0 || !errors.Is(cause, work) {
						t.Fatalf("out=%v opens=%d argument=%d found=%t err=%v", out, src.creations, pos, ok, err)
					}

					if list && !strings.Contains(cause.Error(), "item 0") {
						t.Fatalf("missing item 0: %v", cause)
					}
				})
			}
		}
	}
}
