package compiler_test

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

//go:embed testdata/incomplete_playground.fql
var playgroundObject string

//go:embed testdata/parser_diagnostics_review.json
var reviewCorpus []byte

type expectedSyntaxIssue struct {
	message    string
	start, end int
}

func TestParserDiagnosticClassification(t *testing.T) {
	c := mustNewCompiler(t)
	minimal := "return {\n    name: \"Ferret\",\n    version: 2"
	obj := "Unclosed object literal"
	assign := "Expected expression after '=' for variable 'a'"
	coalesce := "Expected right-hand expression after '??'"
	plus := "Expected right-hand expression after '+'"
	comma := "Expected ',' between array items"
	ternary := "Expected expression after ':' in ternary operator"
	for _, tc := range []struct {
		source string
		issues []expectedSyntaxIssue
	}{
		{"RETURN {a: F()?", []expectedSyntaxIssue{{obj, 15, 15}}},
		{"RETURN {a: F()?, b:2", []expectedSyntaxIssue{{obj, 20, 20}}},
		{"RETURN [F()?", []expectedSyntaxIssue{{"Unclosed array literal", 12, 12}}},
		{"RETURN {a: F()?, b:2}", nil},
		{"RETURN [F()?]", nil},
		{"RETURN {a:F(G()?", []expectedSyntaxIssue{{"Unclosed function call", 16, 16}}},
		{"RETURN {a:F(G()?,2", []expectedSyntaxIssue{{"Unclosed function call", 18, 18}}},
		{"RETURN {a:F(G()?,2)}", nil},
		{"RETURN [F()? ??", []expectedSyntaxIssue{{coalesce, 13, 15}}},
		{"RETURN [F()? ?? 0]", nil},
		{"RETURN {a: true ?", []expectedSyntaxIssue{{"Expected expression after '?' in ternary operator", 17, 17}}},
		{"RETURN [1 +, 2 +, 3 4]", []expectedSyntaxIssue{{plus, 11, 11}, {plus, 16, 16}, {comma, 19, 19}}},
		{"RETURN [1 + 0, 2 +, 3 4]", []expectedSyntaxIssue{{plus, 18, 18}, {comma, 21, 21}}},
		{"RETURN [1 +, 2 + 0, 3 4]", []expectedSyntaxIssue{{plus, 11, 11}, {comma, 21, 21}}},
		{"RETURN [1 +, 2 +, 3, 4]", []expectedSyntaxIssue{{plus, 11, 11}, {plus, 16, 16}}},
		{"RETURN [1 + 0, 2 + 0, 3, 4]", nil},
		{"RETURN {a: [2] + [1 ??]}", []expectedSyntaxIssue{{coalesce, 20, 22}}},
		{"RETURN {a: [2] + [1 ?? 0]}", nil},
		{"RETURN [[1 ??]]", []expectedSyntaxIssue{{coalesce, 11, 13}}},
		{"RETURN {a: [1 ??]", []expectedSyntaxIssue{{coalesce, 14, 16}}},
		{"RETURN [[1 ??], 2 ??]", []expectedSyntaxIssue{{coalesce, 11, 13}, {coalesce, 18, 20}}},
		{"RETURN [1 +, , 3 +]", []expectedSyntaxIssue{{plus, 11, 11}, {"Expected expression after ','", 12, 12}, {plus, 18, 18}}},
		{"RETURN {a: [1 ??, 2 ??]}", []expectedSyntaxIssue{{coalesce, 14, 16}, {coalesce, 20, 22}}},
		{"RETURN {a: [1 ?? 0, 2 ??]}", []expectedSyntaxIssue{{coalesce, 22, 24}}},
		{"RETURN {a: [1 ??, 2 ?? 0]}", []expectedSyntaxIssue{{coalesce, 14, 16}}},
		{"RETURN {a: [1 ?? 0, 2 ?? 0]}", nil},
		{"RETURN @x[2", []expectedSyntaxIssue{{"Unclosed computed property expression", 11, 11}}},
		{"RETURN F(1", []expectedSyntaxIssue{{"Unclosed function call", 10, 10}}},
		{"RETURN NS::F(1", []expectedSyntaxIssue{{"Unclosed function call", 14, 14}}},
		{"RETURN RETURN(1", []expectedSyntaxIssue{{"Unclosed function call", 15, 15}}},
		{"RETURN NS::F(,2)", []expectedSyntaxIssue{{"Expected a valid list of arguments", 13, 13}}},
		{"RETURN 1 + F(1", []expectedSyntaxIssue{{"Unclosed function call", 14, 14}}},
		{"RETURN 1 + @x[1", []expectedSyntaxIssue{{"Unclosed computed property expression", 15, 15}}},
		{"RETURN [1,2][? NONE]", []expectedSyntaxIssue{{"Expected FILTER after quantifier in array filter", 19, 19}}},
		{"RETURN @doc[? x]", []expectedSyntaxIssue{{"Unexpected query literal in array filter", 12, 13}}},
		{"RETURN @doc[? FILTER true]", nil},
		{"RETURN @doc[~? x]", nil},
		{"RETURN F(,2)", []expectedSyntaxIssue{{"Expected a valid list of arguments", 9, 9}}},
		{"LET a = [] RETURN 1 ??", []expectedSyntaxIssue{{coalesce, 20, 22}}},
		{"LET a = [] RETURN 1 ?? 0", nil},
		{minimal, []expectedSyntaxIssue{{obj, 43, 43}}},
		{playgroundObject, []expectedSyntaxIssue{{obj, 452, 452}}},
		{"return {", []expectedSyntaxIssue{{obj, 8, 8}}},
		{"return {return: 1", []expectedSyntaxIssue{{obj, 17, 17}}},
		{"return {a: 'é', b: 2", []expectedSyntaxIssue{{obj, 21, 21}}},
		{"return {a: 1   // end\r\n", []expectedSyntaxIssue{{obj, 12, 12}}},
		{"return {a: [1, 2", []expectedSyntaxIssue{{"Unclosed array literal", 16, 16}}},
		{"return {a: {b: 2", []expectedSyntaxIssue{{obj, 16, 16}}},
		{"return [{a:1}", []expectedSyntaxIssue{{"Unclosed array literal", 13, 13}}},
		{"return {a: SUM(1", []expectedSyntaxIssue{{"Unclosed function call", 16, 16}}},
		{"return {a: true ? 1 :", []expectedSyntaxIssue{{ternary, 21, 21}}},
		{"return {a: 1 ??", []expectedSyntaxIssue{{coalesce, 13, 15}}},
		{"return (true ? 1 :", []expectedSyntaxIssue{{ternary, 18, 18}}},
		{"return (true ?", []expectedSyntaxIssue{{"Expected expression after '?' in ternary operator", 14, 14}}},
		{"return {a: SUM(1), b: (2)", []expectedSyntaxIssue{{obj, 25, 25}}},
		{"return {a: 1 b: 2}", []expectedSyntaxIssue{{"Expected ',' between object properties", 12, 12}}},
		{"return {a: 1]", []expectedSyntaxIssue{{"Unexpected closing delimiter ']'", 12, 13}}},
		{"return @doc[~? css`.x`", []expectedSyntaxIssue{{"Unclosed query operator", 22, 22}}},
		{"LET a =\nRETURN 1 ??", []expectedSyntaxIssue{{assign, 7, 7}, {coalesce, 17, 19}}},
		{"LET a = 2\nRETURN 1 ??", []expectedSyntaxIssue{{coalesce, 19, 21}}},
		{"LET a =\nRETURN 1 ?? 2", []expectedSyntaxIssue{{assign, 7, 7}}},
		{"LET x = LET y = RETURN 1 +", []expectedSyntaxIssue{{"Expected expression after '=' for variable 'x'", 7, 7}, {"Expected expression after '=' for variable 'y'", 15, 15}, {plus, 26, 26}}},
		{"func f(x { return x }\nlet z =\nreturn 2 +", []expectedSyntaxIssue{{"Unclosed function parameter list", 8, 8}, {"Expected expression after '=' for variable 'z'", 29, 29}, {plus, 40, 40}}},
		{"return `a${1", []expectedSyntaxIssue{{"Unclosed template interpolation", 12, 12}}},
		{"return `a${1}`", nil},
		{"func f(x => x\nreturn 1", []expectedSyntaxIssue{{"Unclosed function parameter list", 8, 8}}},
		{"func f(x) => x\nreturn 1", nil},
		{"let a = 1 ??\nlet b =\nreturn 2", []expectedSyntaxIssue{{coalesce, 10, 12}, {"Expected expression after '=' for variable 'b'", 20, 20}}},
		{"RETURN [1 ??, 2 ??]", []expectedSyntaxIssue{{coalesce, 10, 12}, {coalesce, 16, 18}}},
		{"RETURN [1 ?? 0, 2 ??]", []expectedSyntaxIssue{{coalesce, 18, 20}}},
		{"RETURN [1 ??, 2 ?? 0]", []expectedSyntaxIssue{{coalesce, 10, 12}}},
		{"RETURN [1 ?? 0, 2 ?? 0]", nil},
		{"return { a: , b: }", []expectedSyntaxIssue{{"Expected value after object property name", 11, 11}, {"Expected value after object property name", 16, 16}}},
		{"return { a: 1, b: 2 }", nil},
		{"LET x = {}\nDELETE x.\nRETURN x", []expectedSyntaxIssue{{"Expected property name after '.'", 20, 20}}},
		{"LET x = {}\nDELETE x.name\nRETURN x", nil},
		{"return 1 ?? {a: 2", []expectedSyntaxIssue{{obj, 17, 17}}},
		{"return 1 ?? {a: 2}", nil},
		{"return true ? 1 : {a: 2", []expectedSyntaxIssue{{obj, 23, 23}}},
		{"return true ? 1 : {a: 2}", nil},
		{"for x in", []expectedSyntaxIssue{{"Expected expression after 'IN'", 8, 8}}},
		{"for x in [1] RETURN x", nil},
		{"for x in [1] filter", []expectedSyntaxIssue{{"Incomplete FILTER clause", 19, 19}}},
		{"for x in [1] filter x > 0 RETURN x", nil},
		{"for x in [1] sort", []expectedSyntaxIssue{{"Incomplete SORT clause", 17, 17}}},
		{"for x in [1] sort x RETURN x", nil},
		{"for x in [1] limit", []expectedSyntaxIssue{{"Expected number after 'LIMIT'", 18, 18}}},
		{"for x in [1] limit 1 RETURN x", nil},
		{"return dispatch 'change' in", []expectedSyntaxIssue{{"Expected dispatch target after 'IN'", 27, 27}}},
		{"return dispatch 'change' in @target", nil},
		{"return 1 >", []expectedSyntaxIssue{{"Expected right-hand expression after '>'", 10, 10}}},
		{"return 1 > 0", nil},
		{"LET a = RETURN(1 +", []expectedSyntaxIssue{{plus, 18, 18}}},
		{"LET a = RETURN(1 + 2) RETURN a", nil},
		{"LET a = 1 ?? RETURN(1 +", []expectedSyntaxIssue{{plus, 23, 23}}},
		{"LET a = 1 ?? RETURN(1 + 2) RETURN a", nil},
		{minimal + "}", nil},
		{playgroundObject + "}", nil},
		{"return {return: 1}", nil},
		{"return @doc[~ css\"x\"]", nil},
		{"return @doc[~ css]", nil},
		{"LET a = 2\nRETURN 1 ?? 2", nil},
		{"return {a: true ? 1 : 2}", nil},
		{"return {a: 1 ?? 2}", nil},
	} {
		t.Run(tc.source, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, tc.source)
			if len(ds) != len(tc.issues) {
				t.Fatalf("got %v, want %v", ds, tc.issues)
			}
			for i, want := range tc.issues {
				d := ds[i]
				if d.Kind != parserd.SyntaxError || d.Message != want.message || d.Hint == "" || len(d.Spans) != 1 || !d.Spans[0].Main || d.Spans[0].Label == "" || d.Spans[0].Span != (source.Span{Start: want.start, End: want.end}) {
					t.Fatalf("issue %d: got %+v, want %+v", i, *d, want)
				}
			}
		})
	}
}

func TestParserDiagnosticReviewEdits(t *testing.T) {
	var cases []struct{ ID, Q string }
	if err := json.Unmarshal(reviewCorpus, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 115 {
		t.Fatalf("review corpus has %d named cases", len(cases))
	}
	edits := map[string]bool{}
	c := mustNewCompiler(t)
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, tc.Q)
			switch tc.ID {
			case "minimal-ok", "complex-ok", "callok", "nestedok", "loopctl", "templok", "strOk", "declok", "propctl", "selectorctl", "interpctl", "groupcall", "ternaryok", "echook", "validlambda":
				if len(ds) != 0 {
					t.Fatalf("valid review control: %v", ds)
				}
			default:
				if len(ds) == 0 {
					t.Fatal("expected a diagnostic for malformed review case")
				}
			}
			if tc.ID == "complex" {
				if len(ds) != 1 || ds[0].Message != "Unclosed object literal" || ds[0].Hint != "Add a closing '}' to complete the object." || len(ds[0].Spans) != 1 || ds[0].Spans[0].Span != (source.Span{Start: 286, End: 286}) {
					t.Fatalf("review reproduction: %v", ds)
				}
			}
		})
		switch tc.ID {
		case "complex-ok", "minimal-ok", "loopctl", "callok", "templok", "nestedok":
			for i := 0; i <= len(tc.Q); i++ {
				edits[tc.Q[:i]] = true
				if i < len(tc.Q) && !unicode.IsSpace(rune(tc.Q[i])) {
					edits[tc.Q[:i]+tc.Q[i+1:]] = true
				}
			}
		}
	}
	if len(edits) != 727 {
		t.Fatalf("review generator produced %d unique edits", len(edits))
	}
	for _, q := range slices.Sorted(maps.Keys(edits)) {
		diagnosticsForEdit(t, c, q)
	}
}

func FuzzParserDiagnosticEdits(f *testing.F) {
	for _, q := range []string{"RETURN {a: [1 ??, 2 ??]}", "RETURN [1 +, 2 +, 3 4]", "RETURN {a: F()?, b:2", "", "  \n", "LET a =\nRETURN 1 ??", playgroundObject, "return [{a: 'é'", "return @doc[~? css`.x`", "return (true ? 1 :", "FUNC f(x {RETURN x}", "return `abc\\", "LET a = [1 2]\nRETURN `x\\", unusedUndefinedFunction, "RETURN MATCH 1 {1 => 7, 2 => missing, _ => 0}"} {
		f.Add(q)
	}
	c := mustNewCompiler(f)
	f.Fuzz(func(t *testing.T, q string) {
		if len(q) > 1024 || !utf8.ValidString(q) {
			t.Skip()
		}
		diagnosticsForEdit(t, c, q)
	})
}

func diagnosticsForEdit(t *testing.T, c *compiler.Compiler, q string) []*diagnostics.Diagnostic {
	t.Helper()
	src := source.New("edit.fql", q)
	var first []*diagnostics.Diagnostic
	for attempt := range 2 {
		program, err := c.Compile(t.Context(), src)
		if (program != nil) != (err == nil) {
			t.Fatalf("%q: Compile returned program=%t with error %v", q, program != nil, err)
		}

		var ds []*diagnostics.Diagnostic
		var set *diagnostics.DiagnosticSet
		var one *diagnostics.Diagnostic
		switch {
		case errors.As(err, &set):
			for _, d := range set.Errors() {
				ds = append(ds, d)
			}
		case errors.As(err, &one):
			ds = append(ds, one)
		case err != nil:
			t.Fatalf("%q: unexpected compiler failure %v", q, err)
		}
		analysis, analysisErr := c.Analyze(src)
		if analysis == nil || (analysisErr == nil) != (err == nil) || !slices.EqualFunc(ds, analysis.Diagnostics(), sameEditDiagnostic) {
			t.Fatalf("%q: Compile and Analyze disagree: %v / %v", q, ds, analysisErr)
		}
		if attempt == 1 && !slices.EqualFunc(first, ds, sameEditDiagnostic) {
			t.Fatalf("%q: non-deterministic diagnostics: %v / %v", q, first, ds)
		}
		for _, d := range ds {
			if d.Kind == diagnostics.UnexpectedError {
				t.Fatalf("%q: internal error: %v", q, d)
			}
			if err := checkPublishedSyntaxDiagnostic(d); err != nil {
				t.Fatalf("%q: %v", q, err)
			}
			for _, s := range d.Spans {
				if s.Span.Start < 0 || s.Span.End < s.Span.Start || s.Span.End > len(q) || !utf8.ValidString(q[:s.Span.Start]) || !utf8.ValidString(q[s.Span.Start:s.Span.End]) {
					t.Fatalf("%q: invalid byte span %+v", q, s)
				}
			}
		}
		first = ds
	}
	return first
}

func sameEditDiagnostic(a, b *diagnostics.Diagnostic) bool {
	return a.Kind == b.Kind && a.Message == b.Message && a.Hint == b.Hint && a.Note == b.Note && a.Source.ID() == b.Source.ID() && slices.Equal(a.Spans, b.Spans)
}

func TestParserRecoveryKeepsLocalErrors(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		q, repair string
		want      string
	}{
		{"LET a = ]\nRETURN FOR x IN [1] RETURN x", "LET a = []\nRETURN FOR x IN [1] RETURN x", "]"},
		{"RETURN @doc[? css`.x`]", "RETURN @doc[~? css`.x`]", "?"},
		{"RETURN {p: F(@doc[0]value, '$', '')}", "RETURN {p: F(@doc[0].value, '$', '')}", "value"},
		{"return {?", "return {}", "?"},
		{`RETURN {x: "? .. :" @ 1}`, `RETURN {x: "? .. :"}`, "@"},
		{"RETURN (1 @ 2)", "RETURN (1 + 2)", "@"},
	} {
		ds := diagnosticsForEdit(t, c, tc.q)
		if len(ds) != 1 || len(ds[0].Spans) != 1 {
			t.Fatalf("%q: expected one local error, got %v", tc.q, ds)
		}
		s := ds[0].Spans[0].Span
		if tc.q[s.Start:s.End] != tc.want || strings.Contains(ds[0].Message, "Unclosed") {
			t.Fatalf("%q: %q at %+v", tc.q, ds[0].Message, s)
		}
		if ds := diagnosticsForEdit(t, c, tc.repair); len(ds) > 0 {
			t.Fatalf("repair %q: %v", tc.repair, ds)
		}
	}
}

func TestParserDiagnosticOwnership(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		query, repair string
		token         string
	}{
		{"LET a = 1 RETURN {a ?}", "LET a = 1 RETURN {a}", "?"},
		{"LET a = 1 RETURN {a +}", "LET a = 1 RETURN {a: a + 1}", "+"},
		{"LET a = 1 RETURN {a ??}", "LET a = 1 RETURN {a: a ?? 1}", "??"},
		{"RETURN F(1,?", "RETURN F(1,2)", "?"},
		{"RETURN @x(1", "RETURN @x", "("},
		{"RETURN 1[2", "RETURN (1)[2]", "["},
		{"RETURN 1.", "RETURN (1).x", "."},
		{"LET x = 1 RETURN [? x]", "LET x = 1 RETURN [x]", "?"},
		{"RETURN {a:'(,' @ 1}", "RETURN {a:'(,'}", "@"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, tc.query)
			if len(ds) != 1 || len(ds[0].Spans) != 1 {
				t.Fatalf("expected one diagnostic, got %v", ds)
			}
			issue := ds[0]
			s := issue.Spans[0].Span
			if tc.query[s.Start:s.End] != tc.token || issue.Message != "Unexpected token '"+tc.token+"'" {
				t.Fatalf("expected a local syntax error on %q, got %q at %+v", tc.token, issue.Message, s)
			}
			if ds := diagnosticsForEdit(t, c, tc.repair); len(ds) != 0 {
				t.Fatalf("repair %q: %v", tc.repair, ds)
			}
		})
	}
	for _, q := range []string{"LET a = ] RETURN 1 ??", "LET a = ] RETURN 1 ?? 0"} {
		ds := diagnosticsForEdit(t, c, q)
		want := 1
		if strings.HasSuffix(q, "??") {
			want++
		}
		if len(ds) != want || ds[0].Spans[0].Span != (source.Span{Start: 8, End: 9}) ||
			want == 2 && (ds[1].Message != "Expected right-hand expression after '??'" || ds[1].Spans[0].Span != (source.Span{Start: 19, End: 21})) {
			t.Fatalf("%q: %v", q, ds)
		}
	}
}

func TestParserUnclassifiedEntryPreservesSiblingRepairs(t *testing.T) {
	c := mustNewCompiler(t)
	q := "RETURN [@,1+,2+]"
	ds := diagnosticsForEdit(t, c, q)
	if len(ds) != 3 || ds[0].Message != "Unexpected token ','" || ds[0].Spans[0].Span != (source.Span{Start: 9, End: 10}) {
		t.Fatalf("missing original callback or sibling repairs: %v", ds)
	}
	for i, end := range []int{12, 15} {
		if d := ds[i+1]; d.Message != "Expected right-hand expression after '+'" || d.Spans[0].Span != (source.Span{Start: end, End: end}) {
			t.Fatalf("missing sibling at %d: %v", end, d)
		}
	}
}

func TestParserLiteralDiagnosticLimit(t *testing.T) {
	c := mustNewCompiler(t)
	q := "RETURN [" + strings.Repeat("1+,", 12) + "]"
	ds := diagnosticsForEdit(t, c, q)
	if len(ds) != 11 || ds[10].Message != "Too many errors" {
		t.Fatalf("diagnostics at the compiler limit: %v", ds)
	}
	for i, d := range ds[:10] {
		end := 10 + 3*i
		if d.Message != "Expected right-hand expression after '+'" || d.Spans[0].Span != (source.Span{Start: end, End: end}) {
			t.Fatalf("diagnostic %d: %+v", i, d)
		}
	}
}

func TestDiagnosticBudgetAllowsRecoveryCallbacks(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		name        string
		functions   int
		repairFirst bool
		wantCutoff  bool
	}{
		{"exact limit", 10, false, false},
		{"first repaired", 10, true, false},
		{"processing cutoff", 11, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var query strings.Builder
			var starts []int
			for i := range tc.functions {
				fmt.Fprintf(&query, "FUNC f%d() { LET y = ", i)
				if i == 0 && tc.repairFirst {
					query.WriteString("[]")
				} else {
					starts = append(starts, query.Len())
					query.WriteByte(']')
				}
				query.WriteString(" RETURN FOR x IN [1] RETURN x }\n")
			}
			query.WriteString("RETURN 1")
			q := query.String()
			issues := diagnosticsForEdit(t, c, q)
			wantCount := min(10, len(starts))
			if tc.wantCutoff {
				wantCount++
			}
			if len(issues) != wantCount {
				t.Fatalf("diagnostics = %v, want %d", issues, wantCount)
			}
			if tc.wantCutoff {
				notice := issues[len(issues)-1]
				if notice.Kind != parserd.SyntaxError || notice.Message != "Diagnostic processing limit reached" || notice.Hint != "Some parser reports were not classified." || notice.Source.Content() != q || len(notice.Spans) != 0 {
					t.Fatalf("cutoff notice = %+v", *notice)
				}
				issues = issues[:len(issues)-1]
			}
			for i, issue := range issues {
				want := diagnostics.NewMainErrorSpan(source.Span{Start: starts[i], End: starts[i] + 1}, "unexpected token")
				if issue.Kind != parserd.SyntaxError || issue.Message != "Unexpected token ']'" || !slices.Equal(issue.Spans, []diagnostics.ErrorSpan{want}) {
					t.Fatalf("diagnostic %d = %+v", i, *issue)
				}
			}
		})
	}
}

func TestParserDiagnosticTokenEdits(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		program string
		remove  []string
	}{
		{"FOR x IN [1] FILTER x > 0 SORT x RETURN {a: x}", []string{"IN", "]", ">", "SORT", "}"}},
		{"RETURN WAITFOR VALUE @doc[~ css`.x`] WHEN LENGTH(.) > 0 TIMEOUT 1", []string{"VALUE", "~", "]", "WHEN", ">", "TIMEOUT"}},
		{"FUNC f(x) => x + 1 LET y = f(2) RETURN {v: y}", []string{"=>", " + ", "LET", " = ", ":", "}"}},
		{"RETURN {v: FAIL() ON ERROR RETURN 0}", []string{"()", "ERROR", "0", "}"}},
	} {
		if ds := diagnosticsForEdit(t, c, tc.program); len(ds) != 0 {
			t.Fatalf("valid edit seed %q: %v", tc.program, ds)
		}
		for _, token := range tc.remove {
			index := strings.Index(tc.program, token)
			if index < 0 {
				t.Fatalf("missing edit token %q in %q", token, tc.program)
			}
			diagnosticsForEdit(t, c, tc.program[:index]+tc.program[index+len(token):])
			diagnosticsForEdit(t, c, tc.program[:index]+"§ "+tc.program[index:])
		}
	}
}

func TestUnfinishedRecoveryKeywordAfterProperty(t *testing.T) {
	c := mustNewCompiler(t)
	q := "RETURN {a: FAIL() o"
	ds := diagnosticsForEdit(t, c, q)
	if len(ds) != 1 || ds[0].Message != "Unexpected end of input" || ds[0].Spans[0].Span != (source.Span{Start: len(q), End: len(q)}) {
		t.Fatalf("ambiguous property suffix: %v", ds)
	}
	if ds := diagnosticsForEdit(t, c, q+"n error return 0}"); len(ds) != 0 {
		t.Fatalf("completed property recovery: %v", ds)
	}
}

func BenchmarkParserDiagnosticEdits(b *testing.B) {
	c := mustNewCompiler(b)
	for _, tc := range []struct {
		name, program string
		invalid       bool
	}{
		{"nested", "RETURN {a: [{b: SUM(1)}]}", false},
		{"nested-open", "RETURN {a: [{b: SUM(1)}", true},
		{"nested-operands", "RETURN {a: [1 ??, 2 ??]}", true},
		{"mixed-entries", "RETURN [1 +, 2 +, 3 4]", true},
		{"multiple", "LET a = LET b = RETURN 1 ??", true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			src := source.NewAnonymous(tc.program)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := c.Compile(b.Context(), src); (err != nil) != tc.invalid {
					b.Fatalf("unexpected compile result: %v", err)
				}
			}
		})
	}
}
