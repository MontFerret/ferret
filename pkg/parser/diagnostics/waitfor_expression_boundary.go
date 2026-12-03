package diagnostics

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type (
	waitForClauseRecovery struct {
		anchor antlr.Token
		clause antlr.Token
		end    int
	}

	waitForBoundaryProbe struct {
		tokens []antlr.Token
		eof    antlr.Token
		lexer  antlr.Lexer
		event  recognition
	}

	// ANTLR assigns indices when buffering. A local index belongs to this
	// view alone, while the embedded token retains its original coordinates.
	waitForProbeToken struct {
		antlr.Token
		index int
	}

	waitForProbeLexer struct {
		antlr.Lexer
		tokens []antlr.Token
	}
)

func (a *syntaxAnalysis) waitForClauseBoundary(history *TokenNode, event recognition) (syntaxProblem, waitForClauseRecovery) {
	offender := event.offender
	if offender == nil || event.parser != nil && !event.is(predictionFailure|inputMismatch|extraTokenReport|missingTokenReport|predicateFailure) {
		return syntaxProblem{}, waitForClauseRecovery{}
	}

	tokens, stream := a.defaultTokens(), a.tokens
	index := sort.Search(len(tokens), func(i int) bool {
		return tokens[i].GetStart() >= offender.GetStart()
	})
	if index < len(tokens) && !sameToken(tokens[index], offender) {
		return syntaxProblem{}, waitForClauseRecovery{}
	}

	candidates := [4]int{index, index - 1, index + 1, -1}
	if event.failedPredicateIn(fql.FqlParserRULE_waitForPredicate) && history.Token().GetStart() > offender.GetStart() {
		// A failed outer predicate can leave the cursor before an inner wait.
		// Speculation proposes its boundary, which still has to parse below.
		candidates[3] = sort.Search(len(tokens), func(i int) bool {
			return tokens[i].GetStart() >= history.Token().GetStart()
		})
	}

	lexer, ok := stream.GetTokenSource().(antlr.Lexer)
	if !ok {
		return syntaxProblem{}, waitForClauseRecovery{}
	}

	probe := waitForBoundaryProbe{tokens: tokens, eof: stream.Get(stream.Size() - 1), lexer: lexer, event: event}
	// Program recovery can leave the cursor at a call opener after prediction
	// consumed a WAITFOR clause inside its arguments and rewound to the callee.
	if offender.GetTokenType() == fql.FqlParserOpenParen && event.is(inputMismatch) && event.expects(antlr.TokenEOF) &&
		event.parser.GetParserRuleContext().GetRuleIndex() == fql.FqlParserRULE_program && sameToken(history.Token(), event.parser.GetTokenStream().LT(-1)) {
		keyword := history.Prev().Token()
		if keyword != nil && isWaitForClauseKeyword(keyword.GetTokenType()) && keyword.GetStart() > offender.GetStart() &&
			a.hasReceiver(event.parser, offender.GetTokenIndex(), true) {
			return probe.rewoundCall(index, keyword), waitForClauseRecovery{}
		}
	}

	for _, candidate := range candidates {
		if candidate <= 0 || candidate >= len(tokens) || !isWaitForClauseKeyword(tokens[candidate].GetTokenType()) {
			continue
		}

		if problem, recovery := probe.classify(candidate); problem.token != nil {
			return problem, recovery
		}
	}

	return syntaxProblem{}, waitForClauseRecovery{}
}

func (p waitForBoundaryProbe) rewoundCall(open int, keyword antlr.Token) syntaxProblem {
	start, end := open+1, min(len(p.tokens), open+recoveryWindow)
	at := slices.Index(p.tokens[start:end], keyword)
	if at < 0 {
		return syntaxProblem{}
	}

	candidate := start + at
	problem, _ := p.classify(candidate)
	if problem.token == nil {
		return syntaxProblem{}
	}

	insertion := candidate
	if problem.token == keyword {
		insertion++
	}

	// The real closer must follow a complete repaired argument list. Include
	// it in the bounded view so an arbitrary cutoff cannot stand in for ')'.
	args := p.validation(start, end, insertion, waitForMarker(problem.token))
	cursor, valid := args.parseWithMode(0, end-start+1, fql.FqlParserRULE_argumentList, antlr.PredictionModeLL)
	if valid && cursor.Index() > insertion-start && cursor.LA(1) == fql.FqlParserCloseParen {
		return problem
	}

	return syntaxProblem{}
}

func (p waitForBoundaryProbe) classify(clause int) (syntaxProblem, waitForClauseRecovery) {
	start, end := p.window(clause)
	if start < 0 {
		return syntaxProblem{}, waitForClauseRecovery{}
	}

	problem, recovery := p.classifyThrough(start, end, clause)
	if problem.token == nil && p.atClauseKeyword(end) {
		// The proposed boundary can itself be an operand. Give the grammar
		// the remaining bounded lookahead to resolve its role.
		return p.classifyThrough(start, start+recoveryWindow, clause)
	}

	return problem, recovery
}

func (p waitForBoundaryProbe) atClauseKeyword(i int) bool {
	return i < len(p.tokens) && isWaitForClauseKeyword(p.tokens[i].GetTokenType())
}

func (p waitForBoundaryProbe) classifyThrough(start, end, clause int) (syntaxProblem, waitForClauseRecovery) {
	if anchor := p.tokens[clause-1]; clause-1 > start && waitForInsertionCandidate(anchor.GetTokenType()) {
		if stop := p.prove(start, end, clause, clause); stop != nil {
			recovery := waitForClauseRecovery{anchor: anchor, clause: p.tokens[clause], end: stop.GetTokenIndex()}

			return waitForInsertionProblem(anchor), recovery
		}
	}

	keyword := p.tokens[clause]
	if waitForValueKeyword(keyword.GetTokenType()) {
		following := -1
		if clause+1 < end {
			switch kind := p.tokens[clause+1].GetTokenType(); {
			case isWaitForClauseKeyword(kind):
				following = clause + 1
			case kind != fql.FqlParserComma:
				return syntaxProblem{}, waitForClauseRecovery{}
			}
		}

		if p.prove(start, end, clause+1, following) != nil {
			return waitForInsertionProblem(keyword), waitForClauseRecovery{}
		}
	}

	return syntaxProblem{}, waitForClauseRecovery{}
}

func (p waitForBoundaryProbe) window(clause int) (int, int) {
	var delimiters [8]int
	closed := delimiters[:0]
	start := -1
	lower := max(0, clause-recoveryWindow)
	for i := clause - 1; i >= lower; i-- {
		kind := p.tokens[i].GetTokenType()
		if isScopeCloser(kind) {
			closed = append(closed, kind)

			continue
		}

		var opener [1]int
		if expected, _ := advanceTokenScope(opener[:0], kind); len(expected) != 0 {
			if len(closed) == 0 || closed[len(closed)-1] != expected[0] {
				break
			}

			closed = closed[:len(closed)-1]

			continue
		}

		if len(closed) == 0 {
			if kind == fql.FqlParserWaitfor && !p.isName(i) {
				start = i

				break
			}

			if p.statementBoundary(i) {
				break
			}
		}
	}

	if start < 0 {
		return -1, 0
	}

	open := delimiters[:0]
	nextClause := -1
	limit := min(len(p.tokens), start+recoveryWindow)
	for i := start + 1; i < limit; i++ {
		if len(open) == 0 && p.statementBoundary(i) {
			if i > clause {
				return start, i
			}

			return -1, 0
		}

		if nextClause < 0 && i > clause+1 && len(open) == 0 && isWaitForClauseKeyword(p.tokens[i].GetTokenType()) && !p.isName(i) {
			nextClause = i
		}

		var inScope bool
		open, inScope = advanceTokenScope(open, p.tokens[i].GetTokenType())
		if !inScope {
			if i > clause {
				return start, i
			}

			return -1, 0
		}
	}

	if limit == len(p.tokens) && clause < limit {
		return start, limit
	}

	// The budget is not an input boundary. For a long tail, offer only a
	// real later clause as the stopping point for the generated rule.
	if nextClause >= 0 {
		return start, nextClause
	}

	return -1, 0
}

func (p waitForBoundaryProbe) isName(i int) bool {
	return i > 0 && isMemberNamePrefix(p.tokens[i-1].GetTokenType())
}

func (p waitForBoundaryProbe) statementBoundary(i int) bool {
	kind := p.tokens[i].GetTokenType()
	if kind == fql.FqlParserSemiColon {
		return true
	}

	if p.isName(i) || i > 0 && p.tokens[i-1].GetTokenType() == fql.FqlParserTrigger {
		return false
	}

	return atStatementBoundary(kind) && (i+1 == len(p.tokens) || p.tokens[i+1].GetTokenType() != fql.FqlParserOpenParen)
}

func waitForMarker(anchor antlr.Token) antlr.Token {
	kind, spelling := fql.FqlParserIntegerLiteral, "0"
	if anchor.GetTokenType() == fql.FqlParserBackoff {
		kind, spelling = fql.FqlParserNone, "NONE"
	}

	marker := antlr.NewCommonToken(anchor.GetSource(), kind, antlr.TokenDefaultChannel, anchor.GetStop()+1, anchor.GetStop())
	marker.SetText(spelling)

	return marker
}

func (p waitForBoundaryProbe) prove(start, end, insertion, following int) antlr.Token {
	anchor := p.tokens[insertion-1]
	marker := waitForMarker(anchor)
	repaired := p.validation(start, end, insertion, marker)
	cursor, valid := repaired.parse(0, end-start+1, fql.FqlParserRULE_waitForExpression)
	var clause antlr.Token
	if following >= 0 {
		clause = p.tokens[following]
	}

	stop := waitForRepairEnd(repaired.waitFor, anchor, marker, clause)
	if stop == nil || cursor.Index() <= stop.index ||
		!valid && (repaired.errors.first == nil || repaired.errors.first.GetTokenIndex() <= stop.index) ||
		repaired.recovery != nil && repaired.recovery.incomplete {
		return nil
	}

	through := start + stop.index
	if end < len(p.tokens) && end == start+recoveryWindow {
		// A clipped view can prove a clause only if its end and following
		// boundary both occur on real tokens inside the view.
		if through >= end || !p.atClauseKeyword(through) {
			return nil
		}
	} else if p.atClauseKeyword(end) && (!valid || through != end) {
		// A long suffix proposed this keyword as a boundary. The generated
		// clause must reach it cleanly, including its entire value.
		return nil
	}

	if following < 0 && insertion < end && cursor.LA(1) == fql.FqlParserComma &&
		!sameToken(p.event.offender, p.tokens[insertion]) && tokenKind(p.event.offender) != fql.FqlParserOpenParen {
		// EVERY can consume its cap comma itself. A comma left for the caller
		// needs a report there or separate validation of the enclosing call.
		return nil
	}

	if p.failedAtInsertionAnchor(p.tokens[start], anchor) {
		return stop.Token
	}

	// The candidate must also fail without the placeholder, through the same
	// real boundary. A contextual keyword can itself be a complete operand.
	// The view has inserted exactly one token. The inclusive stop in the
	// repaired view is the exclusive end in the original.
	original := p.validation(start, through, -1, nil)
	originalCursor, complete := original.parse(0, through-start, fql.FqlParserRULE_waitForExpression)
	if complete && originalCursor.LA(1) == antlr.TokenEOF {
		return nil
	}

	return stop.Token
}

func (p waitForBoundaryProbe) failedAtInsertionAnchor(wait, anchor antlr.Token) bool {
	event := p.event
	if !event.is(predictionFailure) || event.parser == nil || !sameToken(event.offender, anchor) ||
		!sameToken(event.parser.GetCurrentToken(), anchor) {
		return false
	}

	ctx := event.parser.GetParserRuleContext()
	switch ctx.GetRuleIndex() {
	case fql.FqlParserRULE_expression, fql.FqlParserRULE_predicate, fql.FqlParserRULE_expressionAtom:
		for ctx != nil {
			if ctx.GetRuleIndex() == fql.FqlParserRULE_waitForExpression {
				// The live recognition already proved this operator failed in
				// exactly this wait. There is no need to replay that failure.
				return sameToken(ctx.GetStart(), wait)
			}

			ctx, _ = ctx.GetParent().(antlr.ParserRuleContext)
		}
	}

	return false
}

func (p waitForBoundaryProbe) validation(start, end, insertion int, marker antlr.Token) *ruleValidation {
	boundary := p.eof
	if end < len(p.tokens) {
		boundary = p.tokens[end]
	}

	local := make([]antlr.Token, 0, end-start+2)
	for i := start; i < end; i++ {
		if i == insertion {
			local = append(local, &waitForProbeToken{Token: marker})
		}

		local = append(local, &waitForProbeToken{Token: p.tokens[i]})
	}

	if end == insertion {
		local = append(local, &waitForProbeToken{Token: marker})
	}

	eof := antlr.NewCommonToken(boundary.GetSource(), antlr.TokenEOF, antlr.TokenDefaultChannel, boundary.GetStart(), boundary.GetStart()-1)
	eof.SetText("<EOF>")
	local = append(local, eof)

	lexer := &waitForProbeLexer{Lexer: p.lexer, tokens: local}
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	return newRuleValidation(stream)
}

func (l *waitForProbeLexer) NextToken() antlr.Token {
	token := l.tokens[0]
	l.tokens = l.tokens[1:]

	return token
}

func (t *waitForProbeToken) GetTokenIndex() int {
	return t.index
}

func (t *waitForProbeToken) SetTokenIndex(index int) {
	t.index = index
}

func waitForRepairEnd(root fql.IWaitForExpressionContext, anchor, marker, following antlr.Token) *waitForProbeToken {
	if root == nil {
		return nil
	}

	var operand, clause *waitForProbeToken
	findWaitForRepair(root, anchor, marker, following, &operand, &clause)
	if operand == nil {
		return nil
	}

	if following != nil {
		return clause
	}

	return operand
}

func findWaitForRepair(ctx antlr.ParserRuleContext, anchor, marker, following antlr.Token, operand, clause **waitForProbeToken) {
	for _, child := range ctx.GetChildren() {
		if _, nested := child.(fql.IWaitForExpressionContext); nested {
			continue
		}

		rule, ok := child.(antlr.ParserRuleContext)
		if !ok {
			continue
		}

		first, fst := rule.GetStart().(*waitForProbeToken)
		last, lst := rule.GetStop().(*waitForProbeToken)
		if fst && lst {
			if first.Token == following && isWaitForClauseRule(rule.GetRuleIndex()) && last.index > first.index {
				*clause = last
			}

			if waitForInsertedOperand(rule, anchor, marker) {
				*operand = last
			}
		}

		findWaitForRepair(rule, anchor, marker, following, operand, clause)
	}
}

func waitForInsertedOperand(rule antlr.ParserRuleContext, anchor, marker antlr.Token) bool {
	var left, right antlr.ParserRuleContext
	switch ctx := rule.(type) {
	case fql.IExpressionContext:
		if ctx.GetLeft() == nil {
			return false
		}

		left, right = ctx.GetLeft(), ctx.GetRight()
	case fql.IPredicateContext:
		if ctx.GetLeft() == nil {
			return false
		}

		left, right = ctx.GetLeft(), ctx.GetRight()
	case fql.IExpressionAtomContext:
		if ctx.GetLeft() == nil {
			return false
		}

		left, right = ctx.GetLeft(), ctx.GetRight()
	case fql.IWaitForPredicateWhenClauseContext:
		right = ctx.Expression()
	case fql.IEventFilterClauseContext:
		right = ctx.Expression()
	case fql.ITimeoutClauseContext:
		right = ctx.Expression()
	case fql.IEveryClauseContext:
		values := ctx.AllEveryClauseValue()
		for _, value := range values {
			if sameWaitForProbeToken(value.GetStart(), marker) {
				right = value

				break
			}
		}
	case fql.IBackoffClauseContext:
		right = ctx.BackoffStrategy()
	case fql.IJitterClauseContext:
		right = ctx.JitterClauseValue()
	}

	if right == nil || !sameWaitForProbeToken(right.GetStart(), marker) {
		return false
	}

	if left != nil {
		// The proposed infix operator must be between the generated operands.
		return left.GetStop().GetTokenIndex() < right.GetStart().GetTokenIndex()-1
	}

	return sameWaitForProbeToken(rule.GetStart(), anchor) ||
		(rule.GetRuleIndex() == fql.FqlParserRULE_everyClause && anchor.GetTokenType() == fql.FqlParserComma)
}

func sameWaitForProbeToken(wrapped, original antlr.Token) bool {
	token, ok := wrapped.(*waitForProbeToken)

	return ok && token.Token == original
}

func (r waitForClauseRecovery) explains(event recognition) bool {
	if r.clause == nil || event.offender == nil || event.parser == nil {
		return false
	}

	idx := event.offender.GetTokenIndex()
	if idx <= r.clause.GetTokenIndex() || idx > r.end {
		return false
	}

	p := event.parser
	current, previous := p.GetCurrentToken(), p.GetTokenStream().LT(-1)
	if sameToken(current, event.offender) && sameToken(previous, r.clause) {
		return p.GetParserRuleContext().GetRuleIndex() == fql.FqlParserRULE_program && event.expects(antlr.TokenEOF)
	}

	return event.is(predictionFailure) && sameToken(current, r.clause) && sameToken(previous, r.anchor)
}

func isWaitForClauseRule(rule int) bool {
	switch rule {
	case fql.FqlParserRULE_waitForPredicateWhenClause, fql.FqlParserRULE_eventFilterClause,
		fql.FqlParserRULE_timeoutClause, fql.FqlParserRULE_everyClause, fql.FqlParserRULE_backoffClause,
		fql.FqlParserRULE_jitterClause, fql.FqlParserRULE_waitForTriggerClause, fql.FqlParserRULE_optionsClause:
		return true
	}

	return false
}

func isWaitForClauseKeyword(kind int) bool {
	switch kind {
	case fql.FqlParserWhen, fql.FqlParserOptions, fql.FqlParserTrigger:
		return true
	}

	return waitForValueKeyword(kind)
}

func waitForValueKeyword(kind int) bool {
	switch kind {
	case fql.FqlParserTimeout, fql.FqlParserEvery, fql.FqlParserBackoff, fql.FqlParserJitter:
		return true
	}

	return false
}

func waitForInsertionCandidate(kind int) bool {
	switch kind {
	case fql.FqlParserGt, fql.FqlParserLt, fql.FqlParserEq, fql.FqlParserGte, fql.FqlParserLte, fql.FqlParserNeq,
		fql.FqlParserPlus, fql.FqlParserMinus, fql.FqlParserMulti, fql.FqlParserDiv, fql.FqlParserMod,
		fql.FqlParserAnd, fql.FqlParserOr, fql.FqlParserRegexMatch, fql.FqlParserRegexNotMatch,
		fql.FqlParserIn, fql.FqlParserLike, fql.FqlParserCoalesce, fql.FqlParserWhen, fql.FqlParserComma:
		return true
	}

	return waitForValueKeyword(kind)
}

func waitForInsertionProblem(anchor antlr.Token) syntaxProblem {
	keyword := strings.ToUpper(anchor.GetText())
	switch anchor.GetTokenType() {
	case fql.FqlParserWhen:
		return syntaxProblem{
			token: anchor, message: "Expected expression after 'WHEN' in WAITFOR predicate",
			hint: "Provide a condition after WHEN, e.g. WHEN LENGTH(.) > 0.", label: "missing expression",
		}
	case fql.FqlParserComma:
		return syntaxProblem{
			token: anchor, message: "Expected expression after ','",
			hint: "Did you forget to provide a value?", label: "missing value",
		}
	case fql.FqlParserCoalesce:
		return coalesceOperandProblem(anchor)
	}

	if !waitForValueKeyword(anchor.GetTokenType()) {
		return missingRightOperand(anchor)
	}

	hint := fmt.Sprintf("Provide a duration, e.g. %s 100ms.", keyword)
	switch anchor.GetTokenType() {
	case fql.FqlParserBackoff:
		hint = "Provide a backoff strategy, e.g. BACKOFF LINEAR."
	case fql.FqlParserJitter:
		hint = "Provide a jitter value between 0 and 1, e.g. JITTER 0.2."
	}

	return syntaxProblem{
		token: anchor, message: fmt.Sprintf("Expected value after '%s' in WAITFOR clause", keyword),
		hint: hint, label: "missing value", highlight: true,
	}
}
