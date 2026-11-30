package compiler_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

const (
	unexpectedTokenHint = "Check the syntax at this token."
	unexpectedEndHint   = "Complete the unfinished syntax before the end of the query."
	completeQueryHint   = "The query is already complete before this token."

	// A token quote holds at most 32 runes, each displayed in at most ten bytes,
	// and an elision. The rest of a fallback message is short.
	maxFallbackMessageBytes = 32*len(`\U0010FFFF`) + len("…") + 128
)

// Parser reports that no matcher classifies describe the offender without
// ANTLR's report text, rule names or expected-token dumps.
func TestParserFallbackDiagnostics(t *testing.T) {
	c := mustNewCompiler(t)
	for _, tc := range []struct {
		query, message, hint, label string
		start, end                  int
	}{
		// Extraneous and mismatched input where only the end of input may follow.
		{"return 1 ]", "Unexpected token ']'", completeQueryHint, "unexpected token", 9, 10},
		{"return 4 §", "Unexpected token '§'", completeQueryHint, "unexpected token", 9, 11},
		{"RETURN 2; LET x = 1", "Unexpected token ';'", completeQueryHint, "unexpected token", 8, 9},
		// Broad expected-token sets do not reach the hint.
		{"return 1 ** 2", "Unexpected token '*'", unexpectedTokenHint, "unexpected token", 10, 11},
		{"LET a = ]\nRETURN 1", "Unexpected token ']'", unexpectedTokenHint, "unexpected token", 8, 9},
		// A small literal set names the expected tokens.
		{"let p", "Unexpected end of input", "Expected '='.", "unexpected end of input", 5, 5},
		{"return {a: F() o error return 0}", "Unexpected token 'o'", "Expected ',' or '}'.", "unexpected token", 15, 16},
		// Failed predictions and predicates.
		{"return {a: 1, b: 2 3}", "Unexpected token '3'", unexpectedTokenHint, "unexpected token", 19, 20},
		{"return math::", "Unexpected end of input", unexpectedEndHint, "unexpected end of input", 13, 13},
		{"   \n", "Unexpected end of input", unexpectedEndHint, "unexpected end of input", 4, 4},
		{"for x in [1] filter x >", "Unexpected token 'filter'", unexpectedTokenHint, "unexpected token", 13, 19},
		// Single-token insertion.
		{"let products  []\nreturn products", "Expected '=' before '['", "Check whether '=' is missing before this token.", "expected '='", 14, 15},
		// Token text is escaped for display.
		{"RETURN 1 \"a\tb\nc\"", `Unexpected token '"a\tb\nc"'`, completeQueryHint, "unexpected token", 9, 16},
		{"RETURN 1 \u200b", "Unexpected token '\\u200B'", completeQueryHint, "unexpected token", 9, 12},
	} {
		t.Run(tc.query, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, tc.query)
			if len(ds) != 1 {
				t.Fatalf("expected one diagnostic, got %v", ds)
			}
			d := ds[0]
			if d.Kind != parserd.SyntaxError || d.Message != tc.message || d.Hint != tc.hint || len(d.Spans) != 1 || !d.Spans[0].Main ||
				d.Spans[0].Label != tc.label || d.Spans[0].Span != (source.Span{Start: tc.start, End: tc.end}) {
				t.Fatalf("got %q / %q / %q at %+v", d.Message, d.Hint, d.Spans[0].Label, d.Spans[0].Span)
			}
		})
	}
}

// The published diagnostic and its location do not depend on the size of the
// malformed expression around the defect.
func TestParserDiagnosticsIndependentOfExpressionSize(t *testing.T) {
	c := mustNewCompiler(t)
	// The expected span is given relative to the end of the source.
	for _, tc := range []struct {
		name, prefix, entry, suffix, message string
		start, end                           int
	}{
		{"prediction", "RETURN {", "k: 1, ", "b: 2 3}", "Unexpected token '3'", 2, 1},
		{"object", "RETURN {", "k: 1, ", "tail: FAIL() ON ERROR RETURN 0", "Unclosed object literal", 0, 0},
		{"array", "RETURN [", "1, ", "1", "Unclosed array literal", 0, 0},
		{"operand", "RETURN 1", " + 1", " +", "Expected right-hand expression after '+'", 0, 0},
		{"closer", "RETURN 1", " + 1", " )", "Unexpected token ')'", 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, kib := range []int{1, 8, 32} {
				q := tc.prefix + strings.Repeat(tc.entry, (kib<<10)/len(tc.entry)) + tc.suffix
				ds := diagnosticsForEdit(t, c, q)
				if len(ds) != 1 {
					t.Fatalf("%d KiB: expected one diagnostic, got %d", kib, len(ds))
				}
				d := ds[0]
				if d.Message != tc.message || d.Spans[0].Span != (source.Span{Start: len(q) - tc.start, End: len(q) - tc.end}) {
					t.Fatalf("%d KiB: got %q at %+v", kib, d.Message, d.Spans[0].Span)
				}
			}
		})
	}
}

// A single long token is quoted by a bounded prefix wherever a diagnostic
// names it.
func TestParserDiagnosticsQuoteLargeTokensBriefly(t *testing.T) {
	c := mustNewCompiler(t)
	text := strings.Repeat("x", 64<<10)
	accented := strings.Repeat("é", 100)
	private := strings.Repeat(string(rune(0x10fffd)), 100)
	name := strings.Repeat("v", 64<<10)
	for _, tc := range []struct {
		name, query, message string
	}{
		{"offender", `RETURN 1 "` + text + `"`, `Unexpected token '"` + text[:31] + `…'`},
		{"multibyte", `RETURN 1 '` + accented + `'`, `Unexpected token ''` + strings.Repeat("é", 31) + `…'`},
		{"escaped", `RETURN 1 "` + private + `"`, `Unexpected token '"` + strings.Repeat(`\U0010FFFD`, 31) + `…'`},
		{"name", "LET " + name + " =", "Expected expression after '=' for variable '" + name[:32] + "…'"},
		{"prediction", `RETURN {a: "` + text + `" b: 1}`, "Expected ',' between object properties"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, tc.query)
			if len(ds) != 1 || ds[0].Message != tc.message || !utf8.ValidString(ds[0].Message) {
				t.Fatalf("got %v", ds)
			}
		})
	}
}

// A token that recovery inserts at the end of input is named there.
func TestParserMissingTokenFallbackAtEnd(t *testing.T) {
	c := mustNewCompiler(t)
	ds := diagnosticsForEdit(t, c, "func f(x { return x")
	if len(ds) != 2 || ds[0].Message != "Unclosed function parameter list" {
		t.Fatalf("got %v", ds)
	}

	d := ds[1]
	if d.Message != "Expected '}' at end of input" || d.Hint != "Add '}' to complete the query." || len(d.Spans) != 1 ||
		d.Spans[0].Label != "missing '}'" || d.Spans[0].Span != (source.Span{Start: 19, End: 19}) {
		t.Fatalf("got %q / %q / %q at %+v", d.Message, d.Hint, d.Spans[0].Label, d.Spans[0].Span)
	}
}

func TestParserFallbacksKeepIndependentErrors(t *testing.T) {
	c := mustNewCompiler(t)
	ds := diagnosticsForEdit(t, c, "LET a = ]\nLET b = ]\nRETURN 1")
	want := []struct {
		message    string
		start, end int
	}{{"Unexpected token ']'", 8, 9}, {"Unexpected token 'b'", 14, 15}, {"Unexpected token ']'", 18, 19}}
	if len(ds) != len(want) {
		t.Fatalf("got %v", ds)
	}
	for i, w := range want {
		if ds[i].Message != w.message || ds[i].Spans[0].Span != (source.Span{Start: w.start, End: w.end}) {
			t.Fatalf("diagnostic %d: got %q at %+v", i, ds[i].Message, ds[i].Spans[0].Span)
		}
	}
}

// checkPublishedSyntaxDiagnostic rejects ANTLR report text and unbounded
// fallback messages in a published diagnostic.
func checkPublishedSyntaxDiagnostic(d *diagnostics.Diagnostic) error {
	if d.Kind != parserd.SyntaxError {
		return nil
	}

	for _, report := range []string{"Syntax error:", "no viable alternative", "extraneous input", "mismatched input", "failed predicate"} {
		if strings.Contains(d.Message, report) || strings.Contains(d.Hint, report) {
			return fmt.Errorf("published ANTLR report %q", d.Message)
		}
	}

	if (strings.HasPrefix(d.Message, "Unexpected ") || strings.HasPrefix(d.Message, "Expected ")) && len(d.Message) > maxFallbackMessageBytes {
		return fmt.Errorf("unbounded message of %d bytes", len(d.Message))
	}

	return nil
}
