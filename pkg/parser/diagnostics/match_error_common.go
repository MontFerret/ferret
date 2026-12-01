package diagnostics

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func matchCommonErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition) bool {
	if event.is(predictionFailure | missingTokenReport | inputMismatch | extraTokenReport) {
		prev := offending.Prev()
		if node := anyIs(prev, offending, "=>"); node != nil && !isArrowBodyStart(node, offending) {
			span := insertionSpanAfterToken(node.Token(), src)

			err.Message = "Expected expression after '=>'"
			err.Hint = "Provide an expression, e.g. FUNC f() => x + 1"
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing expression"),
			}

			return true
		}

		if event.expects(fql.FqlParserArrow) && expectsToken(event.parser, fql.FqlParserOpenBrace) &&
			event.parser.GetParserRuleContext().GetRuleIndex() == fql.FqlParserRULE_functionBody {
			if paren := event.neighbor(event.offender, -1); tokenKind(paren) == fql.FqlParserCloseParen {
				span := insertionSpanAfterToken(paren, src)

				err.Message = "Expected '=>' or '{' after function declaration"
				err.Hint = "Use 'FUNC f(x) => expr' or 'FUNC f(x) { ... RETURN expr }'."
				err.Spans = []diagnostics.ErrorSpan{
					diagnostics.NewMainErrorSpan(span, "missing function body"),
				}

				return true
			}
		}
	}

	if event.is(predictionFailure) {
		prevLogical := isLogicalOperator(offending.Prev())
		if prevLogical && !isExpressionStart(offending) {
			span := insertionSpanAfterToken(offending.Prev().Token(), src)

			operator := offending.Prev().GetText()
			err.Message = fmt.Sprintf("Expected right-hand expression after '%s'", operator)
			err.Hint = fmt.Sprintf("Provide an expression after the logical operator, e.g. (a %s b).", operator)
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing expression"),
			}

			return true
		}

		if is(offending.Prev(), ",") {
			span := insertionSpanAfterToken(offending.Prev().Token(), src)

			err.Message = "Expected expression after ','"
			err.Hint = "Did you forget to provide a value?"
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing value"),
			}

			return true
		}
	}

	if event.is(missingTokenReport) && matchRangeEnd(src, err, offending) {
		return true
	}

	if event.is(missingTokenReport) {
		if event.missingToken(fql.FqlParserCloseParen, ")") {
			span := insertionSpanAfterToken(offending.Token(), src)

			err.Message = "Unclosed parenthesized expression"
			err.Hint = "Add a closing ')' to complete the expression."
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing ')'"),
			}

			return true
		}
	}

	if event.is(extraTokenReport) {
		if is(offending, "..") {
			return matchRangeEnd(src, err, offending)
		}
	}

	return false
}

func matchRangeEnd(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	// A prediction excerpt may contain ".." in a string, comment or earlier
	// expression. Only the adjacent range token locates this repair.
	rangeOp := anyIs(offending, offending.Prev(), "..")
	if rangeOp == nil {
		if !is(offending.Next(), "..") {
			return false
		}

		rangeOp = offending.Next()
	}

	if rangeOp.Token().GetTokenType() != fql.FqlLexerRange {
		return false
	}

	err.Message = "Expected end value after '..' in range expression"
	err.Hint = "Provide an end value to complete the range, e.g. 1..10."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(insertionSpanAfterToken(rangeOp.Token(), src), "missing value"),
	}

	return true
}

func isArrowBodyStart(arrow, offending *TokenNode) bool {
	if arrow == nil || offending == nil || arrow == offending {
		return false
	}

	switch offending.GetText() {
	case "", "<EOF>", ",", ")", "]", "}", "=>", ":", "?":
		return false
	default:
		return isExpressionStart(offending)
	}
}

func isLogicalOperator(node *TokenNode) bool {
	if node == nil {
		return false
	}

	return is(node, "||") || is(node, "OR") || is(node, "&&") || is(node, "AND")
}

func isExpressionStart(node *TokenNode) bool {
	if node == nil {
		return false
	}

	if isIdentifier(node) {
		return true
	}

	if !isKeyword(node) {
		return true
	}

	return is(node, "(") || is(node, "[") || is(node, "{") || is(node, "@") || is(node, "FOR") || is(node, "WAITFOR") || is(node, "DISPATCH") || is(node, "QUERY")
}

func unclosedCall(anchor antlr.Token) syntaxProblem {
	return syntaxProblem{
		token:   anchor,
		message: "Unclosed function call",
		hint:    "Add a closing ')' to complete the function call.",
		label:   "missing ')'",
	}
}
