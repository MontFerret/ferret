package vm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

// A failed rollback belongs after the work and outside the argument error.
// In list form the argument is the list, and the diagnostic names the item.
func TestManagedConstructionMergeDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		query, argument string
		position        int
		cancelOpen      bool
	}{
		{"RETURN object::merge(@src, @bad)", "@bad", 1, false},
		{"RETURN merge_recursive(@sources)", "@sources", 0, false},
		{"RETURN object::merge_deep(@src)", "@src", 0, true},
	} {
		t.Run(tc.argument, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				work, rollback := errors.New("failed read"), errors.New("failed rollback")
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				closes := 0
				src := &constructionMap{
					Map: runtime.NewObject(),
					grant: runtime.ManagedDestination(func(context.Context) (runtime.Map, error) {
						if tc.cancelOpen {
							cancel(work)
						}

						return &builtMap{runtime.NewObject(), func() error {
							closes++

							return rollback
						}}, nil
					}),
				}
				bad := &failedMergeSource{runtime.NewObject(), work}
				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src),
					WithParam("bad", bad), WithParam("sources", runtime.NewArrayWith(src, bad)))
				m := mustNewVM(t, mustCompileAt(t, level, tc.query), WithResourceLimit(1), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { t.Errorf("assigned error reported: %v", err) }))
				out, err := m.Run(ctx, env)
				requireManaged(t, m.Close())

				want := []error{work, rollback}
				if tc.cancelOpen {
					want = []error{context.Canceled, work, rollback}
				}

				var diag *RuntimeError
				if out != nil || !errors.As(err, &diag) || !slices.Equal(traversalCauses(err), want) || closes != 1 {
					t.Fatalf("out=%v error=%v causes=%v closes=%d", out, err, traversalCauses(err), closes)
				}

				pos, ok, cause := runtime.InvalidArgumentDetails(err)
				if !ok || pos != tc.position || !errors.Is(cause, work) || errors.Is(cause, rollback) {
					t.Fatalf("argument=%d found=%t cause=%v error=%v", pos, ok, cause, err)
				}

				if tc.argument == "@sources" && !strings.Contains(cause.Error(), "item 1") {
					t.Fatalf("missing source item: %v", cause)
				}

				start := strings.Index(tc.query, tc.argument)
				if len(diag.Spans) == 0 || diag.Spans[0].Span.Start != start || diag.Spans[0].Span.End != start+len(tc.argument) {
					t.Fatalf("spans=%v, want %s at %d", diag.Spans, tc.argument, start)
				}
			})
		})
	}
}

// A full account refuses the open before the first source acts. The refusal
// belongs to the call, as for reverse, and stays catchable by the fallback.
func TestManagedConstructionMergeRefusal(t *testing.T) {
	for _, tc := range []struct{ query, call string }{
		{"RETURN object::merge(holdx(@m))", "object::merge"},
		{"RETURN merge_recursive([holdx(@m)])", "merge_recursive"},
	} {
		t.Run(tc.call, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				opens := 0
				src := &constructionMap{
					Map: runtime.NewObject(),
					grant: runtime.ManagedDestination(func(context.Context) (runtime.Map, error) {
						opens++

						return &builtMap{runtime.NewObject(), func() error { return nil }}, nil
					}),
				}
				var held slotProbe
				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("m", src),
					WithFunction("holdx", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
						return args[0], held.acquire(ctx)
					}))

				m := mustNewVM(t, mustCompileAt(t, level, tc.query), WithResourceLimit(1), WithPanicPolicy(policy))
				out, err := m.Run(t.Context(), env)
				requireManaged(t, m.Close())

				var diag *RuntimeError
				if out != nil || !errors.As(err, &diag) || !errors.Is(err, sdk.ErrResourceLimit) || opens != 0 {
					t.Fatalf("out=%v error=%v opens=%d", out, err, opens)
				}

				if pos, ok, _ := runtime.InvalidArgumentDetails(err); ok {
					t.Fatalf("refusal attributed to argument %d: %v", pos, err)
				}

				start := strings.Index(tc.query, tc.call)
				if len(diag.Spans) == 0 || diag.Spans[0].Span.Start != start {
					t.Fatalf("spans=%v, want %s at %d", diag.Spans, tc.call, start)
				}

				m = mustNewVM(t, mustCompileAt(t, level, tc.query+" ON ERROR RETURN 1"), WithResourceLimit(1), WithPanicPolicy(policy))
				fallback := mustRunResult(t, m, env)
				if fallback.Root() != runtime.Int(1) || opens != 0 {
					t.Fatalf("fallback=%v opens=%d", fallback.Root(), opens)
				}

				requireManaged(t, fallback.Close())
				requireManaged(t, m.Close())
				if held.starts != 2 || held.releases != 2 {
					t.Fatalf("host slots=%+v", held)
				}
			})
		})
	}
}

// Neither mutable operation constructs a destination. The maps have invalid
// grants, the target keeps its identity, and the host can spend the only slot.
func TestManagedConstructionMutable(t *testing.T) {
	for _, name := range []string{"merge", "merge_deep"} {
		t.Run(name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				dst := &constructionMap{Map: runtime.NewObjectWith(map[string]runtime.Value{"k": runtime.Int(1)})}
				src := &constructionMap{Map: runtime.NewObjectWith(map[string]runtime.Value{"k": runtime.Int(2)})}
				var probe slotProbe
				env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("dst", dst), WithParam("src", src),
					WithFunction("keepx", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
						return args[0], probe.acquire(ctx)
					}))
				query := "RETURN keepx(object::mut::" + name + "(@dst, @src))"
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy))
				out := mustRunResult(t, m, env)
				if out.Root() != dst {
					t.Fatal("mutable merge replaced its target")
				}

				requireManaged(t, out.Close())
				requireManaged(t, m.Close())
				value, found, err := dst.Lookup(t.Context(), runtime.String("k"))
				if err != nil || !found || value != runtime.Int(2) || probe.starts != 1 || probe.releases != 1 {
					t.Fatalf("value=%v found=%t error=%v probe=%+v", value, found, err, probe)
				}
			})
		})
	}
}
