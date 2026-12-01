package diagnostics

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func (d *ErrorListener) matchArrayOperatorErrors(err *diagnostics.Diagnostic, offending *TokenNode, event recognition) bool {
	offender, p := event.offender, event.parser
	if offender == nil {
		return false
	}

	a := d.analysis
	idx := offender.GetTokenIndex()
	if idx < 0 || idx >= a.tokens.Size() {
		return false
	}

	// Locate the nearest actual operator head in the callback's tokens. Its
	// bracket must extend a receiver before any selector hint is applicable.
	for i := idx; i >= 0 && i >= idx-recoveryWindow; i = a.previous(i) {
		switch a.tokens.Get(i).GetTokenType() {
		case fql.FqlParserCloseBracket:
			if i != idx {
				return false
			}
		case fql.FqlParserOpenBracket:
			op := a.next(i + 1)
			if op >= a.tokens.Size() {
				return false
			}

			switch a.tokens.Get(op).GetTokenType() {
			case fql.FqlParserTildeQuestion, fql.FqlParserTilde, fql.FqlParserMulti, fql.FqlParserQuestionMark:
			default:
				return false
			}

			if !a.hasReceiver(p, i, false) {
				return false
			}

			switch token := a.tokens.Get(op); token.GetTokenType() {
			case fql.FqlParserTildeQuestion, fql.FqlParserTilde:
				return matchQueryOperatorErrors(d.src, err, offending, token.GetText(), event)
			case fql.FqlParserMulti:
				return matchArrayInlineReturnErrors(d.src, err, offending) || matchArrayOperatorUnclosed(d.src, err, offending, event)
			case fql.FqlParserQuestionMark:
				if a.matchArrayQuestionQuantifierErrors(d.src, err, event, op) {
					if offender.GetTokenType() == fql.FqlParserCloseBracket {
						d.suffix = validatedSuffix{operator: a.tokens.Get(op), first: op + 1, close: idx, rule: fql.FqlParserRULE_arrayQuestionQuantifier}
					}

					return true
				}

				return matchArrayOperatorUnclosed(d.src, err, offending, event)
			}

			return false
		}
	}

	return false
}

func matchQueryOperatorErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, operator string, event recognition) bool {
	if !event.is(inputMismatch | missingTokenReport | predictionFailure) {
		return false
	}

	literalExample := fmt.Sprintf("doc[%s \"...\"] or doc[%s css`...`]", operator, operator)
	typedExample := fmt.Sprintf("doc[%s css`...`]", operator)

	if is(offending, operator) {
		span := insertionSpanAfterToken(offending.Token(), src)

		err.Message = fmt.Sprintf("Expected query literal after '%s'", operator)
		err.Hint = fmt.Sprintf("Provide a query literal, e.g. %s.", literalExample)
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing query literal"),
		}

		return true
	}

	if prev := offending.Prev(); prev != nil && is(prev, operator) {
		if isIdentifier(offending) {
			queryType := tokenDisplay(offending.Token())
			span := insertionSpanAfterToken(offending.Token(), src)

			err.Message = fmt.Sprintf("Expected query string after '%s'", queryType)
			err.Hint = fmt.Sprintf("Provide a query string, e.g. %s.", typedExample)
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing query string"),
			}

			return true
		}

		span := insertionSpanAfterToken(prev.Token(), src)

		err.Message = fmt.Sprintf("Expected query literal after '%s'", operator)
		err.Hint = fmt.Sprintf("Provide a query literal, e.g. %s.", literalExample)
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing query literal"),
		}

		return true
	}

	if prev := offending.Prev(); prev != nil && isIdentifier(prev) && hasPrevToken(prev, operator, 4) {
		queryType := tokenDisplay(prev.Token())
		span := insertionSpanAfterToken(prev.Token(), src)

		err.Message = fmt.Sprintf("Expected query string after '%s'", queryType)
		err.Hint = fmt.Sprintf("Provide a query string, e.g. %s.", typedExample)
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing query string"),
		}

		return true
	}

	if event.missingToken(fql.FqlParserCloseBracket, "]") ||
		event.is(inputMismatch) && event.expects(fql.FqlParserCloseBracket) {
		span := insertionSpanAfterToken(offending.Token(), src)

		err.Message = "Unclosed query operator"
		err.Hint = "Add a closing ']' to complete the query operator."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing ']'"),
		}

		return true
	}

	return false
}

func matchArrayInlineReturnErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	if is(offending, "RETURN") {
		span := insertionSpanAfterToken(offending.Token(), src)

		err.Message = "Expected expression after 'RETURN' in array operator"
		err.Hint = "Provide a projection expression, e.g. [* RETURN .]."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing expression"),
		}

		return true
	}

	prev := offending.Prev()
	if prev == nil || !is(prev, "RETURN") {
		return false
	}

	span := insertionSpanAfterToken(prev.Token(), src)

	err.Message = "Expected expression after 'RETURN' in array operator"
	err.Hint = "Provide a projection expression, e.g. [* RETURN .]."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "missing expression"),
	}

	return true
}

func (a *syntaxAnalysis) matchArrayQuestionQuantifierErrors(src source.Source, err *diagnostics.Diagnostic, event recognition, op int) bool {
	if !event.is(inputMismatch | missingTokenReport | predictionFailure) {
		return false
	}

	offender := event.offender
	end := offender.GetTokenIndex()
	if offender.GetTokenType() != fql.FqlParserCloseBracket && offender.GetTokenType() != antlr.TokenEOF || !a.complete(op+1, end, fql.FqlParserRULE_arrayQuestionQuantifier, false) {
		return false
	}

	quantifier := a.tokens.Get(a.previous(end))
	span := insertionSpanAfterToken(quantifier, src)

	err.Message = "Expected FILTER after quantifier in array filter"
	err.Hint = "Add a FILTER expression, e.g. [? NONE FILTER <expr>]."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "missing 'FILTER'"),
	}

	return true
}

func matchArrayOperatorUnclosed(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition) bool {
	if !event.missingToken(fql.FqlParserCloseBracket, "]") &&
		!(event.is(inputMismatch) && event.expects(fql.FqlParserCloseBracket)) {
		return false
	}

	span := insertionSpanAfterToken(offending.Token(), src)

	err.Message = "Unclosed array operator"
	err.Hint = "Add a closing ']' to complete the array operator."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "missing ']'"),
	}

	return true
}

func isStringLiteral(node *TokenNode) bool {
	if node == nil || node.Token() == nil {
		return false
	}

	return node.Token().GetTokenType() == fql.FqlLexerStringLiteral
}

func prevTokenDistance(node *TokenNode, token string, max int) (int, *TokenNode) {
	current := node

	for i := 0; i < max && current != nil; i++ {
		if is(current, token) {
			return i, current
		}
		current = current.Prev()
	}

	return -1, nil
}
