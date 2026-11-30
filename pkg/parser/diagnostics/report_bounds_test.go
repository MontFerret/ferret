package diagnostics

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

// readProbe records the longest range read from the source.
type readProbe struct {
	antlr.CharStream
	longest int
}

func (p *readProbe) GetText(start, stop int) string {
	p.longest = max(p.longest, stop-start+1)

	return p.CharStream.GetText(start, stop)
}

func (p *readProbe) GetTextFromInterval(i antlr.Interval) string {
	return p.GetText(i.Start, i.Stop)
}

func lexedTokens(input string) (*antlr.CommonTokenStream, *readProbe) {
	chars := &readProbe{CharStream: antlr.NewInputStream(input)}
	lexer := fql.NewFqlLexer(chars)
	lexer.RemoveErrorListeners()
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()
	chars.longest = 0

	return stream, chars
}

// Every start and offender pair reproduces ANTLR's quoted input, or its two
// ends when that input exceeds the excerpt bounds.
func TestPredictionExcerptMatchesANTLRInput(t *testing.T) {
	input := "RETURN {a: 1, // é comment\n\tb: 'x😀y', c: [1, 2, 3], d: FAIL() ON ERROR RETURN 0, e: `tpl ${1}`, f: {g: 1.5}, h: @param}"
	stream, chars := lexedTokens(input)
	limit := predictionExcerptHead + predictionExcerptTail
	for i := 0; i < stream.Size(); i++ {
		for j := i; j < stream.Size(); j++ {
			start, offending := stream.Get(i), stream.Get(j)
			got := predictionExcerpt(stream, start, offending)

			want := stream.GetTextFromTokens(start, offending)
			if start.GetTokenType() == antlr.TokenEOF {
				want = "<EOF>"
			} else if runes := []rune(want); len(runes) > limit {
				want = string(runes[:predictionExcerptHead]) + elision + string(runes[len(runes)-predictionExcerptTail:])
			}

			if got != want {
				t.Fatalf("tokens %d..%d: got %q, want %q", i, j, got, want)
			}
		}
	}

	if chars.longest > limit {
		t.Fatalf("read %d runes at once", chars.longest)
	}
}

func TestPredictionExcerptReadsBoundedRanges(t *testing.T) {
	big := strings.Repeat("x", 1<<20)
	for _, input := range []string{
		`RETURN "` + big + `" 1`,
		"RETURN {" + strings.Repeat("k: 1, ", 1<<16) + "b: 2 3}",
		"RETURN 1 + " + big,
	} {
		stream, chars := lexedTokens(input)
		first, last := stream.Get(0), stream.Get(stream.Size()-1)
		got := predictionExcerpt(stream, first, last)
		if utf8.RuneCountInString(got) != predictionExcerptHead+predictionExcerptTail+1 || !strings.HasPrefix(got, "RETURN ") || !utf8.ValidString(got) {
			t.Fatalf("excerpt %q", got)
		}

		if chars.longest > predictionExcerptTail {
			t.Fatalf("read %d runes at once", chars.longest)
		}
	}
}

func TestQuoteReportEscapesAfterBounding(t *testing.T) {
	if got := quoteReport("a\tb\nc\rd" + elision); got != `'a\tb\nc\rd`+elision+`'` {
		t.Fatalf("got %q", got)
	}
}

func TestBoundedReport(t *testing.T) {
	short := "extraneous input 'x' expecting <EOF>"
	if got := boundedReport(short); got != short {
		t.Fatalf("short report changed: %q", got)
	}

	prefix := "extraneous input '"
	suffix := "' expecting {',', '}'}"
	report := prefix + strings.Repeat("é", 4*reportEdgeBytes) + suffix
	got := boundedReport(report)
	if len(got) > 2*reportEdgeBytes+len(elision) || !strings.HasPrefix(got, prefix) || !strings.HasSuffix(got, suffix) ||
		!strings.Contains(got, elision) || !utf8.ValidString(got) {
		t.Fatalf("bounded report: %d bytes", len(got))
	}
}

// An oversized report keeps its family and expected-token set, which ANTLR
// renders from the grammar vocabulary.
func TestReportEdgeHoldsExpectedTokens(t *testing.T) {
	p := fql.NewFqlParser(nil)
	literals, symbols := p.GetLiteralNames(), p.GetSymbolicNames()
	names := []string{"<EOF>"}
	for token := 1; token < len(symbols); token++ {
		if token < len(literals) && literals[token] != "" {
			names = append(names, literals[token])
		} else {
			names = append(names, symbols[token])
		}
	}

	set := "{" + strings.Join(names, ", ") + "}"
	for _, part := range []string{"missing " + set + " at '", "' expecting " + set} {
		if len(part) > reportEdgeBytes {
			t.Fatalf("expected-token report needs %d bytes", len(part))
		}
	}
}

func TestTokenDisplay(t *testing.T) {
	invisible := string(rune(0x200b))
	for _, tc := range []struct{ input, want string }{
		{"abc", "abc"},
		{"'" + strings.Repeat("é", 40) + "'", "'" + strings.Repeat("é", 31) + elision},
		{`"a` + "\t" + `b` + "\n" + `c` + "\r" + `"`, `"a\tb\nc\r"`},
		{invisible, `\u200B`},
		{`"` + string(rune(0x100000)) + `0"`, `"\U001000000"`},
		{strings.Repeat("v", 1<<20), strings.Repeat("v", tokenDisplayRunes) + elision},
	} {
		stream, chars := lexedTokens(tc.input)
		if got := tokenDisplay(stream.Get(0)); got != tc.want {
			t.Fatalf("%.40q: got %q, want %q", tc.input, got, tc.want)
		}

		if chars.longest > tokenDisplayRunes {
			t.Fatalf("%.40q: read %d runes", tc.input, chars.longest)
		}

		if got := textDisplay(stream.Get(0).GetText()); got != tc.want {
			t.Fatalf("%.40q: text display %q, want %q", tc.input, got, tc.want)
		}
	}

	stream, _ := lexedTokens("")
	missing := antlr.NewCommonToken(&antlr.TokenSourceCharStreamPair{}, fql.FqlLexerCloseParen, antlr.TokenDefaultChannel, -1, -1)
	missing.SetText("<missing ')'>")
	if got := tokenDisplay(stream.Get(0)) + tokenDisplay(nil) + tokenDisplay(missing); got != "<missing ')'>" {
		t.Fatalf("EOF, nil and synthetic tokens: %q", got)
	}
}

// The longest display escapes every rune in ten bytes, the size of the largest
// code point escape.
func TestDisplayWorstCase(t *testing.T) {
	text := strings.Repeat(string(rune(0x10fffd)), 2*tokenDisplayRunes)
	want := tokenDisplayRunes*len(`\U0010FFFD`) + len(elision)
	if got := textDisplay(text); len(got) != want || !strings.HasSuffix(got, elision) {
		t.Fatalf("display of %d bytes, want %d: %q", len(got), want, got)
	}

	stream, _ := lexedTokens(`"` + text + `"`)
	if got := tokenDisplay(stream.Get(0)); len(got) != want-len(`\U0010FFFD`)+1 {
		t.Fatalf("token display of %d bytes: %q", len(got), got)
	}
}
