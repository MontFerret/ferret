package compiler_test

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/formatter"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

const (
	incompleteEscape     = "Incomplete escape sequence in template literal"
	incompleteEscapeHint = "Complete the escape sequence or remove the trailing backslash, then add a closing '`'."
)

// The lexer cannot tokenize a template that ends in a backslash. Core reports
// the backslash itself instead of the unclosed template the parser then sees.
func TestLexicalDiagnosticReplacesDerivedParserReport(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		query      string
		start, end int
	}{
		{"return `abc\\", 11, 12},
		{"RETURN WAITFOR EVENT 'ready' IN `a\\", 34, 35},
		{"return `a\\", 9, 10},
		{"return `\\", 8, 9},
		{"return `é😀\\", 14, 15},
		{"return `line1\nabc\\", 17, 18},
		{"return `a\r\nb\\", 12, 13},
		{"return `\tx\\", 10, 11},
		{"return `a${`b\\", 13, 14},
		{"RETURN [`a\\", 10, 11},
		{"RETURN [1, `a\\", 13, 14},
		{"RETURN {a: `a\\", 13, 14},
		{"RETURN {a: [`x${`y\\", 18, 19},
		{"return @doc[~ css`a\\", 19, 20},
		{"LET doc = {}\nRETURN doc[~? css`.x\\", 33, 34},
		{"LET a = 1\nRETURN `${a}\\", 22, 23},
	} {
		t.Run(tc.query, func(t *testing.T) {
			program, err := c.Compile(t.Context(), source.New("lexical.fql", tc.query))
			if program != nil || err == nil {
				t.Fatal("a lexical failure produced a program")
			}

			ds := diagnosticsForEdit(t, c, tc.query)
			if len(ds) != 1 {
				t.Fatalf("got %v", ds)
			}

			checkIncompleteEscape(t, tc.query, ds[0], tc.start, tc.end)
		})
	}
}

// Recovery can report an earlier error and then stay silent at the end of
// input. The lexical failure is still published, after the earlier errors.
func TestLexicalDiagnosticKeepsIndependentErrors(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		query string
		first expectedSyntaxIssue
		start int
	}{
		{"LET a = [1 2]\nRETURN `x\\", expectedSyntaxIssue{"Expected ',' between array items", 10, 10}, 23},
		{"LET a = [1 2] RETURN `x\\", expectedSyntaxIssue{"Expected ',' between array items", 10, 10}, 23},
		{"RETURN [1 2, `a\\", expectedSyntaxIssue{"Expected ',' between array items", 9, 9}, 15},
		{"return ] `a\\", expectedSyntaxIssue{"Unexpected token ']'", 7, 8}, 11},
		{"LET x =\nRETURN `a\\", expectedSyntaxIssue{"Expected expression after '=' for variable 'x'", 7, 7}, 17},
		{"RETURN WAITFOR EVENT `a\\", expectedSyntaxIssue{"Expected 'IN' after event expression in WAITFOR EVENT", 15, 20}, 23},
		{"RETURN MATCH 1 { 1 => 2 3 => `a\\", expectedSyntaxIssue{"Expected ',' between MATCH arms", 23, 23}, 31},
		{"LET doc = {}\nRETURN QUERY `.x` IN doc USING `css\\", expectedSyntaxIssue{"Dialect after USING must be an identifier", 44, 45}, 48},
	} {
		t.Run(tc.query, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, tc.query)
			if len(ds) != 2 || ds[0].Message != tc.first.message || len(ds[0].Spans) != 1 || ds[0].Spans[0].Span != (source.Span{Start: tc.first.start, End: tc.first.end}) {
				t.Fatalf("got %v", ds)
			}

			checkIncompleteEscape(t, tc.query, ds[1], tc.start, tc.start+1)
		})
	}
}

// Completed escapes and templates compile, and other malformed text reaches
// the parser as tokens without a lexical failure.
func TestLexicalDiagnosticControls(t *testing.T) {
	c := mustNewCompiler(t)
	for _, q := range []string{
		"return `abc`",
		"return `abc\\\\`",
		"return `a\\``",
		"return `a\\\nb`",
		"return `a$`",
		"return `\\${1}`",
		"return `a${`b${'c'}`}d`",
		"return 'a\\'b'",
		"return \"a\\\\\"",
	} {
		if ds := diagnosticsForEdit(t, c, q); len(ds) != 0 {
			t.Fatalf("%q: %v", q, ds)
		}
	}

	for _, tc := range []struct {
		query string
		issue expectedSyntaxIssue
	}{
		// The default mode tokenizes a backslash.
		{"return `a${1\\", expectedSyntaxIssue{"Unexpected token '\\'", 12, 13}},
		{"return 'abc\\", expectedSyntaxIssue{"Unclosed string literal", 12, 12}},
		{"return `abc", expectedSyntaxIssue{"Unclosed string literal", 11, 11}},
		// Any character after a backslash completes the escape, so a lexical
		// failure can only end the input.
		{"RETURN `a\\\nRETURN 1", expectedSyntaxIssue{"Unclosed string literal", 19, 19}},
	} {
		ds := diagnosticsForEdit(t, c, tc.query)
		if len(ds) != 1 || ds[0].Message != tc.issue.message || len(ds[0].Spans) != 1 || ds[0].Spans[0].Span != (source.Span{Start: tc.issue.start, End: tc.issue.end}) {
			t.Fatalf("%q: got %v", tc.query, ds)
		}
	}
}

// Fixing one defect must leave the other repair in place.
func TestLexicalDiagnosticIndependentRepairs(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		q        string
		messages []string
	}{
		{"RETURN [1 2, `a\\", []string{"Expected ',' between array items", incompleteEscape}},
		{"RETURN [1, 2, `a\\", []string{incompleteEscape}},
		{"RETURN [1 2, `a`]", []string{"Expected ',' between array items"}},
		{"RETURN [1, 2, `a`]", nil},
		{"RETURN WAITFOR EVENT `a`", []string{"Expected 'IN' after event expression in WAITFOR EVENT"}},
		{"RETURN WAITFOR EVENT 'ready' IN `a`", nil},
		{"RETURN QUERY `.x` IN @doc USING `css`", []string{"Dialect after USING must be an identifier"}},
		{"RETURN QUERY `.x` IN @doc USING css", nil},
	} {
		var messages []string
		for _, d := range diagnosticsForEdit(t, c, tc.q) {
			messages = append(messages, d.Message)
		}
		if !slices.Equal(messages, tc.messages) {
			t.Errorf("%q: got %v, want %v", tc.q, messages, tc.messages)
		}
	}
}

func TestWaitForEveryInNestedTemplate(t *testing.T) {
	c := mustNewCompiler(t)
	for _, q := range []string{
		"RETURN WAITFOR EVENT `a${WAITFOR VALUE true}` IN @s EVERY 1s",
		"RETURN WAITFOR EVENT `a${WAITFOR EVENT 'x' IN @s}` IN @s EVERY 1s",
		"RETURN WAITFOR EVENT 'outer' IN `a${WAITFOR EVENT 'x' IN @s}` EVERY 1s",
		"RETURN WAITFOR EVENT 'outer' IN `a${WAITFOR EVENT 'x' IN @s EVERY 1s}`",
	} {
		t.Run(q, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, q)
			start := strings.Index(q, "EVERY")
			if len(ds) != 1 || ds[0].Message != "EVERY is not valid for WAITFOR EVENT" || len(ds[0].Spans) != 1 || ds[0].Spans[0].Span != (source.Span{Start: start, End: start + len("EVERY")}) {
				t.Fatalf("unexpected diagnostics: %v", ds)
			}

			if ds := diagnosticsForEdit(t, c, strings.Replace(q, " EVERY 1s", "", 1)); len(ds) != 0 {
				t.Fatalf("repaired wait: %v", ds)
			}
		})
	}
}

func TestTemplateOperandDiagnosticUsesParserTokens(t *testing.T) {
	c := mustNewCompiler(t)
	for _, literal := range []string{"`x${false}`", "`x${falſe}`"} {
		for _, tc := range []struct{ query, message, anchor, repair string }{
			{"RETURN QUERY `.x` IN @doc USING " + literal, "Dialect after USING must be an identifier", literal, "RETURN QUERY `.x` IN @doc USING css"},
			{"RETURN WAITFOR EVENT " + literal + " @source", "Expected 'IN' after event expression in WAITFOR EVENT", "@", "RETURN WAITFOR EVENT " + literal + " IN @source"},
		} {
			t.Run(tc.query, func(t *testing.T) {
				ds := diagnosticsForEdit(t, c, tc.query)
				start := strings.Index(tc.query, tc.anchor)
				if len(ds) != 1 || ds[0].Message != tc.message || len(ds[0].Spans) != 1 || ds[0].Spans[0].Span != (source.Span{Start: start, End: start + len(tc.anchor)}) {
					t.Fatalf("unexpected diagnostics: %v", ds)
				}

				if ds := diagnosticsForEdit(t, c, tc.repair); len(ds) != 0 {
					t.Fatalf("repaired query: %v", ds)
				}
			})
		}
	}
}

// The diagnostic does not grow with the template or the source before it.
func TestLexicalDiagnosticIndependentOfInputSize(t *testing.T) {
	c := mustNewCompiler(t)
	var prefix strings.Builder
	for i := 0; prefix.Len() < 64<<10; i++ {
		fmt.Fprintf(&prefix, "LET v%d = `a${%d}b`\n", i, i)
	}

	for _, q := range []string{
		"RETURN `" + strings.Repeat("é", 32<<10) + "\\",
		prefix.String() + "RETURN `x\\",
	} {
		ds := diagnosticsForEdit(t, c, q)
		if len(ds) != 1 {
			t.Fatalf("got %d diagnostics", len(ds))
		}

		checkIncompleteEscape(t, q, ds[0], len(q)-1, len(q))
	}
}

// Analyze still returns its partial snapshot. Its syntax tokens are those of
// the closed template up to the backslash, which the lexer skipped.
func TestLexicalDiagnosticKeepsPartialAnalysis(t *testing.T) {
	c := mustNewCompiler(t)
	broken, err := c.Analyze(source.New("lexical.fql", "LET a = 1\nRETURN `é${a}\\"))
	if err == nil || broken == nil || len(broken.Diagnostics()) != 1 || broken.Diagnostics()[0].Message != incompleteEscape {
		t.Fatalf("analysis %v, error %v", broken, err)
	}

	closed, err := c.Analyze(source.New("lexical.fql", "LET a = 1\nRETURN `é${a}`"))
	if err != nil {
		t.Fatal(err)
	}

	want := closed.SyntaxTokens()
	if len(want) == 0 {
		t.Fatal("the closed template returned no syntax tokens")
	}

	want = want[:len(want)-1]
	if got := broken.SyntaxTokens(); !slices.Equal(got, want) {
		t.Fatalf("syntax tokens %+v, want %+v", got, want)
	}
}

func TestDiagnosticBudgetKeepsPartialAnalysisWhenLexicalDiagnosticIsOmitted(t *testing.T) {
	c := mustNewCompiler(t)
	var prefix strings.Builder
	prefix.WriteString("// é\n")
	var starts []int
	for i := range 10 {
		fmt.Fprintf(&prefix, "LET x%d =", i)
		starts = append(starts, prefix.Len())
		prefix.WriteByte('\n')
	}

	query := prefix.String() + "RETURN `é\\"
	ds := diagnosticsForEdit(t, c, query)
	if len(ds) != 11 {
		t.Fatalf("diagnostics = %v", ds)
	}
	for i, issue := range ds[:10] {
		span := diagnostics.NewMainErrorSpan(source.Span{Start: starts[i], End: starts[i]}, "missing value")
		if issue.Message != fmt.Sprintf("Expected expression after '=' for variable 'x%d'", i) || !slices.Equal(issue.Spans, []diagnostics.ErrorSpan{span}) {
			t.Fatalf("diagnostic %d = %+v", i, *issue)
		}
	}
	notice := ds[10]
	if notice.Kind != parserd.SyntaxError || notice.Message != "Too many errors" || len(notice.Spans) != 0 || notice.Source.Content() != query {
		t.Fatalf("overflow notice = %+v", *notice)
	}

	analysis, err := c.Analyze(source.New("edit.fql", query))
	if err == nil || analysis == nil || !slices.EqualFunc(ds, analysis.Diagnostics(), sameEditDiagnostic) {
		t.Fatalf("partial analysis = %v, error = %v", analysis, err)
	}
	tokens := analysis.SyntaxTokens()
	repairedEscape, err := c.Analyze(source.New("edit.fql", prefix.String()+"RETURN `é`"))
	if err == nil || repairedEscape == nil || len(repairedEscape.Diagnostics()) != 10 {
		t.Fatalf("source at the exact budget = %v, error = %v", repairedEscape, err)
	}
	if !slices.EqualFunc(ds[:10], repairedEscape.Diagnostics(), func(a, b *diagnostics.Diagnostic) bool {
		return a.Kind == b.Kind && a.Message == b.Message && a.Hint == b.Hint && slices.Equal(a.Spans, b.Spans)
	}) {
		t.Fatalf("repair changed independent diagnostics: %v", repairedEscape.Diagnostics())
	}
	closedTokens := repairedEscape.SyntaxTokens()
	if len(closedTokens) == 0 || !slices.Equal(tokens, closedTokens[:len(closedTokens)-1]) {
		t.Fatalf("partial analysis lost tokens after saturation: %v", tokens)
	}
}

// Concurrent operations share no diagnostic state.
func TestLexicalDiagnosticsAreIsolatedAcrossOperations(t *testing.T) {
	c := mustNewCompiler(t)
	f, err := formatter.New()
	if err != nil {
		t.Fatal(err)
	}

	queries := []string{
		"return `abc\\",
		"return `abc`",
		"LET a = [1 2]\nRETURN `x\\",
		"RETURN WAITFOR EVENT `a\\",
		"RETURN {a: 1}",
		"return `é😀\\",
	}

	run := func(q string, i int) string {
		src := source.New(fmt.Sprintf("source-%d.fql", i), q)
		_, compileErr := c.Compile(t.Context(), src)
		analysis, analyzeErr := c.Analyze(src)
		formatErr := f.Format(io.Discard, src)

		var out strings.Builder
		for _, ds := range [][]*diagnostics.Diagnostic{collectDiagnostics(compileErr), analysis.Diagnostics(), collectDiagnostics(analyzeErr), collectDiagnostics(formatErr)} {
			for _, d := range ds {
				if d.Source.ID() != src.ID() {
					return "foreign source " + d.Source.Name()
				}

				fmt.Fprintf(&out, "%s %q %v|", d.Kind, d.Message, d.Spans)
			}
		}

		return out.String()
	}

	want := make([]string, len(queries))
	for i, q := range queries {
		want[i] = run(q, i)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			for range 20 {
				for i, q := range queries {
					if got := run(q, i); got != want[i] {
						errs <- fmt.Errorf("%q: got %s, want %s", q, got, want[i])

						return
					}
				}
			}
		})
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func checkIncompleteEscape(t *testing.T, q string, d *diagnostics.Diagnostic, start, end int) {
	t.Helper()

	want := diagnostics.NewMainErrorSpan(source.Span{Start: start, End: end}, "incomplete escape sequence")
	if d.Kind != parserd.SyntaxError || d.Message != incompleteEscape || d.Hint != incompleteEscapeHint ||
		len(d.Spans) != 1 || d.Spans[0] != want || q[start:end] != "\\" {
		t.Fatalf("got %+v", *d)
	}
}

func collectDiagnostics(err error) []*diagnostics.Diagnostic {
	var set *diagnostics.DiagnosticSet
	if errors.As(err, &set) {
		var ds []*diagnostics.Diagnostic
		for _, d := range set.Errors() {
			ds = append(ds, d)
		}

		return ds
	}

	var one *diagnostics.Diagnostic
	if errors.As(err, &one) {
		return []*diagnostics.Diagnostic{one}
	}

	return nil
}
