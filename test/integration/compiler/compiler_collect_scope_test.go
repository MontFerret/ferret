package compiler_test

import (
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	compilespec "github.com/MontFerret/ferret/v2/test/spec/compile"
)

func TestCollectScopeDiagnosticExpectation(t *testing.T) {
	fixture := compilespec.Failure("RETURN FOR i IN [1,2] { COLLECT g = i RETURN i }", assert.ExpectedError{
		Kind:        parserd.NameError,
		Message:     "Variable 'i' is not defined",
		PrimarySpan: &source.Span{Start: 45, End: 46},
	})
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		runner := spec.NewRunner("Compiler/"+level.String(), compiler.WithOptimizationLevel(level))
		runner.Run(t, []spec.Spec{fixture})
	}
}

func TestCollectScopeDiagnostics(t *testing.T) {
	// Mark the exact offending source occurrence independently of the compiler.
	for _, tc := range []struct{ name, marked, identifier string }{
		{"audit", "RETURN FOR i IN [1,2] { COLLECT g = i RETURN |i }", "i"},
		{"index", "RETURN FOR v,k IN [] { COLLECT g = v FILTER |k > 0 RETURN g }", "k"},
		{"row local", "FOR i IN [1] { LET x = i COLLECT WITH COUNT INTO n LET y = |x }", "x"},
		{"destructured local", "RETURN FOR i IN [1] { LET [x] = [i] COLLECT AGGREGATE n = SUM(x) RETURN {|x} }", "x"},
		{"destructured iterator", "RETURN FOR {x} IN [] { COLLECT g = x SORT |x RETURN g }", "x"},
		{"while index", "RETURN FOR i WHILE i < 0 { COLLECT g = i RETURN |i }", "i"},
		{"second boundary", "RETURN FOR i IN [1] { COLLECT g = i COLLECT k = g RETURN |g }", "g"},
		{"nested subquery", "RETURN FOR i IN [1] { COLLECT g = i RETURN FOR j IN [g] { RETURN |i } }", "i"},
		{"unused function", "FUNC f() { RETURN FOR i IN [] { COLLECT g = i RETURN |i } } RETURN 1", "i"},
		{"folded arm", "RETURN FOR i IN [1] { COLLECT g = i RETURN MATCH 1 {1 => g, _ => |i} }", "i"},
		{"future sibling", "RETURN FOR i IN [1] { LET x = |later COLLECT g = i LET later = g RETURN later }", "later"},
		{"UTF-8 bytes", "LET label = 'é' RETURN FOR i IN [] { COLLECT g = i RETURN |i }", "i"},
		{"shorthand", "RETURN FOR i IN [1] { LET x = i COLLECT g = i RETURN {|x,g} }", "x"},
		{"assignment", "FOR i IN [1] { VAR x = i COLLECT g = i |x = g }", "x"},
	} {
		for _, config := range semanticCompilerConfigs() {
			t.Run(config.name+"/"+tc.name, func(t *testing.T) {
				before, after, found := strings.Cut(tc.marked, "|")
				if !found || !strings.HasPrefix(after, tc.identifier) {
					t.Fatal("invalid marked source")
				}
				ds := diagnosticsForEdit(t, mustNewCompiler(t, config.options...), before+after)
				want := source.Span{Start: len(before), End: len(before) + len(tc.identifier)}
				if len(ds) != 1 {
					t.Fatalf("got %v, want one undefined-name diagnostic", ds)
				}
				d := ds[0]
				if d.Kind != parserd.NameError || d.Message != "Variable '"+tc.identifier+"' is not defined" {
					t.Fatalf("diagnostic = %s %q", d.Kind, d.Message)
				}
				if len(d.Spans) != 1 || !d.Spans[0].Main || d.Spans[0].Span != want {
					t.Fatalf("spans = %+v, want primary span %v", d.Spans, want)
				}
			})
		}
	}
}
