package diagnostics

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// Simple handler tests without complex ANTLR dependencies
func TestErrorHandler_BasicOperations(t *testing.T) {
	src := source.New("test.fql", "LET x = 1")

	// Test NewErrorHandler with various thresholds
	handler1 := NewErrorHandler(src, 5)
	if handler1 == nil {
		t.Fatal("NewErrorHandler() returned nil")
	}
	if handler1.threshold != 5 {
		t.Errorf("Expected threshold 5, got %d", handler1.threshold)
	}

	// Test with zero threshold (should default to 10)
	handler2 := NewErrorHandler(src, 0)
	if handler2.threshold != 10 {
		t.Errorf("Expected default threshold 10, got %d", handler2.threshold)
	}

	// Test with negative threshold (should default to 10)
	handler3 := NewErrorHandler(src, -5)
	if handler3.threshold != 10 {
		t.Errorf("Expected default threshold 10, got %d", handler3.threshold)
	}

	// Test initial state
	if handler1.HasErrors() {
		t.Error("New handler should not have errors")
	}

	if handler1.Errors().Size() != 0 {
		t.Error("New handler should have empty errors slice")
	}

	if handler1.Unwrap() != nil {
		t.Error("Unwrap() should return nil for no errors")
	}
}

func TestErrorHandler_AddNilError(t *testing.T) {
	src := source.New("test.fql", "LET x = 1")
	handler := NewErrorHandler(src, 10)

	// Adding nil error should be ignored
	handler.Add(nil)

	if handler.HasErrors() {
		t.Error("Adding nil error should not create errors")
	}
}

func TestErrorHandler_AddSingleError(t *testing.T) {
	src := source.New("test.fql", "LET x = 1")
	handler := NewErrorHandler(src, 10)

	err := &diagnostics.Diagnostic{
		Kind:    SyntaxError,
		Message: "test error",
		Source:  src,
		Spans: []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(source.Span{Start: 0, End: 3}, ""),
		},
	}

	handler.Add(err)

	if !handler.HasErrors() {
		t.Error("Handler should have errors after adding one")
	}

	errs := handler.Errors()
	if errs.Size() != 1 {
		t.Errorf("Handler should have 1 error, got %d", errs.Size())
	}

	if !errors.Is(err, errs.Get(0)) {
		t.Error("Added error should be the same as retrieved error")
	}

	// Test Unwrap with single error
	unwrapped := handler.Unwrap()

	if !errors.Is(unwrapped, err) {
		t.Error("Unwrap() should return the single error directly")
	}
}

func TestErrorHandler_AddMultipleErrors(t *testing.T) {
	src := source.New("test.fql", "LET x = 1")
	handler := NewErrorHandler(src, 10)

	err1 := &diagnostics.Diagnostic{
		Kind:    SyntaxError,
		Message: "error 1",
	}

	err2 := &diagnostics.Diagnostic{
		Kind:    NameError,
		Message: "error 2",
	}

	handler.Add(err1)
	handler.Add(err2)

	if handler.Errors().Size() != 2 {
		t.Errorf("Handler should have 2 errors, got %d", handler.Errors().Size())
	}

	// Test Unwrap with multiple errors
	unwrapped := handler.Unwrap()
	if unwrapped == nil {
		t.Fatal("Unwrap() should not return nil for multiple errors")
	}

	multiErr, ok := unwrapped.(*diagnostics.Diagnostics[*diagnostics.Diagnostic])
	if !ok {
		t.Error("Unwrap() should return *CompilationErrorSet for multiple errors")
	}

	if multiErr.Size() != 2 {
		t.Errorf("CompilationErrorSet should have 2 errors, got %d", multiErr.Size())
	}
}

func TestErrorHandler_HasErrorOnLine(t *testing.T) {
	src := source.New("test.fql", "LET x = 1\nRETURN x") // 2 lines
	handler := NewErrorHandler(src, 10)

	// Initially no errors on any line
	if handler.HasErrorOnLine(1) {
		t.Error("Should not have error on line 1 initially")
	}

	// Add error with span that affects line 1
	err := &diagnostics.Diagnostic{
		Kind:    SyntaxError,
		Message: "test error",
		Source:  src,
		Spans: []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(source.Span{Start: 0, End: 3}, ""), // Position 0-3 is on line 1
		},
	}

	handler.Add(err)

	if !handler.HasErrorOnLine(1) {
		t.Error("Should have error on line 1 after adding error")
	}
}

func TestErrorHandlerUnicodeLine(t *testing.T) {
	src := source.NewAnonymous("// 😀\n@")
	handler := NewErrorHandler(src, 10)
	span := diagnostics.NewMainErrorSpan(source.Span{Start: 5, End: 6}, "offending token")
	handler.Add(&diagnostics.Diagnostic{Source: src, Spans: []diagnostics.ErrorSpan{span}})

	if handler.HasErrorOnLine(1) || !handler.HasErrorOnLine(2) {
		t.Fatal("expected only line 2 to be marked for '@'")
	}
	if got := handler.Errors().First().Spans[0]; got != span {
		t.Fatalf("stored annotation = %+v, want parser coordinates %+v", got, span)
	}
}

func TestErrorHandler_ExceedThreshold(t *testing.T) {
	src := source.New("test.fql", "LET x = 1")
	handler := NewErrorHandler(src, 2) // Low threshold for testing

	// Add errors up to threshold
	err1 := &diagnostics.Diagnostic{
		Kind:    NameError,
		Message: "error 1",
	}
	err2 := &diagnostics.Diagnostic{
		Kind:    NameError,
		Message: "error 2",
	}

	handler.Add(err1)
	handler.Add(err2)

	errs := handler.Errors()
	if errs.Size() != 2 || errs.First() != err1 || errs.Last() != err2 {
		t.Fatalf("exactly two errors: %v", errs)
	}

	err3 := NewError(src, NameError, "omitted")
	handler.Add(err3)
	handler.Add(NewError(src, NameError, "also omitted"))

	if errs.Size() != 3 || errs.First() != err1 || errs.Get(1) != err2 || handler.Unwrap() != errs {
		t.Fatalf("overflow changed the retained errors or collection: %v", errs)
	}

	assertLimitNotice(t, errs.Last(), src, SemanticError, tooManyErrors, "Additional diagnostics were omitted.")
}

func TestParserReportAllowanceIsIndependentOfPublication(t *testing.T) {
	src := source.New("limit.fql", "first\nlater")
	h := NewErrorHandler(src, 1)
	listener := NewErrorListener(src, h, nil)
	collection := h.Errors()

	// The same source-only callback always describes the same repair. The
	// allowance includes the first one, and equality alone does not overflow.
	for range 1 + minimumAdditionalParserReports {
		listener.SyntaxError(nil, nil, 1, 0, "ignored", nil)
		if collection.Size() != 1 {
			t.Fatalf("duplicate callback spent a publication slot: %v", collection)
		}
	}

	for range 40 {
		listener.SyntaxError(nil, nil, 1, 0, "ignored", nil)
	}
	notice := collection.Last()
	if h.parserReports != 1+minimumAdditionalParserReports || collection.Size() != 2 {
		t.Fatalf("classified %d callbacks and published %d diagnostics", h.parserReports, collection.Size())
	}
	assertLimitNotice(t, notice, src, SyntaxError, processingLimitReached, "Some parser reports were not classified.")

	// A lexical failure still reaches admission. It supplies confirmed overflow
	// and can replace the tied repair despite the processing cutoff.
	h.addLexical(lexicalAt(0))
	if collection.Size() != 2 || h.Unwrap() != collection || collection.First().Message != "lexical" || collection.Last() != notice {
		t.Fatalf("late lexer report: %v", collection)
	}
	assertLimitNotice(t, notice, src, SyntaxError, tooManyErrors, "Additional diagnostics were omitted.")
}

func TestErrorHandlerLineLookupReflectsRetainedSpans(t *testing.T) {
	src := source.New("limit.fql", "é\nß\n\\")
	h := NewErrorHandler(src, 1)
	h.addLexical(lexicalAt(4))
	if !h.HasErrorOnLine(3) {
		t.Fatal("expected the retained escape on line 3")
	}

	h.addRecognition(syntaxAt(2, 3), false)
	if !h.HasErrorOnLine(2) || h.HasErrorOnLine(3) || !h.HasErrors() || !h.sawLexical {
		t.Fatalf("retained lines or lexical state after eviction: %v", h.Errors())
	}
}

func TestErrorHandlerInternalFailureSurvivesTheLimit(t *testing.T) {
	src := source.New("limit.fql", "0123")
	cause := errors.New("recovered failure")
	t.Run("failure does not fill the budget", func(t *testing.T) {
		h := NewErrorHandler(src, 1)
		failure := diagnostics.NewUnexpectedErrorWith(src, "internal failure", cause)
		ordinary := syntaxAt(1, 2)
		h.Add(failure)
		h.addRecognition(ordinary, false)
		if collection := h.Errors(); collection.Size() != 2 || collection.First() != failure || collection.Last() != ordinary {
			t.Fatalf("internal failure prevented admission: %v", mainStarts(h))
		}
	})

	for _, mode := range []string{"handler", "direct append"} {
		t.Run(mode, func(t *testing.T) {
			for _, next := range []struct {
				name  string
				start int
			}{
				{"admitted", 0},
				{"rejected", 3},
			} {
				t.Run(next.name, func(t *testing.T) {
					h := NewErrorHandler(src, 1)
					collection := h.Errors()
					first := syntaxAt(1, 2)
					h.addRecognition(first, false)
					h.addRecognition(syntaxAt(2, 3), false)
					notice := collection.Last()
					failure := diagnostics.NewUnexpectedErrorWith(src, "internal failure", cause)
					if mode == "handler" {
						h.Add(failure)
						if collection.Size() != 3 || collection.Get(1) != failure || collection.Last() != notice {
							t.Fatalf("internal failure did not precede the notice: %v", mainStarts(h))
						}
					} else {
						collection.Add(failure)
					}

					candidate := syntaxAt(next.start, next.start+1)
					h.addRecognition(candidate, false)
					want := first
					if next.start == 0 {
						want = candidate
					}
					if h.Errors() != collection || h.Unwrap() != collection || collection.Size() != 3 || collection.Last() != notice {
						t.Fatalf("retained count, trailing notice, or collection changed: %v", mainStarts(h))
					}
					ordinary, internal := collection.Get(0), collection.Get(1)
					if ordinary == failure {
						ordinary, internal = internal, ordinary
					}
					if ordinary != want || internal != failure {
						t.Fatalf("wrong ordinary error or lost the internal failure: %v", mainStarts(h))
					}
					if !errors.Is(h.Unwrap(), cause) {
						t.Fatal("internal failure lost its cause")
					}
					assertLimitNotice(t, notice, src, SyntaxError, tooManyErrors, "Additional diagnostics were omitted.")
				})
			}
		})
	}
}

func assertLimitNotice(t *testing.T, d *diagnostics.Diagnostic, src source.Source, kind diagnostics.Kind, message, hint string) {
	t.Helper()
	if d.Kind != kind || d.Message != message || d.Hint != hint || d.Source.ID() != src.ID() || len(d.Spans) != 0 {
		t.Fatalf("limit notice = %+v", *d)
	}
}
