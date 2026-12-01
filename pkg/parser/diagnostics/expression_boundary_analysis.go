package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

// Prediction sometimes commits only to the preceding expression or statement.
// Test the candidate's contents with the generated rule before naming a missing
// closer. The lookbehind only proposes a candidate within this prediction.
func (a *syntaxAnalysis) expressionBoundary(p antlr.Parser, offender antlr.Token, e antlr.RecognitionException) syntaxProblem {
	stream := p.GetTokenStream()
	current := p.GetCurrentToken()
	idx := offender.GetTokenIndex()
	if idx < 0 || idx >= stream.Size() {
		return syntaxProblem{}
	}

	kind := offender.GetTokenType()
	if kind == fql.FqlParserComma {
		open := a.previous(idx)
		if open >= 0 && a.tokens.Get(open).GetTokenType() == fql.FqlParserOpenParen && a.hasReceiver(p, open, true) {
			return a.callAtOpener(open)
		}
	}

	if kind == fql.FqlParserOpenParen && current == offender && a.hasReceiver(p, idx, true) {
		return a.callAtOpener(idx)
	}

	if kind == fql.FqlParserOpenBracket && current == offender && p.GetParserRuleContext().GetRuleIndex() == fql.FqlParserRULE_body &&
		a.hasReceiver(p, idx, false) {
		return a.selectorBeforeStatement(idx)
	}

	if p.GetParserRuleContext().GetRuleIndex() == fql.FqlParserRULE_program && current == offender {
		return a.trailingExpression(p, offender)
	}

	if _, ok := e.(*antlr.NoViableAltException); !ok {
		return syntaxProblem{}
	}

	end := idx

	if !atStatementBoundary(kind) {
		return syntaxProblem{}
	}

	start := max(0, current.GetTokenIndex())
	if end <= start {
		return syntaxProblem{}
	}

	// A failed body decision can rewind to RETURN before entering its group.
	if current.GetTokenType() == fql.FqlParserReturn {
		open := a.next(start + 1)
		if open < end && a.tokens.Get(open).GetTokenType() == fql.FqlParserOpenParen {
			call := p.GetParserRuleContext().GetRuleIndex() == fql.FqlParserRULE_expressionAtom
			if problem := a.parenthesis(open, end, call); problem.token != nil {
				return problem
			}
		}
	}

	var closed []antlr.Token
	windowStart := recoveryWindowStart(stream, start, end)
	for i := end - 1; i >= windowStart; i-- {
		t := a.tokens.Get(i)
		switch t.GetTokenType() {
		case fql.FqlParserCloseParen, fql.FqlParserCloseBracket, fql.FqlParserCloseBrace:
			closed = append(closed, t)
			continue
		case fql.FqlParserOpenParen, fql.FqlParserOpenBracket, fql.FqlParserOpenBrace:
			if len(closed) > 0 {
				last := len(closed) - 1
				if !delimitersMatch(t.GetText(), closed[last].GetText()) {
					return syntaxProblem{}
				}

				closed = closed[:last]

				continue
			}
		}

		if len(closed) > 0 {
			continue
		}

		switch t.GetTokenType() {
		case fql.FqlParserOpenBrace, fql.FqlParserOpenBracket:
			return syntaxProblem{}
		case fql.FqlParserTilde, fql.FqlParserTildeQuestion:
			before := a.previous(i)
			if before >= start && a.tokens.Get(before).GetTokenType() == fql.FqlParserOpenBracket && a.hasReceiver(p, before, false) && a.complete(i+1, end, fql.FqlParserRULE_queryLiteral, false) {
				return syntaxProblem{
					token:   a.tokens.Get(a.previous(end)),
					message: "Unclosed query operator",
					hint:    "Add a closing ']' to complete the query operator.",
					label:   "missing ']'",
				}
			}

			return syntaxProblem{}
		case fql.FqlParserOpenParen:
			call := a.hasReceiver(p, i, true)
			if !call && i != start {
				prev := a.previous(i)
				if prev >= start && tokenCanEndExpression(a.tokens.Get(prev)) {
					return syntaxProblem{}
				}
			}

			return a.parenthesis(i, end, call)
		}
	}

	return syntaxProblem{}
}

// A body decision can report at an index opener before the following
// statement. Validate the entire index before offering its missing closer.
func (a *syntaxAnalysis) selectorBeforeStatement(open int) syntaxProblem {
	var scope []int
	for i := a.tokens.NextTokenOnChannel(open+1, antlr.TokenDefaultChannel); i >= 0 && i-open <= recoveryWindow; i = a.tokens.NextTokenOnChannel(i+1, antlr.TokenDefaultChannel) {
		kind := a.tokens.Get(i).GetTokenType()
		if len(scope) == 0 && atStatementBoundary(kind) {
			if a.complete(open+1, i, fql.FqlParserRULE_expression, false) {
				return syntaxProblem{
					token:   a.tokens.Get(a.previous(i)),
					message: "Unclosed computed property expression",
					hint:    "Add a closing ']' to complete the computed property expression.",
					label:   "missing ']'",
				}
			}

			return syntaxProblem{}
		}

		var ok bool
		scope, ok = advanceTokenScope(scope, kind)
		if !ok {
			return syntaxProblem{}
		}
	}

	return syntaxProblem{}
}

func (a *syntaxAnalysis) trailingExpression(p antlr.Parser, offender antlr.Token) syntaxProblem {
	stream := p.GetTokenStream()

	if completedRule(p, fql.FqlParserRULE_expression) == nil {
		return syntaxProblem{}
	}

	switch offender.GetTokenType() {
	case fql.FqlParserOpenParen:
		return unexpectedToken(offender)
	case fql.FqlParserOpenBracket, fql.FqlParserDot:
		if !a.hasReceiver(p, offender.GetTokenIndex(), false) {
			return unexpectedToken(offender)
		}
	}

	switch offender.GetTokenType() {
	case fql.FqlParserOpenBracket:
		a.tokens.Fill()

		if a.complete(offender.GetTokenIndex()+1, a.tokens.Size()-1, fql.FqlParserRULE_expression, true) {
			return syntaxProblem{
				token:   a.tokens.Get(a.previous(a.tokens.Size() - 1)),
				message: "Unclosed computed property expression",
				hint:    "Add a closing ']' to complete the computed property expression.",
				label:   "missing ']'",
			}
		}
	case fql.FqlParserDot:
		if stream.LA(2) == antlr.TokenEOF {
			return syntaxProblem{
				token:   offender,
				message: "Expected property name after '.'",
				hint:    "Provide a property name after the dot.",
				label:   "missing property name",
			}
		}
	case fql.FqlParserPlus, fql.FqlParserMinus, fql.FqlParserMulti, fql.FqlParserDiv, fql.FqlParserMod:
		if stream.LA(2) == antlr.TokenEOF {
			return missingRightOperand(offender)
		}
	}

	return syntaxProblem{}
}

// The parser either finished the receiver immediately before the suffix, or
// rewound to the start of an enclosing expression. In the latter case propose
// a receiver only at an expression boundary within that prediction.
func (a *syntaxAnalysis) hasReceiver(p antlr.Parser, open int, call bool) bool {
	start := p.GetCurrentToken().GetTokenIndex()
	if start == open {
		atom, ok := completedRule(p, fql.FqlParserRULE_expressionAtom).(fql.IExpressionAtomContext)
		if !ok {
			return false
		}

		for atom.GetRight() != nil {
			atom = atom.GetRight()
		}

		start = atom.GetStart().GetTokenIndex()
	} else if start > open {
		for ctx := p.GetParserRuleContext(); !call && ctx != nil; ctx, _ = ctx.GetParent().(antlr.ParserRuleContext) {
			parent, ok := ctx.GetParent().(antlr.ParserRuleContext)

			if ok && ctx.GetStart() != nil && ctx.GetStart().GetTokenIndex() == open &&
				(parent.GetRuleIndex() == fql.FqlParserRULE_memberExpressionPath || parent.GetRuleIndex() == fql.FqlParserRULE_implicitMemberExpressionStart) {
				return true
			}
		}

		return false
	}

	rule := fql.FqlParserRULE_memberExpressionSource
	if call {
		rule = fql.FqlParserRULE_functionName

		// expressionAtom reserves unqualified WAITFOR and DISPATCH for their
		// own expression rules, even though functionName accepts both tokens.
		name := a.previous(open)
		if name >= 0 {
			switch a.tokens.Get(name).GetTokenType() {
			case fql.FqlParserWaitfor, fql.FqlParserDispatch:
				before := a.previous(name)
				if before < 0 || a.tokens.Get(before).GetTokenType() != fql.FqlParserNamespaceSegment {
					return false
				}
			}
		}
	}

	windowStart := recoveryWindowStart(a.tokens, start, open)
	if start < open && (p.GetCurrentToken().GetTokenIndex() == open || start == windowStart) && a.complete(start, open, rule, false) {
		return true
	}

	for i := open - 1; i > start && i >= windowStart; i-- {
		switch a.tokens.Get(i).GetTokenType() {
		case fql.FqlParserColon, fql.FqlParserComma, fql.FqlParserOpenBracket, fql.FqlParserOpenParen:
			return a.complete(i+1, open, rule, false)
		}
	}

	return false
}

func (a *syntaxAnalysis) complete(start, end, rule int, empty bool) bool {
	start = a.next(start)
	if start >= end {
		return empty
	}

	s, ok := a.parseRule(start, end, rule)

	return ok && s.LA(1) == antlr.TokenEOF
}

func (a *syntaxAnalysis) parenthesis(open, end int, call bool) syntaxProblem {
	rule := fql.FqlParserRULE_expression
	if call {
		rule = fql.FqlParserRULE_argumentList
	}

	if a.complete(open+1, end, rule, true) {
		if a.next(open+1) < end {
			a.rememberPostfix()
		}

		anchor := a.tokens.Get(a.previous(end))

		if call {
			return unclosedCall(anchor)
		}

		return syntaxProblem{
			token:   anchor,
			message: "Unclosed parenthesized expression",
			hint:    "Add a closing ')' to complete the expression.",
			label:   "missing ')'",
		}
	}

	return a.missingOperand(a.next(open+1), a.tokens.Get(a.previous(end)), rule)
}

func (a *syntaxAnalysis) missingOperand(start int, last antlr.Token, rule int) syntaxProblem {
	end := last.GetTokenIndex()
	if end <= start {
		return syntaxProblem{}
	}

	switch last.GetTokenType() {
	case fql.FqlParserQuestionMark, fql.FqlParserCoalesce, fql.FqlParserPlus, fql.FqlParserMinus, fql.FqlParserMulti, fql.FqlParserDiv, fql.FqlParserMod, fql.FqlParserColon:
	default:
		return syntaxProblem{}
	}

	if rule == fql.FqlParserRULE_objectEntry || rule == fql.FqlParserRULE_arrayEntry {
		value := a.entryValue(start, end, rule)
		if value < 0 {
			if a.complete(start, end, rule, false) {
				a.markNonOperator(last)

				return unexpectedToken(last)
			}

			return syntaxProblem{}
		}

		start, rule = value, fql.FqlParserRULE_expression
	}

	if start >= end {
		return syntaxProblem{}
	}

	if rule == fql.FqlParserRULE_argumentList && a.tokens.Get(a.previous(end)).GetTokenType() == fql.FqlParserComma && a.complete(start, end, rule, false) {
		a.markNonOperator(last)

		return unexpectedToken(last)
	}

	switch last.GetTokenType() {
	case fql.FqlParserColon:
		// A complete condition followed by '?' and a complete (or omitted) true
		// arm distinguishes a ternary colon from an object property separator.
		s, valid := a.parseRule(start, end, rule)
		if valid && s.LA(1) == fql.FqlParserQuestionMark && a.complete(s.Index()+1, end, fql.FqlParserRULE_expression, true) {
			return ternaryOperandProblem(last)
		}
	case fql.FqlParserQuestionMark, fql.FqlParserCoalesce, fql.FqlParserPlus, fql.FqlParserMinus, fql.FqlParserMulti, fql.FqlParserDiv, fql.FqlParserMod:
		if !a.complete(start, end, rule, false) {
			return syntaxProblem{}
		}

		a.rememberPostfix()

		switch last.GetTokenType() {
		case fql.FqlParserQuestionMark:
			return ternaryOperandProblem(last)
		case fql.FqlParserCoalesce:
			return coalesceOperandProblem(last)
		default:
			return missingRightOperand(last)
		}
	}

	return syntaxProblem{}
}

// RETURN can be consumed as a keyword-named property in DELETE obj. RETURN x.
// The preceding completed DELETE and a valid return both locate the missing name.
func (a *syntaxAnalysis) deleteMemberBoundary(p antlr.Parser) syntaxProblem {
	ctx := p.GetParserRuleContext()

	if ctx.GetRuleIndex() != fql.FqlParserRULE_bodyStatement {
		return syntaxProblem{}
	}

	stream := p.GetTokenStream()
	keyword, dot := stream.LT(-1), stream.LT(-2)
	if keyword == nil || dot == nil || keyword.GetTokenType() != fql.FqlParserReturn || dot.GetTokenType() != fql.FqlParserDot {
		return syntaxProblem{}
	}

	parent, ok := ctx.GetParent().(antlr.ParserRuleContext)
	if !ok || parent.GetChildCount() < 2 {
		return syntaxProblem{}
	}

	previous, ok := parent.GetChild(parent.GetChildCount() - 2).(fql.IBodyStatementContext)
	if !ok || previous.DeleteStatement() == nil || previous.GetStop() != keyword {
		return syntaxProblem{}
	}

	a.tokens.Fill()

	if !a.complete(keyword.GetTokenIndex(), a.tokens.Size()-1, fql.FqlParserRULE_returnExpression, false) {
		return syntaxProblem{}
	}

	return syntaxProblem{
		token:   dot,
		message: "Expected property name after '.'",
		hint:    "Provide a property name after the dot.",
		label:   "missing property name",
	}
}

func (a *syntaxAnalysis) callAtOpener(open int) syntaxProblem {
	a.tokens.Fill()
	end := a.tokens.Size() - 1
	first := a.next(open + 1)

	switch a.tokens.Get(first).GetTokenType() {
	case fql.FqlParserComma:
		return syntaxProblem{
			token:   a.tokens.Get(open),
			message: "Expected a valid list of arguments",
			hint:    "Did you forget to provide a value?",
			label:   "missing value",
		}
	case antlr.TokenEOF:
		return unclosedCall(a.tokens.Get(open))
	case fql.FqlParserReturn, fql.FqlParserLet, fql.FqlParserVar:
		// These keywords can themselves name functions.
		if next := a.next(first + 1); next <= end && a.tokens.Get(next).GetTokenType() != fql.FqlParserOpenParen {
			return unclosedCall(a.tokens.Get(open))
		}
	}

	args, valid := a.parseRule(first, end, fql.FqlParserRULE_argumentList)
	if valid {
		switch args.LA(1) {
		case antlr.TokenEOF, fql.FqlParserReturn, fql.FqlParserLet, fql.FqlParserVar:
			a.rememberPostfix()
			return unclosedCall(args.LT(-1))
		}
	}

	return syntaxProblem{}
}
