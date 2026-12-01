package diagnostics

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func isComputedPropertyPrefix(node *TokenNode) bool {
	if node == nil {
		return false
	}

	// Common cases: identifiers or closing delimiters of an expression.
	if isIdentifier(node) || is(node, "]") || is(node, ")") || is(node, "}") {
		return true
	}

	// Literals (numbers/strings) are not keywords.
	if !isKeyword(node) {
		return true
	}

	return false
}

func matchLiteralErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition, inspect func() []antlr.Token) syntaxMatch {
	if anchor := templateClosingAnchor(offending, event, inspect); anchor != nil {
		if tokenKind(event.offender) == fql.FqlLexerBacktickOpen && matchQuotedLiteral(src, err, event.offender, inspect) {
			return syntaxMatch{matched: true}
		}

		err.Message = "Unclosed string literal"
		err.Hint = "Add a matching '`' to close the string."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(insertionSpanAfterToken(anchor, src), "missing closing '`'"),
		}

		return syntaxMatch{matched: true, repair: templateClosingRepair}
	}

	if event.is(predictionFailure|inputMismatch|extraTokenReport) &&
		matchQuotedLiteral(src, err, event.offender, inspect) {
		return syntaxMatch{matched: true}
	}

	if event.is(predictionFailure | missingTokenReport | inputMismatch) {
		if is(offending.Prev(), "[") && !isKeyword(offending.PrevAt(2)) {
			var span source.Span

			if isKeyword(offending) {
				span = insertionSpanAfterToken(offending.Prev().Token(), src)
			} else {
				span = insertionSpanAfterToken(offending.Token(), src)
			}

			if next := offending.Next(); is(next, "[") {
				span = insertionSpanAfterToken(next.Token(), src)
			}

			err.Message = "Unclosed computed property expression"
			err.Hint = "Add a closing ']' to complete the computed property expression."
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing ']'"),
			}

			return syntaxMatch{matched: true}
		}

		if is(offending, "[") {
			span := insertionSpanAfterToken(offending.Token(), src)
			if next := offending.Next(); is(next, "[") {
				span = insertionSpanAfterToken(next.Token(), src)
			}

			if isComputedPropertyPrefix(offending.Prev()) {
				err.Message = "Unclosed computed property expression"
				err.Hint = "Add a closing ']' to complete the computed property expression."
				err.Spans = []diagnostics.ErrorSpan{
					diagnostics.NewMainErrorSpan(span, "missing ']'"),
				}

				return syntaxMatch{matched: true}
			}

			err.Message = "Expected a valid list of values"
			err.Hint = "Did you forget to provide a value?"
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing value"),
			}

			return syntaxMatch{matched: true}
		}

		if is(offending, "{") && is(offending.Next(), ":") && event.is(predictionFailure) {
			span := insertionSpanAfterToken(offending.Token(), src)
			if next := offending.Next(); is(next, ":") {
				span = spanFromTokenSafe(next.Token(), src)
				span.End = span.Start
			}

			err.Message = "Expected property name before ':'"
			err.Hint = "Object properties must have a name before the colon, e.g. { property: 123 }."
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing property name"),
			}

			return syntaxMatch{matched: true}
		}

		if is(offending, ":") && isIdentifier(offending.Prev()) {
			span := insertionSpanAfterToken(offending.Token(), src)
			property := tokenDisplay(offending.Prev().Token())

			err.Message = "Expected value after object property name"
			err.Hint = fmt.Sprintf("Provide a value for the property, e.g. { %s: 123 }.", property)
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing value"),
			}

			return syntaxMatch{matched: true}
		}
	}

	return syntaxMatch{}
}

func matchQuotedLiteral(src source.Source, err *diagnostics.Diagnostic, quote antlr.Token, inspect func() []antlr.Token) bool {
	if tokenKind(quote) != fql.FqlLexerUnknownIdentifier && tokenKind(quote) != fql.FqlLexerBacktickOpen {
		return false
	}

	mark := quote.GetText()
	switch mark {
	case "'", `"`, "´", "`":
	default:
		return false
	}

	tokens := inspect()
	at := findLexedTokenIndex(tokens, quote)
	if at < 0 {
		return false
	}

	// A bare quote after a complete literal may simply be an extra token.
	// Only diagnose across the quote when a local value or property can own it.
	start := at
	if at > 0 && tokens[at-1].GetStop()+1 == quote.GetStart() {
		for start > 0 && at-start < recoveryWindow {
			prev := tokens[start-1]
			if prev.GetTokenType() != fql.FqlLexerIdentifier || prev.GetLine() != quote.GetLine() {
				break
			}

			start--
		}
	}

	var before antlr.Token
	if start > 0 {
		before = tokens[start-1]
	}

	switch tokenKind(before) {
	case antlr.TokenInvalidType, fql.FqlLexerAssign, fql.FqlLexerReturn, fql.FqlLexerArrow, fql.FqlLexerOpenBrace,
		fql.FqlLexerOpenBracket, fql.FqlLexerOpenParen, fql.FqlLexerComma, fql.FqlLexerColon:
	default:
		return false
	}

	span := spanFromTokenSafe(tokens[start], src)
	side := "opening"
	if start == at {
		if tokenKind(quote) == fql.FqlLexerBacktickOpen {
			return false
		}

		side = "closing"
		span = closingQuoteSpan(src, quote, before, tokens[at+1:])
	} else {
		span.End = span.Start
	}

	delimiter := "'" + mark + "'"
	if mark == "'" {
		delimiter = `"'"`
	}
	err.Message = "Unclosed string literal"
	err.Hint = fmt.Sprintf("Add a matching %s to close the string.", delimiter)
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, fmt.Sprintf("missing %s %s", side, delimiter)),
	}

	return true
}

// An existing delimiter can bound a quoted property or entry on the same
// line. Otherwise the line end is the insertion point for the unfinished text.
func closingQuoteSpan(src source.Source, quote, before antlr.Token, rest []antlr.Token) source.Span {
	for _, token := range rest {
		if token.GetLine() != quote.GetLine() {
			break
		}

		switch kind := tokenKind(before); {
		case kind == fql.FqlLexerOpenBrace && token.GetTokenType() == fql.FqlLexerColon,
			kind == fql.FqlLexerOpenBracket && token.GetTokenType() == fql.FqlLexerCloseBracket,
			kind == fql.FqlLexerOpenParen && token.GetTokenType() == fql.FqlLexerCloseParen:
			return source.Span{Start: token.GetStart(), End: token.GetStart()}
		}
	}

	input := quote.GetInputStream()
	if input == nil {
		input = antlr.NewInputStream(src.Content())
	}

	end := quote.GetStop() + 1
	for end < input.Size() {
		piece := input.GetText(end, min(end+127, input.Size()-1))
		for _, ch := range piece {
			if ch == '\n' || ch == '\r' {
				return source.Span{Start: end, End: end}
			}
			end++
		}
	}

	return source.Span{Start: end, End: end}
}

func templateClosingAnchor(offending *TokenNode, event recognition, inspect func() []antlr.Token) antlr.Token {
	if event.missingToken(fql.FqlLexerBacktickClose, "`") || event.expects(fql.FqlLexerBacktickClose) && tokenKind(event.offender) == antlr.TokenEOF {
		if event.parser == nil {
			return offending.Token()
		}

		return event.neighbor(event.offender, -1)
	}

	anchor := event.offender
	switch tokenKind(anchor) {
	case fql.FqlLexerBacktickOpen, fql.FqlLexerTemplateChars, fql.FqlLexerTemplateExprEnd:
	default:
		anchor = offending.Token()
	}
	switch tokenKind(anchor) {
	case fql.FqlLexerBacktickOpen, fql.FqlLexerTemplateChars, fql.FqlLexerTemplateExprEnd:
	default:
		return nil
	}

	tokens := inspect()
	at := findLexedTokenIndex(tokens, anchor)
	if at < 0 {
		return nil
	}

	open := 1
	for _, token := range tokens[at+1:] {
		switch token.GetTokenType() {
		case fql.FqlLexerBacktickOpen:
			open++
		case fql.FqlLexerBacktickClose:
			open--
			if open == 0 {
				return nil
			}
		}

		anchor = token
	}

	switch tokenKind(anchor) {
	case fql.FqlLexerBacktickOpen, fql.FqlLexerTemplateChars, fql.FqlLexerTemplateExprEnd:
		return anchor
	default:
		return nil
	}
}
