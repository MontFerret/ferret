package compiler_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type (
	// excerptPiece is one lexed token of a program, located by its byte range.
	excerptPiece struct {
		text           string
		kind, channel  int
		start, end     int
		softIdentifier bool
	}

	// excerptVariant is a transformed program and the mapping of byte offsets
	// from the original program into it.
	excerptVariant struct {
		starts map[int]int
		ends   map[int]int
		text   string
	}
)

// Identifiers that the grammar's predicates read as keywords.
var excerptSoftKeywords = map[string]bool{
	"ON": true, "ERROR": true, "FAIL": true, "RETRY": true, "DELAY": true, "TIMEOUT": true, "COUNT": true,
	"EXISTS": true, "ONE": true, "EVERY": true, "BACKOFF": true, "JITTER": true, "RETURN": true,
}

// Padding characters that the transformations insert and comparisons remove.
var excerptPadding = strings.NewReplacer("_", "", "¤", "", "é", "", "😀", "", "…", "")

func excerptPieces(q string) []excerptPiece {
	var lexer antlr.TokenSource
	p := parser.New(q, func(stream antlr.TokenStream) antlr.TokenStream {
		lexer = stream.GetTokenSource()

		return stream
	})
	p.RemoveErrorListeners()
	offsets := make([]int, 0, len(q)+1)
	for i := range q {
		offsets = append(offsets, i)
	}
	offsets = append(offsets, len(q))

	var pieces []excerptPiece
	prev := 0
	for token := lexer.NextToken(); token.GetTokenType() != antlr.TokenEOF; token = lexer.NextToken() {
		start, end := offsets[token.GetStart()], offsets[token.GetStop()+1]
		if start > prev {
			pieces = append(pieces, excerptPiece{text: q[prev:start], kind: -1, start: prev, end: start})
		}

		text := q[start:end]
		pieces = append(pieces, excerptPiece{
			text: text, kind: token.GetTokenType(), channel: token.GetChannel(), start: start, end: end,
			softIdentifier: excerptSoftKeywords[strings.ToUpper(text)],
		})
		prev = end
	}

	if prev < len(q) {
		pieces = append(pieces, excerptPiece{text: q[prev:], kind: -1, start: prev, end: len(q)})
	}

	return pieces
}

// excerptTransform rebuilds a program from its pieces. Each piece may be
// preceded by inserted text and replaced.
func excerptTransform(pieces []excerptPiece, edit func(excerptPiece) (string, string)) excerptVariant {
	var b strings.Builder
	v := excerptVariant{starts: map[int]int{}, ends: map[int]int{0: 0}}
	for _, piece := range pieces {
		before, text := edit(piece)
		b.WriteString(before)
		v.starts[piece.start] = b.Len()
		b.WriteString(text)
		v.ends[piece.end] = b.Len()
	}

	v.text = b.String()

	return v
}

// offset maps an original byte offset. A boundary between two pieces maps to
// the end of the first piece for span ends and insertion points, and to the
// start of the second piece otherwise.
func (v excerptVariant) offset(original int, end bool) int {
	if mapped, ok := v.ends[original]; ok && end {
		return mapped
	}

	if mapped, ok := v.starts[original]; ok {
		return mapped
	}

	if mapped, ok := v.ends[original]; ok {
		return mapped
	}

	return -1
}

// excerptText removes the inserted padding and any quoted source, whose
// bounded display legitimately changes with the length of the quoted token.
func excerptText(text string) string {
	text = excerptPadding.Replace(text)
	if first, last := strings.IndexByte(text, '\''), strings.LastIndexByte(text, '\''); first >= 0 && last > first {
		text = text[:first] + text[last+1:]
	}

	return text
}

func excerptSyntaxDiagnostics(t *testing.T, ds []*diagnostics.Diagnostic) []*diagnostics.Diagnostic {
	t.Helper()
	var out []*diagnostics.Diagnostic
	for _, d := range ds {
		if d.Kind == parserd.SyntaxError {
			out = append(out, d)
		}
	}

	return out
}

func compareExcerptVariant(base, got []*diagnostics.Diagnostic, v excerptVariant) error {
	if len(got) != len(base) {
		return fmt.Errorf("%d diagnostics instead of %d", len(got), len(base))
	}

	for i, want := range base {
		d := got[i]
		if d.Kind != want.Kind || d.Note != want.Note || excerptText(d.Message) != excerptText(want.Message) ||
			excerptText(d.Hint) != excerptText(want.Hint) || len(d.Spans) != len(want.Spans) {
			return fmt.Errorf("diagnostic %d: %q / %q instead of %q / %q", i, d.Message, d.Hint, want.Message, want.Hint)
		}

		for j, span := range want.Spans {
			insertion := span.Span.Start == span.Span.End
			start, end := v.offset(span.Span.Start, insertion), v.offset(span.Span.End, true)
			if d.Spans[j].Main != span.Main || excerptText(d.Spans[j].Label) != excerptText(span.Label) ||
				d.Spans[j].Span.Start != start || d.Spans[j].Span.End != end {
				return fmt.Errorf("diagnostic %d span %d: %q at %v instead of %q at [%d,%d)", i, j, d.Spans[j].Label, d.Spans[j].Span, span.Label, start, end)
			}
		}
	}

	return nil
}

// A failed prediction quotes at most the first 32 and last 64 runes of its
// input. Lengthening tokens, comments and whitespace moves syntactic evidence
// across those limits without changing the defect, so the published
// diagnostics, their order and their locations must not change.
func TestParserDiagnosticsAcrossExcerptLimits(t *testing.T) {
	c := mustNewCompiler(t)
	pad := strings.Repeat
	transforms := []struct {
		edit func(n int) func(excerptPiece) (string, string)
		name string
	}{
		{name: "string", edit: func(n int) func(excerptPiece) (string, string) {
			return func(p excerptPiece) (string, string) {
				if p.kind == fql.FqlLexerStringLiteral {
					return "", p.text[:len(p.text)-1] + pad("¤", n) + p.text[len(p.text)-1:]
				}
				return "", p.text
			}
		}},
		{name: "unicode", edit: func(n int) func(excerptPiece) (string, string) {
			return func(p excerptPiece) (string, string) {
				if p.kind == fql.FqlLexerStringLiteral {
					return "", p.text[:len(p.text)-1] + pad("é😀", (n+1)/2) + p.text[len(p.text)-1:]
				}
				return "", p.text
			}
		}},
		{name: "report text", edit: func(n int) func(excerptPiece) (string, string) {
			return func(p excerptPiece) (string, string) {
				if p.kind == fql.FqlLexerStringLiteral && p.text[0] == '"' {
					return "", p.text[:len(p.text)-1] + "no_viable_alternative_at_input_'x'_mismatched_input…" + pad("¤", n) + p.text[len(p.text)-1:]
				}
				return "", p.text
			}
		}},
		{name: "identifier", edit: func(n int) func(excerptPiece) (string, string) {
			return func(p excerptPiece) (string, string) {
				if p.kind == fql.FqlLexerIdentifier && !p.softIdentifier {
					return "", p.text + pad("_", n)
				}
				return "", p.text
			}
		}},
		{name: "whitespace", edit: func(n int) func(excerptPiece) (string, string) {
			return func(p excerptPiece) (string, string) {
				if p.kind == fql.FqlLexerWhiteSpaces {
					return "", p.text + pad(" ", n)
				}
				return "", p.text
			}
		}},
		{name: "comment", edit: func(n int) func(excerptPiece) (string, string) {
			return func(p excerptPiece) (string, string) {
				switch p.kind {
				case fql.FqlLexerComma, fql.FqlLexerCloseParen, fql.FqlLexerCloseBracket, fql.FqlLexerCloseBrace:
					return "/*" + pad("c", n) + "*/", p.text
				}
				return "", p.text
			}
		}},
	}

	for _, q := range []string{
		// A missing comma before a string that ends the failed prediction.
		strings.Replace(playgroundObject+"}", ".textContent, '$'", ".textContent '$'", 1),
		"LET i = { foo\": }\nRETURN i",
		"LET a = \"x\"\nRETURN \"abc",
		"FOR x IN [1, 2] LIMIT 1, RETURN x",
		"FUNC f(x) y\nRETURN 1",
		"RETURN {a: 1, b: 2 3}",
		"RETURN {a: \"no viable alternative at input 'x'\", b: 2 3}",
		"LET products = []\nRETURN {name: \"Ferret\", version: 2",
		"LET a = [1 2]\nLET b = 1 +\nRETURN [a, b]",
		"LET a = ]\nLET b = ]\nRETURN 1",
		"LET o = {} RETURN o[]",
		"LET doc = {} RETURN doc[~ css()]",
		"LET r = 0..\nRETURN r",
		"FOR x IN [1, 2] COLLECT RETURN x",
		"RETURN F(,2)",
	} {
		base := excerptSyntaxDiagnostics(t, diagnosticsForEdit(t, c, q))
		if len(base) == 0 {
			t.Fatalf("%.80q: expected a syntax diagnostic", q)
		}

		pieces := excerptPieces(q)
		for _, transform := range transforms {
			for _, n := range []int{1, 31, 32, 33, 63, 64, 65, 95, 96, 97, 200} {
				v := excerptTransform(pieces, transform.edit(n))
				if v.text == q || !utf8.ValidString(v.text) {
					continue
				}

				got := excerptSyntaxDiagnostics(t, diagnosticsForEdit(t, c, v.text))
				if err := compareExcerptVariant(base, got, v); err != nil {
					t.Errorf("%.80q, %s padded by %d: %v", q, transform.name, n, err)
				}
			}
		}
	}
}
