package compiler_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"

	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestParserDiagnosticEvidence(t *testing.T) {
	c := mustNewCompiler(t)
	for _, test := range []struct {
		name, query, repaired string
		message, hint, label  string
		start, end            int
	}{
		{
			name:  "unrelated interpolation operand",
			query: "RETURN QUERY `x${1 + }` IN @doc", repaired: "RETURN QUERY `x${1 + 2}` IN @doc",
			message: "Unexpected token '+'", hint: "Check the syntax at this token.", label: "unexpected token", start: 19, end: 20,
		},
		{
			name:  "nested query does not supply outer IN",
			query: "RETURN QUERY `x${QUERY `a` IN @inner}` @doc", repaired: "RETURN QUERY `x${QUERY `a` IN @inner}` IN @doc",
			message: "Expected IN after query expression", label: "missing 'IN'", start: 38, end: 38,
		},
		{
			name:  "missing source even when the expected set includes literal kinds",
			query: "RETURN QUERY @stringliteral IN", repaired: "RETURN QUERY @stringliteral IN @doc",
			message: "Expected expression after IN", label: "missing expression", start: 30, end: 30,
		},
		{
			name:  "quote on a complete unspaced string",
			query: "RETURN [ 'xa'' ]", repaired: "RETURN [ 'xa' ]",
			message: "Unexpected token '''", hint: "Check the syntax at this token.", label: "unexpected token", start: 13, end: 14,
		},
		{
			name:  "quote on a complete spaced string",
			query: "RETURN [ 'x a'' ]", repaired: "RETURN [ 'x a' ]",
			message: "Unexpected token '''", hint: "Check the syntax at this token.", label: "unexpected token", start: 14, end: 15,
		},
		{
			name:  "missing opening quote",
			query: "LET i = { foo\": 1 }\nRETURN i", repaired: "LET i = { \"foo\": 1 }\nRETURN i",
			message: "Unclosed string literal", label: "missing opening '\"'", start: 10, end: 10,
		},
		{
			name:  "missing closing quote before a property colon",
			query: "LET i = { \"foo: 1 }\nRETURN i", repaired: "LET i = { \"foo\": 1 }\nRETURN i",
			message: "Unclosed string literal", label: "missing closing '\"'", start: 14, end: 14,
		},
		{
			name:  "while binding text inside a complete string",
			query: "LET text = \"FOR 123 WHILE TRUE\"\nRETURN ]", repaired: "LET text = \"FOR 123 WHILE TRUE\"\nRETURN text",
			message: "Unexpected token ']'", hint: "Check the syntax at this token.", label: "unexpected token", start: 39, end: 40,
		},
		{
			name:  "right-hand operand inside a wait with a real IN",
			query: "RETURN WAITFOR EVENT (1 + /* IN */ ) IN @source", repaired: "RETURN WAITFOR EVENT (1 + /* IN */ 2) IN @source",
			message: "Unexpected token 'EVENT'", hint: "Check the syntax at this token.", label: "unexpected token", start: 15, end: 20,
		},
		{
			name:  "missing closing bracket after a complete selector",
			query: "LET arr = [1, 2, 3]\nLET v = arr[1 + 2\nRETURN v", repaired: "LET arr = [1, 2, 3]\nLET v = arr[1 + 2]\nRETURN v",
			message: "Unclosed computed property expression", label: "missing ']'", start: 37, end: 37,
		},
		{
			name:  "incomplete selector cannot justify a closing bracket",
			query: "LET arr = [1, 2, 3]\nLET v = arr[1 +\nRETURN v", repaired: "LET arr = [1, 2, 3]\nLET v = arr[1 + 2]\nRETURN v",
			message: "Unexpected token '['", hint: "Check the syntax at this token.", label: "unexpected token", start: 31, end: 32,
		},
		{
			name:  "missing WITH value at EOF",
			query: "RETURN QUERY `.x` IN @doc WITH", repaired: "RETURN QUERY `.x` IN @doc WITH {}",
			message: "Expected query params expression after WITH", label: "missing expression", start: 26, end: 30,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			checkEvidenceIssue(t, c, test.query, test.message, test.hint, test.label, test.start, test.end)
			if got := diagnosticsForEdit(t, c, test.repaired); len(got) > 0 {
				t.Fatalf("repaired source produces %v", got)
			}
		})
	}
}

func TestParserEvidenceIgnoresReportLikeSource(t *testing.T) {
	c := mustNewCompiler(t)
	for _, value := range []string{
		"ordinary", "contains_in", "stringliteral", "backtickopen", "no viable alternative", "mismatched input",
		"failed predicate", "queryExpression", "forExpressionBody", "expecting {StringLiteral, BacktickOpen}", "… IN",
	} {
		t.Run(value, func(t *testing.T) {
			const prefix = "RETURN QUERY `.x` "
			token := fmt.Sprintf("%q", value)
			query := prefix + token + " IN @doc"
			display := token
			if runes := []rune(token); len(runes) > 32 {
				display = string(runes[:32]) + "…"
			}
			checkEvidenceIssue(t, c, query, "Unexpected token '"+display+"'", "Expected 'IN'.", "unexpected token", len(prefix), len(prefix)+len(token))
			comment := "/* " + value + " */ "
			query = "RETURN QUERY `x${1 + " + comment + "}` IN @doc"
			plus := strings.IndexByte(query, '+')
			checkEvidenceIssue(t, c, query, "Unexpected token '+'", "Check the syntax at this token.", "unexpected token", plus, plus+1)
		})
	}

	for _, id := range []string{"plain", "contains_in", "stringliteral", "backtickopen", "queryExpression", "forExpressionBody"} {
		const prefix = "RETURN QUERY `.x` "
		checkEvidenceIssue(t, c, prefix+id+" IN @doc", "Unexpected token '"+id+"'", "Expected 'IN'.", "unexpected token", len(prefix), len(prefix)+len(id))
	}

	if got := diagnosticsForEdit(t, c, "RETURN QUERY `.x` IN @doc"); len(got) > 0 {
		t.Fatalf("repaired query produces %v", got)
	}
}

func TestParserEvidenceAcrossExcerptBounds(t *testing.T) {
	c := mustNewCompiler(t)
	const seed = "RETURN [ 'x a'' ]"
	base := diagnosticsForEdit(t, c, seed)
	if len(base) != 1 || base[0].Message != "Unexpected token '''" {
		t.Fatalf("seed diagnostics: %v", base)
	}

	pieces := excerptPieces(seed)
	for _, value := range []string{" ", "é", "😀", "…", "\\'", "\\\\", "\n"} {
		for _, size := range []int{31, 32, 33, 63, 64, 65, 95, 96, 97, 2047, 2048, 2049, 4095, 4096, 4097} {
			v := excerptTransform(pieces, func(p excerptPiece) (string, string) {
				if p.kind == fql.FqlLexerStringLiteral {
					return "", "'x" + strings.Repeat(value, size) + "a'"
				}

				return "", p.text
			})
			got := diagnosticsForEdit(t, c, v.text)
			if err := compareExcerptVariant(base, got, v); err != nil {
				t.Errorf("%q repeated %d times: %v", value, size, err)
			}
		}
	}

	// These deletions also cross the byte limit of an inline ANTLR report.
	// The token display stays bounded and the highlight covers the whole token.
	const prefix = "RETURN QUERY `.x` "
	const reportOverhead = `extraneous input '""' expecting 'IN'`
	for _, size := range []int{2047, 2048, 2049, 4095, 4096, 4097} {
		const tail = " stringliteral"
		n := size - len(reportOverhead) - len(tail)
		token := `"` + strings.Repeat("é", n/2) + strings.Repeat("x", n%2) + tail + `"`
		display := `"` + strings.Repeat("é", 31) + "…"
		checkEvidenceIssue(t, c, prefix+token+" IN @doc", "Unexpected token '"+display+"'", "Expected 'IN'.",
			"unexpected token", len(prefix), len(prefix)+len(token))
	}

	const inner = "RETURN QUERY `x${QUERY `a` ın @inner}`"
	q := inner + " /* IN is here in a comment */ @doc"
	checkEvidenceIssue(t, c, q, "Expected IN after query expression", "", "missing 'IN'", len(inner), len(inner))
	if got := diagnosticsForEdit(t, c, inner+" ın @doc"); len(got) > 0 {
		t.Fatalf("Unicode case-folded repair produces %v", got)
	}
}

func checkEvidenceIssue(t *testing.T, c *compiler.Compiler, query, message, hint, label string, start, end int) {
	t.Helper()
	ds := diagnosticsForEdit(t, c, query)
	if len(ds) != 1 {
		t.Fatalf("%q: got %d diagnostics, want one", query, len(ds))
	}

	want := diagnostics.NewMainErrorSpan(source.Span{Start: start, End: end}, label)
	d := ds[0]
	if d.Kind != parserd.SyntaxError || d.Message != message || hint != "" && d.Hint != hint ||
		len(d.Spans) != 1 || d.Spans[0] != want {
		t.Fatalf("%q: got %q with hint %q and spans %+v, want %q with hint %q and span %+v", query, d.Message, d.Hint, d.Spans, message, hint, want)
	}
}
