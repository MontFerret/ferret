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
	errors        *diagnostics.Diagnostics[*diagnostics.Diagnostic]
	lexical       []*diagnostics.Diagnostic
	limitNotice   *diagnostics.Diagnostic
	src           source.Source
	threshold     int
	parserReports int
	// Lexer recognition stays authoritative even if admission omits its diagnostic.
	sawLexical bool
}

const (
	minimumAdditionalParserReports = 8
	tooManyErrors                  = "Too many errors"
	processingLimitReached         = "Diagnostic processing limit reached"
)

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
	return h.sawLexical || h.errors.Size() > 0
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

// Add retains ordinary diagnostics in encounter order up to the limit.
// Internal failures survive independently of that budget.
func (h *ErrorHandler) Add(err *diagnostics.Diagnostic) {
	h.add(err, SemanticError, false)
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
	if h.src.Empty() {
		return false
	}

	var offsets sourceoffset.Prefix
	for _, issue := range h.errors.Errors() {
		for _, span := range issue.Spans {
			pos := h.src.PositionAt(offsets.Span(h.src.Content(), span.Span))
			if pos.Line == line {
				return true
			}
		}
	}

	return false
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

// countParserReport bounds classification without depending on when the lexer
// runs. Reaching the allowance is reported only when a callback is skipped.
func (h *ErrorHandler) countParserReport() bool {
	h.restoreLimitNotice()
	if h.parserReports-h.threshold >= max(h.threshold, minimumAdditionalParserReports) {
		h.reportLimit(SyntaxError, false)

		return false
	}

	h.parserReports++

	return true
}

func (h *ErrorHandler) addLexical(err *diagnostics.Diagnostic) {
	h.sawLexical = true
	h.addRecognition(err, true)
}

func (h *ErrorHandler) addRecognition(err *diagnostics.Diagnostic, lexical bool) {
	// A localized correction can surface repeatedly during recovery. Distinct
	// corrections at one position can differ in their message or annotations.
	for _, other := range h.errors.Errors() {
		if other != nil && err.Kind == other.Kind && err.Message == other.Message && err.Hint == other.Hint && err.Note == other.Note && slices.Equal(err.Spans, other.Spans) {
			h.restoreLimitNotice()
			return
		}
	}

	h.add(err, SyntaxError, lexical)
}

func (h *ErrorHandler) add(err *diagnostics.Diagnostic, noticeKind diagnostics.Kind, lexical bool) {
	h.restoreLimitNotice()
	if err == nil {
		return
	}

	evict := -1
	if err.Kind != diagnostics.UnexpectedError && h.errors.Size() >= h.threshold {
		var count int
		var latest *diagnostics.Diagnostic
		var latestIndex int
		var latestLexical bool
		for i, item := range h.errors.Errors() {
			if item == h.limitNotice || item == nil || item.Kind == diagnostics.UnexpectedError {
				continue
			}
			count++

			if noticeKind == SyntaxError {
				// Among equally ranked candidates, discard the last one encountered.
				itemLexical := slices.Contains(h.lexical, item)
				if latest == nil || !earlierDiagnostic(item, itemLexical, latest, latestLexical) {
					latestIndex, latest, latestLexical = i, item, itemLexical
				}
			}
		}

		if count >= h.threshold {
			h.reportLimit(noticeKind, true)
			if latest == nil || !earlierDiagnostic(err, lexical, latest, latestLexical) {
				return
			}

			evict = latestIndex
			if latestLexical {
				i := slices.Index(h.lexical, latest)
				h.lexical = slices.Delete(h.lexical, i, i+1)
			}
		}
	}

	if err.Source.Empty() || err.Source.ID() != h.src.ID() {
		err.Source = h.src
	}

	h.insert(err, lexical, evict)
	if lexical {
		h.lexical = append(h.lexical, err)
	}
}

func earlierDiagnostic(a *diagnostics.Diagnostic, aLexical bool, b *diagnostics.Diagnostic, bLexical bool) bool {
	aStart, aLocated := mainSpanStart(a)
	bStart, bLocated := mainSpanStart(b)
	switch {
	case aLocated != bLocated:
		return aLocated
	case aStart != bStart:
		return aStart < bStart
	default:
		return aLexical && !bLexical
	}
}

func (h *ErrorHandler) reportLimit(kind diagnostics.Kind, overflow bool) {
	if h.limitNotice == nil {
		h.limitNotice = NewError(h.src, kind, processingLimitReached)
		h.limitNotice.Hint = "Some parser reports were not classified."
		h.errors.Add(h.limitNotice)
	}

	if kind == SyntaxError {
		h.limitNotice.Kind = SyntaxError
	}

	if overflow {
		h.limitNotice.Message = tooManyErrors
		h.limitNotice.Hint = "Additional diagnostics were omitted."
	}
}

// Errors exposes a mutable collection. A direct append can put another
// diagnostic after the notice before the handler receives its next report.
func (h *ErrorHandler) restoreLimitNotice() {
	if h.limitNotice == nil || h.errors.Last() == h.limitNotice {
		return
	}

	items := make([]*diagnostics.Diagnostic, 0, h.errors.Size())
	for _, item := range h.errors.Errors() {
		if item != h.limitNotice {
			items = append(items, item)
		}
	}
	*h.errors = *diagnostics.NewDiagnosticsOf(append(items, h.limitNotice))
}

func (h *ErrorHandler) insert(err *diagnostics.Diagnostic, lexical bool, evict int) {
	if evict < 0 && h.limitNotice == nil && len(h.lexical) == 0 && (!lexical || h.errors.Size() == 0) {
		h.errors.Add(err)

		return
	}

	items := make([]*diagnostics.Diagnostic, 0, h.errors.Size()+1)
	for i, item := range h.errors.Errors() {
		if i != evict && item != h.limitNotice {
			items = append(items, item)
		}
	}

	// A lexical boundary separates repairs that start before it from those at
	// or after it. Keep encounter order within each side, even when that
	// boundary arrives after the parser candidates.
	first, last := 0, len(items)
	for i, item := range items {
		if !slices.Contains(h.lexical, item) {
			continue
		}

		if earlierDiagnostic(err, lexical, item, true) {
			last = i

			break
		}

		first = i + 1
	}

	items = slices.Insert(items, last, err)
	if lexical && first < last {
		slices.SortStableFunc(items[first:last+1], func(a, b *diagnostics.Diagnostic) int {
			return lexicalOrder(a, err) - lexicalOrder(b, err)
		})
	}

	if h.limitNotice != nil {
		items = append(items, h.limitNotice)
	}

	// Keep the collection identity: callers may already hold it.
	*h.errors = *diagnostics.NewDiagnosticsOf(items)
}

func lexicalOrder(item, lexical *diagnostics.Diagnostic) int {
	switch {
	case item == lexical:
		return 1
	case earlierDiagnostic(item, false, lexical, true):
		return 0
	default:
		return 2
	}
}
