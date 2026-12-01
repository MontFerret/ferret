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

// A parser report whose offender follows the skipped input loses only the
// repairs at that boundary.
func TestLexicalFailureExplainsOnlyItsBoundary(t *testing.T) {
	failure := lexicalFailure{start: 10, resume: 11}
	for _, tc := range []struct {
		d     *diagnostics.Diagnostic
		wants bool
	}{
		{syntaxAt(10, 10), true},
		{syntaxAt(11, 11), true},
		{syntaxAt(10, 11), true},
		{syntaxAt(9, 9), false},
		{syntaxAt(3, 12), false},
		{syntaxAt(12, 12), false},
		{&diagnostics.Diagnostic{Message: "no location"}, false},
	} {
		if got := failure.explains(tc.d); got != tc.wants {
			t.Fatalf("%+v: explains = %v", tc.d.Spans, got)
		}
	}
}

// The lexer reads ahead of the parser. Diagnostics that start before a
// recorded lexical failure precede it; the collection keeps its identity.
func TestErrorHandlerOrdersSyntaxErrorsAroundLexicalFailures(t *testing.T) {
	src := source.New("lexical.fql", strings.Repeat("x", 64))
	handler := NewErrorHandler(src, 10)
	collection := handler.Errors()

	handler.Add(syntaxAt(2, 3))
	handler.addLexical(lexicalAt(20))
	handler.addLexical(lexicalAt(40))
	handler.Add(syntaxAt(30, 30))
	handler.Add(syntaxAt(5, 6))
	handler.Add(syntaxAt(40, 41))
	handler.Add(syntaxAt(50, 50))
	handler.Add(&diagnostics.Diagnostic{Message: "no location"})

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
	handler.Add(syntaxAt(1, 2))
	handler.Add(syntaxAt(2, 3))
	handler.Add(syntaxAt(3, 4))

	if got, want := mainStarts(handler), []int{1, 2, 50, -1}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	if last := handler.Errors().Last(); last.Message != "Too many errors" {
		t.Fatalf("last diagnostic %q", last.Message)
	}
}
