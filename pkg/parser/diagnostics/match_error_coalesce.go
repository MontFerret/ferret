package diagnostics

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

func recognizedOperand(ctx antlr.ParserRuleContext, previous antlr.Token) syntaxProblem {
	switch previous.GetTokenType() {
	case fql.FqlParserGt, fql.FqlParserLt, fql.FqlParserEq, fql.FqlParserGte, fql.FqlParserLte, fql.FqlParserNeq:
		for owner := ctx; owner != nil; owner, _ = owner.GetParent().(antlr.ParserRuleContext) {
			if pred, ok := owner.(fql.IPredicateContext); ok && pred.EqualityOperator() != nil && pred.EqualityOperator().GetStop() == previous {
				return missingRightOperand(previous)
			}
		}
	case fql.FqlParserQuestionMark, fql.FqlParserColon, fql.FqlParserCoalesce:
		for owner := ctx; owner != nil; owner, _ = owner.GetParent().(antlr.ParserRuleContext) {
			expr, ok := owner.(fql.IExpressionContext)
			if !ok {
				continue
			}

			if op := expr.GetCoalesceOperator(); op != nil && op == previous {
				return coalesceOperandProblem(op)
			}

			if op := expr.GetTernaryOperator(); op != nil && (op == previous || expr.Colon() != nil && expr.Colon().GetSymbol() == previous) {
				return ternaryOperandProblem(previous)
			}
		}
	}
	return syntaxProblem{}
}

func ternaryOperandProblem(token antlr.Token) syntaxProblem {
	name := "colon"
	if token.GetTokenType() == fql.FqlParserQuestionMark {
		name = "question mark"
	}

	return syntaxProblem{
		token:   token,
		message: fmt.Sprintf("Expected expression after '%s' in ternary operator", token.GetText()),
		hint:    "Provide an expression after the " + name + " to complete the ternary operation.",
		label:   "missing expression",
	}
}

func coalesceOperandProblem(token antlr.Token) syntaxProblem {
	return syntaxProblem{
		token:     token,
		message:   "Expected right-hand expression after '??'",
		hint:      "Provide a fallback expression, e.g. value ?? fallback.",
		label:     "missing expression",
		highlight: true,
	}
}

func missingRightOperand(operator antlr.Token) syntaxProblem {
	return syntaxProblem{
		token:   operator,
		message: "Expected right-hand expression after '" + operator.GetText() + "'",
		hint:    "Provide an expression after the operator.",
		label:   "missing expression",
	}
}
