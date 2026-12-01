package diagnostics

import (
	"fmt"
	"slices"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/internal/sourceoffset"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type ErrorHandler struct {
	errors          *diagnostics.Diagnostics[*diagnostics.Diagnostic]
	linesWithErrors map[int]bool
	// Lexical failures recorded by addLexical. The lexer reads ahead of the
	// parser, so syntax errors that precede them can still be reported.
	lexical     []*diagnostics.Diagnostic
	lineOffsets sourceoffset.Prefix
	src         source.Source
	threshold   int
}

func NewErrorHandler(src source.Source, threshold int) *ErrorHandler {
	if threshold <= 0 {
		threshold = 10
	}

	return &ErrorHandler{
		src:       src,
		errors:    diagnostics.NewDiagnostics[*diagnostics.Diagnostic](5),
		threshold: threshold,
	}
}

func (h *ErrorHandler) Errors() *diagnostics.Diagnostics[*diagnostics.Diagnostic] {
	return h.errors
}

func (h *ErrorHandler) HasErrors() bool {
	return h.errors.Size() > 0
}

func (h *ErrorHandler) Unwrap() error {
	if h.errors.Size() == 0 {
		return nil
	}

	if h.errors.Size() == 1 {
		return h.errors.First()
	}

	return h.errors
}

// Add records err in encounter order, except that a diagnostic starting before
// a recorded lexical failure is placed ahead of it.
func (h *ErrorHandler) Add(err *diagnostics.Diagnostic) {
	h.add(err, false)
}

// addLexical records a lexical failure as soon as the lexer reaches it.
func (h *ErrorHandler) addLexical(err *diagnostics.Diagnostic) {
	h.add(err, true)
}

func (h *ErrorHandler) add(err *diagnostics.Diagnostic, lexical bool) {
	if err == nil {
		return
	}

	// If the number of errors exceeds the threshold, we stop adding new errors
	if h.errors.Size() > h.threshold {
		return
	}

	if err.Source.Empty() || err.Source.ID() != h.src.ID() {
		err.Source = h.src
	}

	if len(err.Spans) != 0 && !h.src.Empty() {
		if h.linesWithErrors == nil {
			h.linesWithErrors = make(map[int]bool)
		}

		for _, span := range err.Spans {
			pos := h.src.PositionAt(h.lineOffsets.Span(h.src.Content(), span.Span))
			h.linesWithErrors[pos.Line] = true
		}
	}

	h.insert(err)
	if lexical {
		h.lexical = append(h.lexical, err)
	}

	if h.errors.Size() == h.threshold {
		h.errors.Add(&diagnostics.Diagnostic{
			Message: "Too many errors",
			Kind:    SemanticError,
			Hint:    "Too many errors encountered during compilation.",
		})
	}
}

func (h *ErrorHandler) insert(err *diagnostics.Diagnostic) {
	at := h.errors.Size()
	if start, ok := mainSpanStart(err); ok && len(h.lexical) > 0 {
		for i, item := range h.errors.Errors() {
			if !slices.Contains(h.lexical, item) {
				continue
			}

			if lexicalStart, _ := mainSpanStart(item); start < lexicalStart {
				at = i

				break
			}
		}
	}

	if at == h.errors.Size() {
		h.errors.Add(err)

		return
	}

	items := make([]*diagnostics.Diagnostic, 0, h.errors.Size()+1)
	for _, item := range h.errors.Errors() {
		items = append(items, item)
	}

	// Keep the collection identity: callers may already hold it.
	*h.errors = *diagnostics.NewDiagnosticsOf(slices.Insert(items, at, err))
}

func mainSpanStart(err *diagnostics.Diagnostic) (int, bool) {
	for _, span := range err.Spans {
		if span.Main {
			return span.Span.Start, true
		}
	}

	return 0, false
}

func (h *ErrorHandler) Create(kind diagnostics.Kind, ctx antlr.ParserRuleContext, msg string) *diagnostics.Diagnostic {
	return &diagnostics.Diagnostic{
		Kind:    kind,
		Source:  h.src,
		Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(SpanFromRuleContext(ctx), "")},
		Message: msg,
	}
}

func (h *ErrorHandler) HasErrorOnLine(line int) bool {
	return h.linesWithErrors[line]
}

func (h *ErrorHandler) VariableNotUnique(ctx antlr.ParserRuleContext, name string) {
	// TODO: Add information where the variable was defined
	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("Variable '%s' is already defined", textDisplay(name)),
		Source:  h.src,
		Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(SpanFromRuleContext(ctx), "")},
		Kind:    NameError,
	})
}

func (h *ErrorHandler) VariableNotFound(token antlr.Token, name string) {
	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("Variable '%s' is not defined", textDisplay(name)),
		Source:  h.src,
		Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(SpanFromToken(token), "undefined variable")},
		Kind:    NameError,
		Hint:    "Did you forget to declare it?",
	})
}

// VariableUsedBeforeDeclaration reports a binding reference that resolves to a
// declaration which appears later in the same visible lexical scope.
func (h *ErrorHandler) VariableUsedBeforeDeclaration(token antlr.Token, name string, declaration antlr.ParserRuleContext) {
	spans := []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(SpanFromToken(token), "used before declaration"),
	}

	if declaration != nil {
		spans = append(spans, diagnostics.NewSecondaryErrorSpan(SpanFromRuleContext(declaration), "declared later"))
	}

	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("Variable '%s' is used before declaration", textDisplay(name)),
		Source:  h.src,
		Spans:   spans,
		Kind:    NameError,
		Hint:    "Move the declaration before this use.",
	})
}

func (h *ErrorHandler) DuplicateMatchBinding(ctx antlr.ParserRuleContext, name string) {
	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("duplicate binding '%s' in MATCH pattern", textDisplay(name)),
		Source:  h.src,
		Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(SpanFromRuleContext(ctx), "")},
		Kind:    NameError,
	})
}

func (h *ErrorHandler) DuplicateDestructuringBinding(
	ctx antlr.ParserRuleContext,
	first antlr.ParserRuleContext,
	name string,
) {
	spans := []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(SpanFromRuleContext(ctx), "duplicate binding"),
	}

	if first != nil {
		spans = append(spans, diagnostics.NewSecondaryErrorSpan(SpanFromRuleContext(first), "first bound here"))
	}

	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("duplicate binding \"%s\" in destructuring pattern", textDisplay(name)),
		Source:  h.src,
		Spans:   spans,
		Kind:    NameError,
	})
}

func (h *ErrorHandler) MissingReturnValue(ctx antlr.ParserRuleContext) {
	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("Expected expression after '%s'", tokenDisplay(ctx.GetStart())),
		Hint:    "Did you forget to provide a value to return?",
		Source:  h.src,
		Spans: []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(SpanFromRuleContext(ctx), "missing return value")},
		Kind: SyntaxError,
	})
}

func (h *ErrorHandler) InvalidRegexExpression(ctx antlr.ParserRuleContext, expression string) {
	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("Invalid regular expression: %s", textDisplay(expression)),
		Hint:    "Check the syntax of the regular expression.",
		Source:  h.src,
		Spans: []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(SpanFromRuleContext(ctx), "invalid regex")},
		Kind: SyntaxError,
	})
}

func (h *ErrorHandler) InvalidToken(token antlr.Token) {
	h.Add(&diagnostics.Diagnostic{
		Message: fmt.Sprintf("Invalid token: %s", tokenDisplay(token)),
		Hint:    "Check the syntax of the literal.",
		Source:  h.src,
		Spans: []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(SpanFromToken(token), "invalid token")},
		Kind: SyntaxError,
	})
}
