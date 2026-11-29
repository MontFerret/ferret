package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

// Limit speculative inspection outside an active grammar rule to nearby tokens.
const recoveryWindow = 64

// Recovery may reinterpret a selector payload as a ternary arm, or call arguments
// as object keys. Remember only a suffix already accepted by the generated rule
// through its real closer, and discard callbacks demanding the conflicting role.
type validatedSuffix struct {
	operator antlr.Token
	first    int
	close    int
	rule     int
}

// Inline deletion can leave the value of a declaration unsatisfied. Prediction
// then tries the following RETURN as that value. Check whether its tokens
// form a viable return prefix through the offender of that prediction.
func (d *ErrorListener) isRecoveredDeclaration(p antlr.Parser, offender antlr.Token, e antlr.RecognitionException) bool {
	if offender == nil || d.previous.offender == nil || d.previous.deletedFrom == nil || d.analysis == nil {
		return false
	}

	if _, ok := e.(*antlr.NoViableAltException); !ok || offender.GetTokenIndex() < p.GetCurrentToken().GetTokenIndex() || p.GetCurrentToken().GetTokenType() != fql.FqlParserReturn || p.GetTokenStream().LT(-1) != d.previous.offender {
		return false
	}

	parent, ok := d.previous.deletedFrom.GetParent().(*fql.VariableDeclarationContext)
	if !ok || d.previous.deletedFrom.GetStart() != d.previous.offender || parent == nil {
		return false
	}

	for ctx := p.GetParserRuleContext(); ctx != nil; ctx, _ = ctx.GetParent().(antlr.ParserRuleContext) {
		if ctx == d.previous.deletedFrom {
			d.analysis.tokens.Fill()
			start := p.GetCurrentToken().GetTokenIndex()
			end := d.analysis.tokens.Size() - 1
			through := min(offender.GetTokenIndex()+1, end)
			cursor, valid := d.analysis.parseRule(start, through, fql.FqlParserRULE_returnExpression)

			// A prefix such as RETURN FOR still needs tokens beyond the offender.
			// Only a failure at the artificial boundary is evidence of that.
			return cursor.LA(1) == antlr.TokenEOF && (valid || offender.GetTokenIndex() < through && d.analysis.validation.errors.first == cursor.eof)
		}
	}

	return false
}

func (s validatedSuffix) explains(p antlr.Parser, offender antlr.Token) bool {
	if offender == nil || s.rule == 0 || offender.GetTokenIndex() < s.first || offender.GetTokenIndex() > s.close || p.GetParserRuleContext() == nil {
		return false
	}

	rule := p.GetParserRuleContext().GetRuleIndex()
	switch s.rule {
	case fql.FqlParserRULE_queryLiteral, fql.FqlParserRULE_arrayQuestionQuantifier:
		if expr, ok := p.GetParserRuleContext().(fql.IExpressionContext); ok {
			return expr.GetTernaryOperator() == s.operator && expectsToken(p, fql.FqlParserColon)
		}

		return rule == fql.FqlParserRULE_program && offender.GetTokenIndex() == s.close && expectsToken(p, antlr.TokenEOF)
	case fql.FqlParserRULE_argumentList:
		return rule == fql.FqlParserRULE_propertyAssignment && expectsToken(p, fql.FqlParserColon)
	}

	return false
}

func (d *ErrorListener) conflictingSuffix(p antlr.Parser, offender antlr.Token) syntaxProblem {
	a := d.analysis
	idx := offender.GetTokenIndex()

	if p.GetParserRuleContext() == nil {
		return syntaxProblem{}
	}

	if offender.GetTokenType() == fql.FqlParserOpenBracket && p.GetCurrentToken() == offender && p.GetParserRuleContext().GetRuleIndex() == fql.FqlParserRULE_program && p.GetTokenStream().LA(2) == fql.FqlParserQuestionMark {
		offender = p.GetTokenStream().LT(3)
		idx = offender.GetTokenIndex()
	}

	if idx <= 0 || idx >= a.tokens.Size() || offender.GetTokenType() != fql.FqlParserIdentifier {
		return syntaxProblem{}
	}

	prev := a.previous(idx)
	if prev < 0 {
		return syntaxProblem{}
	}

	rule := fql.FqlParserRULE_argumentList
	closer := fql.FqlParserCloseParen
	switch a.tokens.Get(prev).GetTokenType() {
	case fql.FqlParserQuestionMark:
		open := a.previous(prev)
		if open < 0 || a.tokens.Get(open).GetTokenType() != fql.FqlParserOpenBracket || !a.hasReceiver(p, open, false) {
			return syntaxProblem{}
		}

		rule = fql.FqlParserRULE_queryLiteral
		closer = fql.FqlParserCloseBracket
	case fql.FqlParserCloseBracket:
		if p.GetParserRuleContext().GetRuleIndex() != fql.FqlParserRULE_memberExpression {
			return syntaxProblem{}
		}

		owner := p.GetParserRuleContext()
		for owner != nil && owner.GetRuleIndex() != fql.FqlParserRULE_argumentList {
			owner, _ = owner.GetParent().(antlr.ParserRuleContext)
		}

		if owner == nil {
			return syntaxProblem{}
		}
	default:
		return syntaxProblem{}
	}

	a.tokens.Fill()
	end := min(a.tokens.Size()-1, idx+recoveryWindow)
	cursor, valid := a.parseRule(idx, end, rule)
	if !valid || cursor.LA(1) != closer {
		return syntaxProblem{}
	}

	d.suffix = validatedSuffix{first: idx, close: cursor.Index(), rule: rule}
	if rule == fql.FqlParserRULE_queryLiteral {
		d.suffix.operator = a.tokens.Get(prev)

		return syntaxProblem{
			token:     a.tokens.Get(prev),
			message:   "Unexpected query literal in array filter",
			hint:      "Use '[~? ...]' for a query selector or provide a FILTER predicate.",
			label:     "array filter operator",
			highlight: true,
		}
	}

	return syntaxProblem{
		token:     offender,
		message:   "Unexpected identifier after member access",
		hint:      "Use '.' to access a property or ',' to start another argument.",
		label:     "unexpected identifier",
		highlight: true,
	}
}

// A failed prediction may later be used as the condition of an operator at
// exactly the token that caused the failure. Such a condition never parsed.
func (d *ErrorListener) recoveredOperator(p antlr.Parser) bool {
	if d.previous.predictionStart == nil || d.previous.offender == nil {
		return false
	}

	for ctx := p.GetParserRuleContext(); ctx != nil; ctx, _ = ctx.GetParent().(antlr.ParserRuleContext) {
		expr, ok := ctx.(fql.IExpressionContext)
		if !ok {
			continue
		}

		for _, op := range []antlr.Token{expr.GetTernaryOperator(), expr.GetCoalesceOperator()} {
			if op != nil && d.analysis != nil && d.analysis.nonOperators[op.GetTokenIndex()] &&
				(p.GetTokenStream().LT(-1) == op || ctx == p.GetParserRuleContext() && expectsToken(p, fql.FqlParserColon)) {

				return true
			}
		}

		if p.GetCurrentToken().GetTokenType() != antlr.TokenEOF || p.GetTokenStream().LT(-1) != d.previous.offender {
			continue
		}

		if expr.GetTernaryOperator() == d.previous.offender && expr.GetCondition() != nil && expr.GetCondition().GetStart() == d.previous.predictionStart {
			return true
		}

		if expr.GetCoalesceOperator() == d.previous.offender && expr.GetLeft() != nil && expr.GetLeft().GetStart() == d.previous.predictionStart {
			return true
		}
	}

	return false
}
