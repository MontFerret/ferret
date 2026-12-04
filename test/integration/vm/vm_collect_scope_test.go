package vm_test

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestCollectScope(t *testing.T) {
	runSpecsAtAllLevels(t, []spec.Spec{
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

func TestCollectScopeSortSnapshots(t *testing.T) {
	runSpecsAtAllLevels(t, []spec.Spec{
		exec.JSON(`
VAR x = 0
FUNC set(v) { x = v }
FUNC get() => x
RETURN FOR i IN [0] {
  LET x = 9
  RETURN (FOR j IN [2,1] { set(j) SORT j RETURN get() })
}`, `[[1,2]]`, "A nested SORT preserves the shadowed global capture"),
		exec.JSON(`
FUNC run() {
  VAR x = 0
  FUNC set(v) { x = v }
  FUNC get() => x
  RETURN FOR i IN [0] {
    LET x = 9
    RETURN (FOR j IN [2,1] { set(j) SORT j DESC SORT j RETURN [x,get()] })
  }
}
RETURN run()`, `[[[9,1],[9,2]]]`, "Repeated sorts preserve both the nearer name and the hidden local capture"),
		exec.JSON(`VAR x = 0 RETURN FOR r IN [1] { SORT r x = 5 COLLECT WITH COUNT INTO n RETURN [n,x] }`,
			`[[1,5]]`, "A count sees writes made in the sorted row"),
		exec.JSON(`VAR x = 0 RETURN FOR r IN [1] { SORT r x = 5 COLLECT AGGREGATE n = SUM(r) RETURN [n,x] }`,
			`[[1,5]]`, "A global aggregate sees writes made in the sorted row"),
		exec.JSON(`VAR x = 7 RETURN FOR r IN [2,1] { SORT r x = r * 10 FILTER r < 2 COLLECT WITH COUNT INTO n RETURN [n,x] }`,
			`[[1,20]]`, "The snapshot includes writes from the last sorted row even when it is filtered"),
		exec.JSON(`VAR x = 7 RETURN FOR r IN [] { SORT r x = 5 COLLECT WITH COUNT INTO n RETURN [n,x] }`,
			`[[0,7]]`, "An empty sort initializes the register-backed snapshot"),
		exec.JSON(`
VAR x = 7
FUNC set(v) { x = v }
FUNC get() => x
LET rows = (FOR r IN [] { SORT r COLLECT WITH COUNT INTO n set(get() + 5) RETURN [n,x,get()] })
RETURN [rows,x,get()]`, `[[[0,12,12]],7,7]`, "An empty sort initializes an independent cell"),
		exec.JSON(`
VAR x = 0
LET rows = (FOR r IN [1] { SORT r x = 5 COLLECT g = r COLLECT n = g x += 1 RETURN [n,x] })
RETURN [rows,x]`, `[[[1,6]],0]`, "Successive grouping phases preserve writes within the FOR"),
		exec.JSON(`
VAR x = 0
FUNC set(v) { x = v }
FUNC get() => x
RETURN FOR r IN [1] { SORT r set(5) LET x = 9 COLLECT g = x RETURN [g,x,get()] }`,
			`[[9,5,5]]`, "Grouping makes an enclosing snapshot visible when its row shadow expires"),
		exec.JSON(`
VAR x = 0
FUNC set(v) { x = v }
FUNC get() => x
RETURN FOR i IN [0] {
  LET x = 9
  RETURN (FOR r IN [1] { SORT r set(5) COLLECT g = r RETURN [g,x,get()] })
}`, `[[[1,9,5]]]`, "Grouping keeps a snapshot hidden when its enclosing shadow still exists"),
	})
}

func TestCollectScopeSortHiddenResources(t *testing.T) {
	const query = `FUNC current() => x
RETURN FOR r IN [2,1] {
 x = RESOURCE(r)
 LET x = 0
 SORT r
 RETURN USE_RESOURCE(current())
}`
	for _, fixture := range []struct{ name, prefix string }{
		{"register", ""},
		{"cell", `FUNC set(value) { x = value }` + "\n"},
	} {
		for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
			t.Run(fixture.name+"/"+level.String(), func(t *testing.T) {
				var closed [2]atomic.Int32
				var seen []uint64
				program, err := spec.Compile("VAR x = 0\n"+fixture.prefix+query, level)
				if err != nil {
					t.Fatal(err)
				}

				instance, err := vm.New(program)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := instance.Close(); err != nil {
						t.Error(err)
					}
				})

				env, err := vm.NewEnvironment([]vm.EnvironmentOption{
					vm.WithFunction("RESOURCE", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
						id := args[0].(runtime.Int)

						return newBodyCompletionResource(uint64(id), &closed[id-1]), nil
					}),
					vm.WithFunction("USE_RESOURCE", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
						resource, ok := args[0].(*bodyCompletionResource)
						if !ok || resource.closeCount.Load() != 0 {
							t.Fatalf("expected an open resource, got %v", args[0])
						}

						seen = append(seen, resource.id)

						return runtime.None, nil
					}),
				})
				if err != nil {
					t.Fatal(err)
				}

				result, err := instance.Run(t.Context(), env)
				if err != nil {
					t.Fatal(err)
				}
				if err := result.Close(); err != nil {
					t.Fatal(err)
				}
				if err := instance.Close(); err != nil {
					t.Fatal(err)
				}

				if !slices.Equal(seen, []uint64{1, 2}) {
					t.Fatalf("used resources %v, want [1 2]", seen)
				}
				for i := range closed {
					if count := closed[i].Load(); count != 1 {
						t.Fatalf("resource %d closed %d times, want once", i+1, count)
					}
				}
			})
		}
	}
}

func TestCollectScopeProjectedResources(t *testing.T) {
	testCollectScopeProjectedResources(t, `RETURN FOR i IN 1..3 { LET h = RESOURCE(i) COLLECT g = 7 INTO hs = h RETURN [g, hs] }`)
}

func TestCollectScopeSortedProjectedResources(t *testing.T) {
	testCollectScopeProjectedResources(t, `
VAR h = NONE
FUNC write(value) { h = value }
FUNC read() => h
write(NONE)
RETURN FOR i IN 1..3 {
 SORT i
 h = RESOURCE(i)
 COLLECT g = 7 INTO hs = read()
 RETURN [g, hs]
}`)
}

func testCollectScopeProjectedResources(t *testing.T, query string) {
	t.Helper()

	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(level.String(), func(t *testing.T) {
			var closed [3]atomic.Int32
			var resources []*bodyCompletionResource
			assertClosed := func(t *testing.T, phase string) {
				t.Helper()
				for idx := range closed {
					if count := closed[idx].Load(); count != 1 {
						t.Errorf("%s: resource %d closed %d times, want once", phase, idx+1, count)
					}
				}
			}
			resource := vm.WithFunction("RESOURCE", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
				id := args[0].(runtime.Int)
				if id < 1 || id > runtime.Int(len(closed)) {
					return nil, runtime.Errorf(runtime.ErrInvalidArgument, "unexpected resource ID %d", id)
				}

				res := newBodyCompletionResource(uint64(id), &closed[id-1])
				resources = append(resources, res)

				return res, nil
			})
			inspect := spec.InspectResultStep("projected resource identities", func(t *testing.T, out *vm.Result) {
				// Step cleanup runs after result closure while the sequence still owns the VM.
				t.Cleanup(func() { assertClosed(t, "after result close") })
				for _, res := range resources {
					out.AdoptValue(res)
				}

				if len(resources) != len(closed) {
					t.Fatalf("created %d resources, want %d", len(resources), len(closed))
				}

				group := collectArrayItems(t, out.Root(), 1)
				pair := collectArrayItems(t, group[0], 2)
				if pair[0] != runtime.Int(7) {
					t.Fatalf("group key = %T(%v), want Int(7)", pair[0], pair[0])
				}

				items := collectArrayItems(t, pair[1], 3)
				for idx, item := range items {
					res, ok := item.(*bodyCompletionResource)
					if !ok || res != resources[idx] || res.id != uint64(idx+1) || res.closeCount.Load() != 0 {
						t.Fatalf("projected resource %d = %v, want original open resource", idx+1, item)
					}
				}
			})
			sequence := spec.NewSequence(query)
			sequence.Steps = []spec.SequenceStep{inspect}
			exec.RunSequencesWith(t, level, []spec.Sequence{sequence}, resource)
			assertClosed(t, "after VM close")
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
