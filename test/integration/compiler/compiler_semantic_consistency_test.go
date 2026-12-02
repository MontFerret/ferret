package compiler_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

const unusedUndefinedFunction = "FUNC f() {\n    A0000000\n}"

const unusedNestedCapture = `
LET result = outer()
LET base = 5
FUNC outer() {
  FUNC unused() => base
  RETURN 1
}
RETURN result
`

type semanticCase struct {
	name, query string
	kind        diagnostics.Kind
	message     string
	primary     string
	count       int
}

func TestCompilerSourceSemanticConsistency(t *testing.T) {
	const undefined = "Variable 'missing' is not defined"
	const nameError = parserd.NameError
	cases := []semanticCase{
		{"unused block", unusedUndefinedFunction, nameError, "Variable 'A0000000' is not defined", "A0000000", 1},
		{"called block", unusedUndefinedFunction + "\nRETURN f()", nameError, "Variable 'A0000000' is not defined", "A0000000", 1},
		{"unused arrow", "FUNC f() => missing\nRETURN 1", nameError, undefined, "missing", 1},
		{"called arrow", "FUNC f() => missing\nRETURN f()", nameError, undefined, "missing", 1},
		{"unused explicit return", "FUNC f() {RETURN missing}\nRETURN 1", nameError, undefined, "missing", 1},
		{"unused nested body", "FUNC outer() {FUNC f() => missing\nRETURN 1}\nRETURN outer()", nameError, undefined, "missing", 1},
		{"duplicate local", "FUNC f() {LET x=1\nLET x=2}\nRETURN 1", nameError, "Variable 'x' is already defined", "LET x=2", 1},
		{"wrong arity in unused caller", "FUNC f(a) => a\nFUNC g() => f()\nRETURN 1", nameError, "Function 'f' expects 1 arguments, got 0", "f()", 1},
		{"future global in unused body", "FUNC f() => x\nLET x = 1\nRETURN 0", nameError, "Variable 'x' is used before declaration", "", 1},
		{"immutable capture", "LET x = 1\nFUNC f() {x = 2}\nRETURN 0", parserd.SemanticError, "Variable 'x' cannot be reassigned", "x = 2", 1},
		{"captured mutable binding keeps its own type", "VAR x = true\nLET mirror = x\nFUNC unused() { x = false }\nx = [1]\nRETURN DISTINCT mirror", parserd.SemanticError, "RETURN DISTINCT requires an array expression", "", 1},
		{"necessary nested capture", strings.Replace(unusedNestedCapture, "RETURN 1", "RETURN unused()", 1), nameError, "Variable 'base' is not defined", "outer", 1},
		{"false ternary branch", "RETURN false ? missing : 7", nameError, undefined, "missing", 1},
		{"false filter with discarded loop return", "FOR x IN [1] FILTER false RETURN missing\nRETURN 1", nameError, undefined, "missing", 1},
		{"unused aggregate input", "FUNC f() => (FOR x IN [1] FILTER x > 0 COLLECT AGGREGATE n = COUNT(missing) RETURN n)\nRETURN 0", nameError, undefined, "missing", 1},
		{"unused wait", "FUNC f() => WAITFOR missing TIMEOUT 1s\nRETURN 0", nameError, undefined, "missing", 1},
		{"unused query", "FUNC f() => QUERY '.x' IN missing\nRETURN 0", nameError, undefined, "missing", 1},
		{"unused dispatch", "FUNC f() => DISPATCH 'message' IN missing\nRETURN 0", nameError, undefined, "missing", 1},
		{"unused error recovery", "FUNC f() => (FAIL() ON ERROR RETURN missing)\nRETURN 0", nameError, undefined, "missing", 1},
		{"folded match result", "RETURN MATCH 1 {1 => 7, 2 => missing, _ => 0}", nameError, undefined, "missing", 1},
		{"folded match default", "RETURN MATCH 1 {1 => 7, _ => missing}", nameError, undefined, "missing", 1},
		{"folded match with selected default", "RETURN MATCH 1 {2 => missing, _ => 7}", nameError, undefined, "missing", 1},
		{"folded match later guard", "RETURN MATCH 1 {1 => 7, n WHEN missing => n, _ => 0}", nameError, undefined, "missing", 1},
		{"folded match later pattern", "RETURN MATCH 1 {1 => 7, 99999999999999999999999999 => 2, _ => 0}", parserd.SyntaxError, "Integer literal is out of range", "99999999999999999999999999", 1},
		{"folded match isolates sibling assignment types", "VAR x = true\nRETURN MATCH 0 {0 => 0, 1 => (FOR ignored IN [0] {x = 1 RETURN 0}), 2 => (FOR ignored IN [0] {x -= 1 RETURN 0}), _ => 0}", parserd.SemanticError, "Operator '-=' cannot be applied to this assignment target", "x -= 1", 1},
		{"match repeated unresolved arm", "RETURN MATCH @x {1 => missing, 2 => missing, _ => 0}", nameError, undefined, "missing", 2},
		{"repaired unused body", "FUNC f() {LET x = 1\nx}", "", "", "", 0},
		{"repaired called body", "FUNC f() {LET x = 1\nx}\nRETURN f()", "", "", "", 0},
		{"repaired arrow", "FUNC f(x) => x\nRETURN f(1)", "", "", "", 0},
		{"unused nested capture", unusedNestedCapture, "", "", "", 0},
		{"shadowed destructured capture", "LET base = 3\nFUNC outer(base) {LET [x] = [base]\nFUNC inner(n) => x + n\nRETURN inner(2)}\nRETURN outer(4)", "", "", "", 0},
		{"forward function", "LET result = f(1)\nFUNC f(x) => x\nRETURN result", "", "", "", 0},
		{"mutually recursive calls", "FUNC even(n) => n == 0 ? true : odd(n - 1)\nFUNC odd(n) => n == 0 ? false : even(n - 1)\nRETURN even(2)", "", "", "", 0},
		{"repaired aggregate", "FUNC f() => (FOR x IN [1] FILTER x > 0 COLLECT AGGREGATE n = COUNT(x) RETURN n)\nRETURN 0", "", "", "", 0},
		{"folded match binding", "RETURN MATCH 1 {1 => 7, n WHEN n > 0 => n, _ => 0}", "", "", "", 0},
		{"repaired match", "RETURN MATCH 1 {1 => 7, 2 => 8, _ => 0}", "", "", "", 0},
		{"runtime error in unused function", "FUNC f() => 1 / 0\nRETURN 7", "", "", "", 0},
		{"unresolved host function is deferred", "FUNC f() => HostFunction()\nRETURN 7", "", "", "", 0},
	}
	for _, config := range semanticCompilerConfigs() {
		t.Run(config.name, func(t *testing.T) {
			c := mustNewCompiler(t, config.options...)
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					checkSemanticCase(t, c, tc)
				})
			}
		})
	}
}

func TestSemanticDiagnosticBudgetPreservesEncounterOrder(t *testing.T) {
	c := mustNewCompiler(t)
	const function = "FUNC duplicate() => 1\n"
	for _, tc := range []struct {
		value        string
		wantOverflow bool
	}{
		{"unknown", true},
		{"0", false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			prefix := "LET first = " + tc.value + "\n"
			q := prefix + strings.Repeat(function, 11) + "RETURN 0"
			issues := diagnosticsForEdit(t, c, q)
			want := 10
			if tc.wantOverflow {
				want++
			}
			if len(issues) != want {
				t.Fatalf("diagnostics = %v, want %d", issues, want)
			}
			for i, issue := range issues[:10] {
				start := len(prefix) + (i+1)*len(function)
				span := diagnostics.NewMainErrorSpan(source.Span{Start: start, End: start + len(function) - 1}, "")
				if issue.Kind != parserd.NameError || issue.Message != "Function 'duplicate' is already defined" || !slices.Equal(issue.Spans, []diagnostics.ErrorSpan{span}) {
					t.Fatalf("diagnostic %d = %+v", i, *issue)
				}
			}
			if tc.wantOverflow {
				notice := issues[10]
				if notice.Kind != parserd.SemanticError || notice.Message != "Too many errors" || notice.Hint != "Additional diagnostics were omitted." || notice.Source.Content() != q || len(notice.Spans) != 0 {
					t.Fatalf("semantic overflow notice = %+v", *notice)
				}
			}
		})
	}
}

func TestSemanticConsistencyPreservesPartialAnalysis(t *testing.T) {
	c := mustNewCompiler(t)
	const q = "FUNC f(p) {LET local = p\nlocal\nmissing}\nRETURN 1"
	src := source.New("partial.fql", q)
	analysis, err := c.Analyze(src)
	if analysis == nil || err == nil {
		t.Fatalf("Analyze = %v, %v, want a partial snapshot and a diagnostic", analysis, err)
	}

	function, ok := analysis.SymbolAt(strings.Index(q, "f(p)"))
	if !ok || function.Name != "f" || function.Kind != compiler.SymbolKindUDF {
		t.Fatalf("function symbol = %+v, found = %t", function, ok)
	}

	use := strings.Index(q, "\nlocal") + 1
	ref, ok := analysis.ReferenceAt(use)
	symbol, found := analysis.Symbol(ref.Symbol)
	if !ok || !found || symbol.Name != "local" || ref.Span != (source.Span{Start: use, End: use + len("local")}) {
		t.Fatalf("local reference = %+v, symbol = %+v, found = %t/%t", ref, symbol, ok, found)
	}

	missing := strings.Index(q, "missing")
	seenLocal := false
	seenParameter := false
	for _, visible := range analysis.VisibleSymbols(missing) {
		seenLocal = seenLocal || visible.Name == "local"
		seenParameter = seenParameter || visible.Name == "p"
	}

	if !seenLocal || !seenParameter {
		t.Fatalf("scope at missing identifier lost bindings: %+v", analysis.VisibleSymbols(missing))
	}

	if _, ok := analysis.ReferenceAt(missing); ok {
		t.Fatal("unresolved identifier has a reference")
	}

	wantSpan := source.Span{Start: missing, End: missing + len("missing")}
	seenToken := false
	for _, token := range analysis.SyntaxTokens() {
		seenToken = seenToken || token.Span == wantSpan
	}

	if !seenToken {
		t.Fatalf("missing syntax token at %v", wantSpan)
	}

	ds := analysis.Diagnostics()
	if len(ds) != 1 || ds[0].Kind != parserd.NameError || len(ds[0].Spans) != 1 || ds[0].Spans[0].Span != wantSpan {
		t.Fatalf("partial snapshot diagnostics = %+v", ds)
	}
}

func TestSemanticConsistencyPreservesExecutableOutput(t *testing.T) {
	for _, config := range semanticCompilerConfigs() {
		t.Run(config.name, func(t *testing.T) {
			c := mustNewCompiler(t, config.options...)
			for _, tc := range []struct {
				wantErr error
				name    string
				query   string
				want    string
			}{
				{name: "implicit none", query: "FUNC f() {42}\nRETURN f()", want: "null"},
				{name: "unused capture", query: unusedNestedCapture, want: "1"},
				{name: "unselected runtime fault", query: "RETURN MATCH 1 {1 => 7, 2 => 1 / 0, _ => 0}", want: "7"},
				{name: "unselected warmup dependencies", query: "RETURN MATCH 1 {1 => 7, n WHEN Unregistered(@missing) => n, _ => 0}", want: "7"},
				{name: "selected runtime fault", query: "RETURN MATCH 1 {1 => 1 / 0, _ => 0}", wantErr: vm.ErrDivisionByZero},
			} {
				t.Run(tc.name, func(t *testing.T) {
					program, err := c.Compile(t.Context(), source.New(tc.name, tc.query))
					if err != nil || program == nil {
						t.Fatalf("Compile = %v, %v", program, err)
					}

					if err := bytecode.ValidateProgram(program); err != nil {
						t.Fatalf("invalid bytecode: %v", err)
					}

					got, err := spec.Run(program)
					if !errors.Is(err, tc.wantErr) || string(got) != tc.want {
						t.Fatalf("execution = %s, %v, want %s, %v", got, err, tc.want, tc.wantErr)
					}
				})
			}
		})
	}
}

func TestOptimizedOmittedBodiesDoNotPublishMetadata(t *testing.T) {
	const q = `
VAR base = 1
FUNC omitted() {
  base = 2
  LET values = (FOR n IN [1] COLLECT AGGREGATE total = COUNT(n) RETURN total)
  RETURN HostCall(@unused) ON ERROR RETURN values
}
FUNC used() => base
RETURN used()
`
	for _, level := range []compiler.OptimizationLevel{compiler.Basic, compiler.Full} {
		c := mustNewCompiler(t, compiler.WithOptimizationLevel(level))
		program, err := c.Compile(t.Context(), source.New("omitted.fql", q))
		if err != nil || program == nil {
			t.Fatalf("Compile = %v, %v", program, err)
		}

		if len(program.Functions.UserDefined) != 1 || program.Functions.UserDefined[0].Name != "used" ||
			len(program.Functions.Host) != 0 || len(program.Params) != 0 || len(program.CatchTable) != 0 ||
			len(program.Metadata.AggregatePlans) != 0 {
			t.Fatalf("unexpected published metadata: %+v", program)
		}

		got, err := spec.Run(program)
		if err != nil || string(got) != "1" {
			t.Fatalf("execution = %s, %v, want 1", got, err)
		}
	}
}

func TestCompileCancellationIsIndependentOfSourceValidity(t *testing.T) {
	c := mustNewCompiler(t)
	src := source.New("valid.fql", "RETURN 1")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	program, err := c.Compile(ctx, src)
	if program != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Compile = %v, %v", program, err)
	}

	analysis, err := c.Analyze(src)
	if analysis == nil || err != nil {
		t.Fatalf("Analyze = %v, %v", analysis, err)
	}
}

func semanticCompilerConfigs() []struct {
	name    string
	options []compiler.Option
} {
	return []struct {
		name    string
		options []compiler.Option
	}{
		{name: "default"},
		{"none", []compiler.Option{compiler.WithOptimizationLevel(compiler.None)}},
		{"basic", []compiler.Option{compiler.WithOptimizationLevel(compiler.Basic)}},
		{"debug", []compiler.Option{compiler.WithDebugInfo(), compiler.WithOptimizationLevel(compiler.Full)}},
	}
}

func checkSemanticCase(t *testing.T, c *compiler.Compiler, tc semanticCase) {
	t.Helper()
	ds := diagnosticsForEdit(t, c, tc.query)
	if len(ds) != tc.count {
		t.Fatalf("got %v, want %d diagnostics", ds, tc.count)
	}

	start := 0
	for _, d := range ds {
		if d.Kind != tc.kind || d.Message != tc.message {
			t.Fatalf("diagnostic = %s %q, want %s %q", d.Kind, d.Message, tc.kind, tc.message)
		}

		if tc.primary == "" {
			continue
		}

		offset := strings.Index(tc.query[start:], tc.primary)
		if offset < 0 {
			t.Fatalf("test fixture missing %q at or after %d", tc.primary, start)
		}

		want := source.Span{Start: start + offset, End: start + offset + len(tc.primary)}
		if len(d.Spans) == 0 || d.Spans[0].Span != want || !d.Spans[0].Main {
			t.Fatalf("spans = %+v, want primary span %v", d.Spans, want)
		}

		start = want.End
	}
}
