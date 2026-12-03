package vm_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/exec"
)

func runCollectSpecs(t *testing.T, cases []spec.Spec, opts ...vm.EnvironmentOption) {
	t.Helper()
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		exec.RunSpecsWith(t, "VM/"+level.String(), mustNewCompiler(t, compiler.WithOptimizationLevel(level)), cases, opts...)
	}
}

func TestCollectScope(t *testing.T) {
	runCollectSpecs(t, []spec.Spec{
		exec.Items("RETURN FOR i IN [1,2] { COLLECT g = i SORT g RETURN g }", 1, 2),
		exec.Items("RETURN FOR i IN [1] { COLLECT g = i LET i = g + 10 RETURN i }", 11),
		exec.Items("LET i = 42 RETURN FOR i IN [1,2] { COLLECT g = i SORT g RETURN [g,i] }", []any{1, 42}, []any{2, 42}),
		exec.Items("RETURN FOR i IN [7] { RETURN FOR i IN [1] { COLLECT g = i RETURN [g,i] } }", []any{[]any{1, 7}}),
		exec.Items("LET i = 9 FUNC f() { RETURN FOR i IN [1] { COLLECT g = i RETURN i } } RETURN f()", 9),
		exec.Items("RETURN FOR i IN [1,1,2] { COLLECT g = i COLLECT k = g WITH COUNT INTO n SORT k RETURN [k,n] }", []any{1, 1}, []any{2, 1}),
		exec.Items("RETURN FOR {x} IN [{x:2},{x:1}] { LET y = x + 10 SORT y COLLECT g = y % 2 AGGREGATE total = SUM(y) INTO rows = x SORT g RETURN [g,total,rows] }", []any{0, 12, []any{2}}, []any{1, 11, []any{1}}),
		exec.Items("RETURN FOR i WHILE i < 2 { COLLECT g = i WITH COUNT INTO n SORT g RETURN [g,n] }", []any{0, 1}, []any{1, 1}),
		exec.Items("VAR i = 9 FUNC f() { RETURN FOR i IN [1] { COLLECT g = i i += 1 RETURN i } } LET rows = f() RETURN [rows,i]", []any{10}, 10),
		exec.Items("LET x = 13 FUNC f() { RETURN FOR i IN [1] { COLLECT g = 1 INTO rows KEEP x RETURN rows } } RETURN f()", []any{map[string]any{"x": 13}}),
		exec.Items("VAR i = 9 RETURN FOR i IN [1] { COLLECT g = i SORT g LET i = g + 10 RETURN i }", 11),
		exec.Items("VAR i = 9 RETURN FOR i IN [1] { COLLECT g = i SORT g SORT g COLLECT k = 1 INTO rows RETURN rows }", []any{map[string]any{"g": 1}}),
		exec.Items("VAR i = 9 RETURN FOR i IN [1] { COLLECT g = i SORT g COLLECT k = 1 INTO rows KEEP g, i RETURN rows }", []any{map[string]any{"g": 1, "i": 9}}),
		exec.Items("VAR i = 9 FUNC readOuter() => i RETURN FOR r IN [1,2] { COLLECT g = r i = g * 10 SORT g LET i = 17 SORT g RETURN [i,readOuter()] }", []any{17, 10}, []any{17, 20}),
		exec.Items("VAR i = 9 RETURN FOR i IN [1] { COLLECT g = i SORT g LET i = 17 RETURN (FOR h IN [1] { SORT h RETURN i }) }", []any{17}),
		exec.Items("VAR i = 0 FUNC f() { FUNC readOuter() => i RETURN FOR i IN [2,1] { COLLECT g = i i = g * 10 SORT g LET i = 17 SORT g RETURN (FOR h IN [1] { SORT h RETURN [i,readOuter()] }) } } RETURN f()", []any{[]any{17, 10}}, []any{[]any{17, 20}}),
		exec.Items("LET i = [2,1] RETURN FOR i IN i { COLLECT g = i SORT g RETURN [g,i] }", []any{1, []any{2, 1}}, []any{2, []any{2, 1}}),
		exec.Items("VAR i = {a:1,b:2} FUNC f() { RETURN FOR i IN [1] { COLLECT g = i DELETE i.a RETURN g } } LET rows = f() RETURN [rows,i]", []any{1}, map[string]any{"b": 2}),
		exec.Items("VAR x = 32 RETURN FOR i IN [1] { SORT i COLLECT x = i RETURN x }", 1),
		exec.Items("RETURN FOR LENGTH IN [1] { COLLECT g = LENGTH RETURN LENGTH([g]) }", 1),
		exec.Items("RETURN FOR i IN [1] { LET n = LENGTH([i]) COLLECT LENGTH = n RETURN LENGTH }", 1),
		exec.Items("RETURN FOR i IN [] { COLLECT g = i RETURN g }"),
	})
}

func TestCollectScopeProjectedResources(t *testing.T) {
	const query = "RETURN FOR i IN 1..3 { LET h = RESOURCE(i) COLLECT g = 7 INTO hs = h RETURN [g, hs] }"
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			var closed [3]atomic.Int32
			program, err := spec.Compile(query, level)
			if err != nil {
				t.Fatal(err)
			}
			instance, err := vm.New(program)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := instance.Close(); err != nil {
					t.Fatal(err)
				}
			})
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("RESOURCE", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
				id := args[0].(runtime.Int)
				return newBodyCompletionResource(uint64(id), &closed[id-1]), nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			out, err := instance.Run(t.Context(), env)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := out.Close(); err != nil {
					t.Fatal(err)
				}
			})
			group := collectArrayItems(t, out.Root(), 1)
			pair := collectArrayItems(t, group[0], 2)
			if pair[0] != runtime.Int(7) {
				t.Fatalf("group key = %T(%v), want Int(7)", pair[0], pair[0])
			}
			items := collectArrayItems(t, pair[1], 3)
			for idx, item := range items {
				res, ok := item.(*bodyCompletionResource)
				if !ok || res.id != uint64(idx+1) || res.closeCount.Load() != 0 {
					t.Fatalf("projected resource %d = %v", idx+1, item)
				}
				out.AdoptValue(res)
			}
			if err := out.Close(); err != nil {
				t.Fatal(err)
			}
			for idx := range closed {
				if count := closed[idx].Load(); count != 1 {
					t.Fatalf("resource %d closed %d times", idx+1, count)
				}
			}
		})
	}
}

func collectArrayItems(t *testing.T, value runtime.Value, want int) []runtime.Value {
	t.Helper()
	arr, ok := value.(runtime.List)
	if !ok {
		t.Fatalf("got %T, want list", value)
	}
	size, err := arr.Length(t.Context())
	if err != nil || int(size) != want {
		t.Fatalf("array size = %d, error %v, want %d", size, err, want)
	}
	items := make([]runtime.Value, want)
	for i := range items {
		items[i], err = arr.At(t.Context(), runtime.Int(i))
		if err != nil {
			t.Fatal(err)
		}
	}
	return items
}
