package diagnostics

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"
)

// Parser diagnostics quote source text in two places: the recognition report
// that the listener classifies and the message it publishes. Both are bounded
// where the text is read, so neither the size of a malformed expression nor the
// length of a single token determines how much text a diagnostic extracts.
const (
	// A failed prediction quotes the tokens from the start of the attempted
	// alternative through the offender. Classification inspects keywords at the
	// start of that text and the tokens just before the offender, so an excerpt
	// longer than both bounds together keeps its two ends.
	predictionExcerptHead = 32
	predictionExcerptTail = 64

	// Other recognition reports quote one offending token beside the report
	// family and an expected-token set. An oversized report keeps this many bytes
	// at each end, which always contains the complete expected-token set.
	reportEdgeBytes = 2048

	// A published diagnostic quotes at most this many runes of a token.
	tokenDisplayRunes = 32

	// The marker cannot be mistaken for FQL syntax such as a spread.
	elision = "…"
)

var reportEscaper = strings.NewReplacer("\t", `\t`, "\n", `\n`, "\r", `\r`)

// predictionExcerpt returns the input ANTLR quotes for a failed prediction:
// every token, including hidden trivia, from start through the offender and
// stopping at EOF. Text beyond the excerpt bounds is elided without being read.
func predictionExcerpt(stream antlr.TokenStream, start, offending antlr.Token) string {
	if stream == nil || start == nil || offending == nil {
		return ""
	}

	if start.GetTokenType() == antlr.TokenEOF {
		return "<EOF>"
	}

	first := start.GetTokenIndex()
	last := min(offending.GetTokenIndex(), stream.Size()-1)
	limit := predictionExcerptHead + predictionExcerptTail

	// Every token before EOF spans at least one character, so this scan visits
	// at most limit+1 tokens.
	end, length := first, 0
	for ; end <= last && length <= limit; end++ {
		token := stream.Get(end)
		if token.GetTokenType() == antlr.TokenEOF {
			break
		}

		length += tokenLength(token)
	}

	if length <= limit {
		var excerpt strings.Builder
		for i := first; i < end; i++ {
			excerpt.WriteString(stream.Get(i).GetText())
		}

		return excerpt.String()
	}

	var head strings.Builder
	for i, remaining := first, predictionExcerptHead; remaining > 0; i++ {
		token := stream.Get(i)
		n := min(tokenLength(token), remaining)
		head.WriteString(tokenRange(token, 0, n))
		remaining -= n
	}

	for stream.Get(last).GetTokenType() == antlr.TokenEOF {
		last--
	}

	var tail []string
	for i, remaining := last, predictionExcerptTail; remaining > 0; i-- {
		token := stream.Get(i)
		n := tokenLength(token)
		taken := min(n, remaining)
		tail = append(tail, tokenRange(token, n-taken, n))
		remaining -= taken
	}

	head.WriteString(elision)
	for i := len(tail) - 1; i >= 0; i-- {
		head.WriteString(tail[i])
	}

	return head.String()
}

// quoteReport quotes report input the way ANTLR does, escaping tabs and line
// breaks.
func quoteReport(input string) string {
	return "'" + reportEscaper.Replace(input) + "'"
}

// boundedReport elides the middle of a recognition report that quotes an
// oversized token. Its family and expected-token set lie within one edge.
func boundedReport(msg string) string {
	if len(msg) <= 2*reportEdgeBytes {
		return msg
	}

	head := reportEdgeBytes
	for head > 0 && !utf8.RuneStart(msg[head]) {
		head--
	}

	tail := len(msg) - reportEdgeBytes
	for tail < len(msg) && !utf8.RuneStart(msg[tail]) {
		tail++
	}

	return msg[:head] + elision + msg[tail:]
}

// tokenDisplay returns token text for a published message. It reads at most
// tokenDisplayRunes runes, marks longer text with an elision and escapes
// characters that would not display, each in at most ten bytes.
func tokenDisplay(token antlr.Token) string {
	if token == nil {
		return ""
	}

	n := tokenLength(token)

	return displayText(tokenRange(token, 0, min(n, tokenDisplayRunes)), n > tokenDisplayRunes)
}

// textDisplay displays text that a diagnostic receives as a string, such as a
// binding name, the way tokenDisplay displays a token. It decodes at most
// tokenDisplayRunes runes.
func textDisplay(text string) string {
	end := 0
	for runes := 0; end < len(text) && runes < tokenDisplayRunes; runes++ {
		_, size := utf8.DecodeRuneInString(text[end:])
		end += size
	}

	return displayText(text[:end], end < len(text))
}

// displayText escapes characters that would not display and marks elided text.
func displayText(text string, elided bool) string {
	var display strings.Builder
	for _, r := range text {
		switch {
		case r == '\n':
			display.WriteString(`\n`)
		case r == '\r':
			display.WriteString(`\r`)
		case r == '\t':
			display.WriteString(`\t`)
		case unicode.IsGraphic(r):
			display.WriteRune(r)
		case r > 0xFFFF:
			fmt.Fprintf(&display, `\U%08X`, r)
		default:
			fmt.Fprintf(&display, `\u%04X`, r)
		}
	}

	if elided {
		display.WriteString(elision)
	}

	return display.String()
}

// tokenLength returns the length of a token's text in runes without reading it.
func tokenLength(token antlr.Token) int {
	if token.GetInputStream() == nil || token.GetStart() < 0 {
		return utf8.RuneCountInString(token.GetText())
	}

	return max(0, token.GetStop()-token.GetStart()+1)
}

// tokenRange returns the runes [from, to) of a token's text, reading only that
// range from the input.
func tokenRange(token antlr.Token, from, to int) string {
	if from >= to {
		return ""
	}

	input := token.GetInputStream()
	if input == nil || token.GetStart() < 0 {
		// Tokens without source positions carry short synthetic text.
		return string([]rune(token.GetText())[from:to])
	}

	return input.GetText(token.GetStart()+from, token.GetStart()+to-1)
}
