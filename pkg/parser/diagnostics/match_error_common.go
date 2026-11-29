package diagnostics

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func matchCommonErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	if isNoAlternative(err.Message) || isMissing(err.Message) || isMismatched(err.Message) || isExtraneous(err.Message) {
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

		if has(err.Message, "=>") && has(err.Message, "'{'") && hasPrevToken(offending, "FUNC", 12) {
			if paren := findPrevToken(offending, ")", 8); paren != nil {
				span := insertionSpanAfterToken(paren.Token(), src)

				err.Message = "Expected '=>' or '{' after function declaration"
				err.Hint = "Use 'FUNC f(x) => expr' or 'FUNC f(x) { ... RETURN expr }'."
				err.Spans = []diagnostics.ErrorSpan{
					diagnostics.NewMainErrorSpan(span, "missing function body"),
				}

				return true
			}
		}
	}

	if isNoAlternative(err.Message) {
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

	if isMissing(err.Message) && matchRangeEnd(src, err, offending) {
		return true
	}

	if isMissing(err.Message) {
		if isMissingToken(err.Message, ")") {
			span := insertionSpanAfterToken(offending.Token(), src)

			err.Message = "Unclosed parenthesized expression"
			err.Hint = "Add a closing ')' to complete the expression."
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing ')'"),
			}

			return true
		}
	}

	if isExtraneous(err.Message) {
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
	start := ""
	if rangeOp != nil {
		start = rangeOp.Prev().GetText()
	} else if is(offending.Next(), "..") {
		rangeOp = offending.Next()
	} else {
		return false
	}

	if rangeOp.Token().GetTokenType() != fql.FqlLexerRange {
		return false
	}

	err.Message = "Expected end value after '..' in range expression"
	err.Hint = fmt.Sprintf("Provide an end value to complete the range, e.g. %s..10.", start)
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
