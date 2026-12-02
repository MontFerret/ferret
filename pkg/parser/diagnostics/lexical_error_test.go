package diagnostics

import (
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// The listener reports the backslash itself, in rune offsets of the source.
func TestLexicalErrorReportsIncompleteTemplateEscape(t *testing.T) {
	for _, tc := range []struct {
		query string
		start int
	}{
		{"`\\", 1},
		{"`abc\\", 4},
		{"`é😀\\", 3},
		{"`a\r\nb\\", 5},
		{"`a${`b\\", 6},
		{"`" + strings.Repeat("x", 64<<10) + "\\", 1 + 64<<10},
	} {
		handler := lexWithErrorListener(t, tc.query)
		if handler.Errors().Size() != 1 {
			t.Fatalf("%.40q: got %d diagnostics", tc.query, handler.Errors().Size())
		}

		d := handler.Errors().First()
		want := diagnostics.NewMainErrorSpan(source.Span{Start: tc.start, End: tc.start + 1}, "incomplete escape sequence")
		if d.Kind != SyntaxError || d.Message != incompleteTemplateEscapeMessage || d.Hint != incompleteTemplateEscapeHint ||
			len(d.Spans) != 1 || d.Spans[0] != want || d.Source.ID() != handler.src.ID() {
			t.Fatalf("%.40q: got %+v", tc.query, *d)
		}
	}
}

// Any other failure is described by the first character the lexer skipped.
// FQL has no such failure, so the lexer's state is set up directly.
func TestLexicalErrorDescribesOtherFailures(t *testing.T) {
	for _, tc := range []struct {
		query, shown string
		start, index int
		end          int
	}{
		// Recovery skips one more character after a failed match.
		{"x\x01yz", `\u0001`, 1, 2, 3},
		{"x😀y", "😀", 1, 1, 2},
		{"x\U0010FFFDy", `\U0010FFFD`, 1, 2, 3},
		// A match that reaches the end of input skips nothing more.
		{"xab", "a", 1, 3, 3},
	} {
		src := source.New("lexical.fql", tc.query)
		handler := NewErrorHandler(src, 10)
		listener := NewErrorListener(src, handler, NewTokenHistory(64))
		lexer := fql.NewFqlLexer(antlr.NewInputStream(tc.query))
		lexer.TokenStartCharIndex = tc.start
		lexer.GetInputStream().Seek(tc.index)
		listener.SyntaxError(lexer.BaseLexer, nil, 1, tc.start, "token recognition error at: 'ignored'", nil)

		d := handler.Errors().First()
		want := diagnostics.NewMainErrorSpan(source.Span{Start: tc.start, End: tc.end}, "unexpected character")
		if handler.Errors().Size() != 1 || d.Message != "Unexpected character '"+tc.shown+"'" ||
			d.Hint != "Remove or replace this character." || len(d.Spans) != 1 || d.Spans[0] != want {
			t.Fatalf("%q: got %+v", tc.query, *d)
		}
	}
}

// An independent delimiter repair at exactly the same insertion point survives.
func TestTemplateEscapeExplainsOnlyMatchingRepairs(t *testing.T) {
	listener := ErrorListener{escapeEnd: 11}

	for _, tc := range []struct {
		name       string
		start, end int
		repair     syntaxRepair
		want       bool
	}{
		{"template closer before escape", 10, 10, templateClosingRepair, true},
		{"template closer after escape", 11, 11, templateClosingRepair, true},
		{"generic EOF", 11, 11, genericEOFRepair, true},
		{"independent repair at EOF", 11, 11, noSyntaxRepair, false},
		{"highlighted failure", 10, 11, genericEOFRepair, false},
		{"earlier template closer", 9, 9, templateClosingRepair, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diagnostic := syntaxAt(tc.start, tc.end)
			diagnostic.Spans[0].Label = "label independent of repair"

			if got := listener.explainsTemplateRepair(tc.repair, diagnostic); got != tc.want {
				t.Errorf("repair explained = %v, want %v", got, tc.want)
			}
		})
	}
}

// The lexer reads ahead of the parser. Diagnostics that start before a
// recorded lexical failure precede it; the collection keeps its identity.
func TestErrorHandlerOrdersSyntaxErrorsAroundLexicalFailures(t *testing.T) {
	src := source.New("lexical.fql", strings.Repeat("x", 64))
	handler := NewErrorHandler(src, 10)
	collection := handler.Errors()

	handler.addRecognition(syntaxAt(2, 3), false)
	handler.addLexical(lexicalAt(20))
	handler.addLexical(lexicalAt(40))
	handler.addRecognition(syntaxAt(30, 30), false)
	handler.addRecognition(syntaxAt(5, 6), false)
	handler.addRecognition(syntaxAt(40, 41), false)
	handler.addRecognition(syntaxAt(50, 50), false)
	handler.addRecognition(&diagnostics.Diagnostic{Message: "no location"}, false)

	if got, want := mainStarts(handler), []int{2, 5, 20, 30, 40, 40, 50, -1}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	if handler.Errors() != collection || handler.Unwrap() != collection {
		t.Fatal("the handler replaced its collection")
	}
}

// Lexical failures count toward the limit, and the summary stays last.
func TestErrorHandlerLimitIncludesLexicalFailures(t *testing.T) {
	src := source.New("lexical.fql", strings.Repeat("x", 64))
	handler := NewErrorHandler(src, 3)

	handler.addLexical(lexicalAt(50))
	handler.addRecognition(syntaxAt(1, 2), false)
	handler.addRecognition(syntaxAt(2, 3), false)
	handler.addRecognition(syntaxAt(3, 4), false)

	if got, want := mainStarts(handler), []int{1, 2, 3, -1}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	assertLimitNotice(t, handler.Errors().Last(), src, SyntaxError, tooManyErrors, "Additional diagnostics were omitted.")
}

func TestErrorHandlerPublicationIsIndependentOfLexicalArrival(t *testing.T) {
	src := source.New("lexical.fql", strings.Repeat("x", 64))
	for _, limit := range []int{2, 4, 5, 10} {
		for _, eager := range []bool{false, true} {
			h := NewErrorHandler(src, limit)
			if eager {
				h.addLexical(lexicalAt(20))
			}

			for _, start := range []int{30, 15, 20, 5, 25} {
				h.addRecognition(syntaxAt(start, start), false)
			}
			if !eager {
				h.addLexical(lexicalAt(20))
			}

			want := map[int][]int{
				2:  {15, 5, -1},
				4:  {15, 5, 20, 20, -1},
				5:  {15, 5, 20, 20, 25, -1},
				10: {15, 5, 20, 30, 20, 25},
			}[limit]
			if got := mainStarts(h); !slices.Equal(got, want) {
				t.Fatalf("limit %d, eager %v: order %v, want %v", limit, eager, got, want)
			}
			if limit > 2 && h.Errors().Get(2).Message != "lexical" {
				t.Fatalf("limit %d, eager %v: lexical boundary follows a tied parser repair", limit, eager)
			}
			if limit < 10 {
				assertLimitNotice(t, h.Errors().Last(), src, SyntaxError, tooManyErrors, "Additional diagnostics were omitted.")
			}
		}
	}
}

func TestTemplateReconciliationAtCapacity(t *testing.T) {
	src := source.New("lexical.fql", "1234567890\\")
	h := NewErrorHandler(src, 1)
	listener := ErrorListener{handler: h, escapeEnd: 11}
	h.addLexical(lexicalAt(10))
	listener.addSyntaxError(syntaxAt(10, 10), templateClosingRepair)
	listener.addSyntaxError(syntaxAt(11, 11), genericEOFRepair)
	if h.Errors().Size() != 1 {
		t.Fatalf("derivative repairs overflowed the limit: %v", h.Errors())
	}

	listener.addSyntaxError(syntaxAt(10, 10), noSyntaxRepair)
	if h.Errors().Size() != 2 || h.Errors().First().Message != "lexical" {
		t.Fatalf("same-position independent repair: %v", h.Errors())
	}
	assertLimitNotice(t, h.Errors().Last(), src, SyntaxError, tooManyErrors, "Additional diagnostics were omitted.")
}

func TestLexerReportReadsOnlyTerminalEscape(t *testing.T) {
	for _, n := range []int{0, 8, 64 << 10} {
		q := "`" + strings.Repeat("😀", n) + "\\"
		input := &readProbe{CharStream: antlr.NewInputStream(q)}
		lexer := fql.NewFqlLexer(input)
		lexer.RemoveErrorListeners()
		local := &inspectionLexicalLimit{end: input.Size()}
		lexer.AddErrorListener(local)
		lexer.GetAllTokens()
		// ANTLR requests the inclusive interval [backslash, EOF]; the
		// input stream clamps the second boundary to the end of the text.
		if local.end != n+1 || input.longest != 2 || input.Index() != n+2 {
			t.Fatalf("%d runes: prefix end %d, longest read %d, index %d", n, local.end, input.longest, input.Index())
		}
	}
}

func lexWithErrorListener(t *testing.T, query string) *ErrorHandler {
	t.Helper()

	src := source.New("lexical.fql", query)
	handler := NewErrorHandler(src, 10)
	lexer := fql.NewFqlLexer(antlr.NewInputStream(query))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(NewErrorListener(src, handler, NewTokenHistory(64)))

	lexer.GetAllTokens()

	return handler
}

func syntaxAt(start, end int) *diagnostics.Diagnostic {
	return &diagnostics.Diagnostic{
		Kind:    SyntaxError,
		Message: "syntax",
		Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(source.Span{Start: start, End: end}, "")},
	}
}

func lexicalAt(start int) *diagnostics.Diagnostic {
	d := syntaxAt(start, start+1)
	d.Message = "lexical"

	return d
}

func mainStarts(handler *ErrorHandler) []int {
	var starts []int
	for _, d := range handler.Errors().Errors() {
		start, ok := mainSpanStart(d)
		if !ok {
			start = -1
		}

		starts = append(starts, start)
	}

	return starts
}
