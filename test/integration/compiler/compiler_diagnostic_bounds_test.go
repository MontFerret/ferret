package compiler_test

import (
	"fmt"
	"regexp"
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

	// A quoted token holds at most 32 runes, each displayed in at most ten bytes,
	// and an elision (pkg/parser/diagnostics/report_bounds.go). A published field
	// quotes at most one token; the longest fixed wording is under 160 bytes.
	maxTokenDisplayBytes  = 32*len(`\U0010FFFF`) + len("…")
	maxPublishedTextBytes = maxTokenDisplayBytes + 256

	// The listener seeds every syntax diagnostic with the raw report and this
	// hint. A published diagnostic must have replaced both.
	seedMessagePrefix = "Syntax error: "
	seedHint          = "Check your syntax. Did you forget to write something?"
)

// leakedReport matches a field that is itself a recognition report rather than
// a Ferret message that quotes user text.
var leakedReport = regexp.MustCompile(`^(?:no viable alternative at input |extraneous input |mismatched input |missing .+ at '|rule [a-zA-Z]+ failed predicate|reportAmbiguity|token recognition error)`)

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
// names it, including the semantic messages that name a binding.
func TestParserDiagnosticsQuoteLargeTokensBriefly(t *testing.T) {
	c := mustNewCompiler(t)
	text := strings.Repeat("x", 64<<10)
	accented := strings.Repeat("é", 100)
	private := strings.Repeat(string(rune(0x10fffd)), 100)
	name := strings.Repeat("v", 64<<10)
	shown := name[:32] + "…"
	for _, tc := range []struct {
		name, query, message, hint string
	}{
		{"offender", `RETURN 1 "` + text + `"`, `Unexpected token '"` + text[:31] + `…'`, completeQueryHint},
		{"multibyte", `RETURN 1 '` + accented + `'`, `Unexpected token ''` + strings.Repeat("é", 31) + `…'`, completeQueryHint},
		{"escaped", `RETURN 1 "` + private + `"`, `Unexpected token '"` + strings.Repeat(`\U0010FFFD`, 31) + `…'`, completeQueryHint},
		{"name", "LET " + name + " =", "Expected expression after '=' for variable '" + shown + "'", "Did you forget to provide a value?"},
		{"prediction", `RETURN {a: "` + text + `" b: 1}`, "Expected ',' between object properties", ""},
		{"dialect", "LET doc = {} RETURN doc[~ " + name + "()]", "Expected query string after '" + shown + "'", "Provide a query string, e.g. doc[~ css`...`]."},
		{"dialect before string", "LET doc = {} RETURN doc[~ " + name + ` "x" y]`, "Expected query string after '" + shown + "'", "Provide a query string, e.g. doc[~ css`...`]."},
		{"property", "LET i = { " + name + ": }" + "\n" + "RETURN i", "Expected value after object property name", "Provide a value for the property, e.g. { " + shown + ": 123 }."},
		{"parenthesized property", "RETURN ({ " + name + ": })", "Expected value after object property name", "Provide a value for the property, e.g. { " + shown + ": 123 }."},
		{"range", "LET r = " + name + "..\nRETURN r", "Expected end value after '..' in range expression", "Provide an end value to complete the range, e.g. 1..10."},
		{"undefined", "RETURN " + name, "Variable '" + shown + "' is not defined", "Did you forget to declare it?"},
		{"redefined", "LET " + name + " = 1\nLET " + name + " = 2\nRETURN 1", "Variable '" + shown + "' is already defined", ""},
		{"used before declaration", "LET before = " + name + "\nLET " + name + " = 1\nRETURN before", "Variable '" + shown + "' is used before declaration", "Move the declaration before this use."},
		{"destructured", "LET [" + name + ", " + name + "] = [1, 2]\nRETURN 1", `duplicate binding "` + shown + `" in destructuring pattern`, ""},
		{"match binding", "RETURN MATCH { a: 1, b: 2 } { { a: " + name + ", b: " + name + " } => 1, _ => 0, }", "duplicate binding '" + shown + "' in MATCH pattern", ""},
		{"regex", `RETURN "a" =~ "` + "\t[é" + text + `"`, "Invalid regular expression: " + `\t[é` + text[:29] + "…", "Check the syntax of the regular expression."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := diagnosticsForEdit(t, c, tc.query)
			if len(ds) == 0 || ds[0].Message != tc.message || tc.hint != "" && ds[0].Hint != tc.hint {
				t.Fatalf("got %v", ds)
			}

			for _, d := range ds {
				fields := []string{d.Message, d.Hint, d.Note}
				for _, span := range d.Spans {
					fields = append(fields, span.Label)
				}
				for _, field := range fields {
					if len(field) > maxPublishedTextBytes || !utf8.ValidString(field) {
						t.Fatalf("published %d bytes: %.120q", len(field), field)
					}
				}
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

// The check rejects recognition reports and oversized fields, and accepts a
// message that quotes report-like text from the query.
func TestPublishedSyntaxDiagnosticCheck(t *testing.T) {
	long := strings.Repeat("x", maxPublishedTextBytes+1)
	syntax := func(message, hint, note, label string) *diagnostics.Diagnostic {
		return &diagnostics.Diagnostic{
			Kind: parserd.SyntaxError, Message: message, Hint: hint, Note: note,
			Spans: []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(source.Span{}, label)},
		}
	}

	for _, tc := range []struct {
		name     string
		d        *diagnostics.Diagnostic
		accepted bool
	}{
		{"seed message", syntax(seedMessagePrefix+"no viable alternative at input 'x'", unexpectedTokenHint, "", ""), false},
		{"seed hint", syntax("Unexpected token 'x'", seedHint, "", ""), false},
		{"mismatch report", syntax("mismatched input 'x' expecting 'y'", unexpectedTokenHint, "", ""), false},
		{"missing report", syntax("Unexpected token 'x'", "missing ')' at 'x'", "", ""), false},
		{"predicate report", syntax("rule forExpressionBody failed predicate: {p.x()}?", "", "", ""), false},
		{"ambiguity report", syntax("reportAmbiguity in expression: ambigAlts={1, 2}", "", "", ""), false},
		{"long message", syntax(long, "", "", ""), false},
		{"long hint", syntax("Unexpected token 'x'", long, "", ""), false},
		{"long note", syntax("Unexpected token 'x'", "", long, ""), false},
		{"long label", syntax("Unexpected token 'x'", "", "", long), false},
		{"quoted report text", syntax(`Unexpected token '"no viable alternative at input…'`, unexpectedTokenHint, "", "unexpected token"), true},
		{"specialized", syntax("Unclosed object literal", "Add a closing '}' to complete the object.", "", "missing '}'"), true},
		{"other kind", &diagnostics.Diagnostic{Kind: parserd.NameError, Message: long}, true},
	} {
		if err := checkPublishedSyntaxDiagnostic(tc.d); (err == nil) != tc.accepted {
			t.Errorf("%s: accepted %v, error %v", tc.name, err == nil, err)
		}
	}

	ds := diagnosticsForEdit(t, mustNewCompiler(t), `RETURN 1 "no viable alternative at input 'x' mismatched input"`)
	if len(ds) != 1 || !strings.HasPrefix(ds[0].Message, `Unexpected token '"no viable alternative`) {
		t.Fatalf("got %v", ds)
	}
}

// checkPublishedSyntaxDiagnostic rejects a published syntax diagnostic that
// carries a recognition report or a field longer than the display bounds allow.
// Text quoted from the query may itself read like a report.
func checkPublishedSyntaxDiagnostic(d *diagnostics.Diagnostic) error {
	if d.Kind != parserd.SyntaxError {
		return nil
	}

	if strings.HasPrefix(d.Message, seedMessagePrefix) || d.Hint == seedHint {
		return fmt.Errorf("published the recognition report %.120q", d.Message)
	}

	fields := []string{d.Message, d.Hint, d.Note}
	for _, span := range d.Spans {
		fields = append(fields, span.Label)
	}

	for _, field := range fields {
		if len(field) > maxPublishedTextBytes {
			return fmt.Errorf("published %d bytes: %.120q", len(field), field)
		}

		if leakedReport.MatchString(field) {
			return fmt.Errorf("published the recognition report %.120q", field)
		}
	}

	return nil
}
