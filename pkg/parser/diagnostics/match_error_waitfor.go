package diagnostics

import (
	"fmt"
	"slices"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type waitForEventOperandIssue struct {
	message  string
	hint     string
	label    string
	span     source.Span
	verified antlr.Interval
}

func matchWaitForErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, stream *antlr.CommonTokenStream, event recognition, authoritativeTokens func() []antlr.Token) syntaxMatch {
	if err == nil || offending == nil || offending.Token() == nil {
		return syntaxMatch{}
	}

	var tokens []antlr.Token
	if !src.Empty() {
		if stream == nil {
			stream, tokens = waitForInspectionTokens(src.Content(), nil)
		} else if hasBufferedWaitFor(stream) {
			tokens = authoritativeTokens()
		}
	}

	if mode, synchronization, openSpan, ok := waitForEmptyGroup(tokens, offending.Token()); ok {
		err.Message = fmt.Sprintf("WAITFOR %s%s group requires at least one arm", mode, synchronization)
		err.Hint = "Add at least one expression or event subscription between the braces."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(openSpan, "empty synchronization group"),
		}

		return syntaxMatch{matched: true}
	}

	// History can end at a completed group after prediction rewinds. A repair
	// at the earlier offender wins only when its operand parsed without recovery;
	// otherwise the inspected inner expression still owns its failure.
	last := offending.Token()
	reported := last
	if next := offending.Next(); next != nil && next.Token() != nil {
		reported = next.Token()
	}

	issue, ok := waitForEventOperandError(src, tokens, stream, reported)
	rewound := reported.GetStart() < last.GetStart()
	if reported != last && (!ok || rewound && issue.verified.Stop <= issue.verified.Start) {
		issue, ok = waitForEventOperandError(src, tokens, stream, last)
	}

	if ok {
		err.Message = issue.message
		err.Hint = issue.hint
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(issue.span, issue.label),
		}

		return syntaxMatch{matched: true, verified: issue.verified}
	}

	if event.failedPredicateIn(fql.FqlParserRULE_waitForPredicate) || is(offending, "RETURN") || event.is(missingTokenReport|predictionFailure) {
		if keyword, node := waitForPredicateKeyword(offending); keyword != "" {
			span := spanFromTokenSafe(node.Token(), src)
			err.Message = fmt.Sprintf("Expected expression after '%s' in WAITFOR predicate", keyword)
			err.Hint = fmt.Sprintf("Provide an expression after %s, e.g. WAITFOR %s x.", keyword, keyword)
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing expression"),
			}

			return syntaxMatch{matched: true}
		}
	}

	if spanNode := waitForTriggerInlineWaitfor(offending); spanNode != nil {
		span := spanFromTokenSafe(spanNode.Token(), src)
		err.Message = "Nested WAITFOR in TRIGGER shorthand must use a parenthesized block"
		err.Hint = "Use TRIGGER (...), e.g. TRIGGER (WAITFOR EVENT \"ready\" IN target)."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "parenthesize nested wait"),
		}

		return syntaxMatch{matched: true}
	}

	if spanNode := waitForTriggerInvalidBody(offending); spanNode != nil {
		span := spanFromTokenSafe(spanNode.Token(), src)
		err.Message = "Expected trigger statement after 'TRIGGER' in WAITFOR EVENT"
		err.Hint = "Use a side-effect statement or TRIGGER (...), e.g. TRIGGER target <- \"click\"."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing trigger statement"),
		}

		return syntaxMatch{matched: true}
	}

	var every source.Span
	var unsupportedEvery bool
	if rewound {
		every, unsupportedEvery = waitForEventEveryClause(tokens, last)
	}

	if !unsupportedEvery {
		every, unsupportedEvery = waitForEventEveryClause(tokens, reported)
	}

	if unsupportedEvery {
		err.Message = "EVERY is not valid for WAITFOR EVENT"
		err.Hint = "Remove EVERY; event waits subscribe to the event stream and use TIMEOUT as the wait deadline. Use WAITFOR VALUE ... EVERY ... for polling expressions."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(every, "unsupported clause"),
		}

		return syntaxMatch{matched: true}
	}

	if clause, spanNode := waitForMissingClauseValue(offending); clause != "" {
		span := spanFromTokenSafe(spanNode.Token(), src)
		err.Message = fmt.Sprintf("Expected value after '%s' in WAITFOR clause", clause)

		switch clause {
		case "BACKOFF":
			err.Hint = "Provide a backoff strategy, e.g. BACKOFF LINEAR."
		case "JITTER":
			err.Hint = "Provide a jitter value between 0 and 1, e.g. JITTER 0.2."
		default:
			err.Hint = fmt.Sprintf("Provide a duration, e.g. %s 100ms.", clause)
		}

		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing value"),
		}

		return syntaxMatch{matched: true}
	}

	return syntaxMatch{}
}

// All WAITFOR inspections share one tokenization from the start of the source,
// including template mode transitions and the original rune offsets.
func waitForInspectionTokens(text string, stream *antlr.CommonTokenStream) (*antlr.CommonTokenStream, []antlr.Token) {
	if stream == nil {
		stream = antlr.NewCommonTokenStream(inspectionLexer(text), antlr.TokenDefaultChannel)
	} else if !hasBufferedWaitFor(stream) {
		// A wait owning this offender must already have been buffered.
		return stream, nil
	}

	return stream, bufferedDefaultTokens(stream)
}

func hasBufferedWaitFor(stream *antlr.CommonTokenStream) bool {
	return slices.ContainsFunc(stream.GetAllTokens(), func(tok antlr.Token) bool {
		return tok.GetTokenType() == fql.FqlLexerWaitfor
	})
}

func waitForEventOperandError(src source.Source, tokens []antlr.Token, stream *antlr.CommonTokenStream, offending antlr.Token) (waitForEventOperandIssue, bool) {
	eventIndex := waitForEventOperandEventIndex(tokens, offending)
	if eventIndex < 0 {
		return waitForEventOperandIssue{}, false
	}

	event := tokens[eventIndex]
	nameIndex := eventIndex + 1
	if missingWaitForOperand(tokens, eventIndex, nameIndex) || tokens[nameIndex].GetTokenType() == fql.FqlLexerIn {
		return waitForEventOperandIssue{
			message: "Expected event expression after 'EVENT' in WAITFOR",
			hint:    `Provide an event name expression, e.g. WAITFOR EVENT "message" IN source.`,
			label:   "missing event expression",
			span:    spanFromTokenSafe(event, src),
		}, true
	}

	first := tokens[nameIndex]
	if first.GetTokenType() == fql.FqlLexerAny || first.GetTokenType() == fql.FqlLexerAll {
		return waitForEventOperandIssue{}, false
	}

	inIndex := waitForEventOperandInIndex(tokens, nameIndex)
	if inIndex < 0 {
		span, verified := waitForEventMissingInBoundary(src, stream, event, first)

		return waitForEventOperandIssue{
			message:  "Expected 'IN' after event expression in WAITFOR EVENT",
			hint:     `Add IN <expression> after the event expression, e.g. WAITFOR EVENT "message" IN source.`,
			label:    "missing IN",
			span:     span,
			verified: verified,
		}, true
	}

	delimiter := tokens[inIndex]
	if missingWaitForOperand(tokens, eventIndex, inIndex+1) {
		var verified antlr.Interval
		if inIndex > nameIndex && isScopeCloser(tokens[inIndex-1].GetTokenType()) {
			// Prediction can report the verified name's closer again after
			// rejecting the outer wait. Suppress that recovery callback.
			start, end := first.GetTokenIndex(), delimiter.GetTokenIndex()
			cursor, valid := newRuleValidation(stream).parse(start, end, fql.FqlParserRULE_expression)
			if valid && cursor.LA(1) == antlr.TokenEOF {
				verified = antlr.NewInterval(start, end)
			}
		}

		return waitForEventOperandIssue{
			message:  "Expected source expression after 'IN' in WAITFOR EVENT",
			hint:     `Provide an observable source expression, e.g. WAITFOR EVENT "message" IN source.`,
			label:    "missing source expression",
			span:     spanFromTokenSafe(delimiter, src),
			verified: verified,
		}, true
	}

	return waitForEventOperandIssue{}, false
}

func waitForEventOperandEventIndex(tokens []antlr.Token, offending antlr.Token) int {
	// A completed group no longer owns failures in the surrounding expression.
	// At the closing token itself an inner operand may still be missing.
	depth := 0
	for idx := len(tokens) - 1; idx > 0; idx-- {
		tok := tokens[idx]
		if tok.GetStart() > offending.GetStart() {
			continue
		}
		switch tok.GetTokenType() {
		case fql.FqlLexerCloseParen, fql.FqlLexerCloseBracket, fql.FqlLexerCloseBrace,
			fql.FqlLexerTemplateExprEnd:
			if tok.GetStart() < offending.GetStart() {
				depth++
			}
		case fql.FqlLexerOpenParen, fql.FqlLexerOpenBracket, fql.FqlLexerOpenBrace,
			fql.FqlLexerTemplateExprStart:
			if depth == 0 {
				return -1
			}
			depth--
		case fql.FqlLexerWaitfor:
			if depth == 0 {
				return -1
			}
		case fql.FqlLexerEvent:
			if depth == 0 && tokens[idx-1].GetTokenType() == fql.FqlLexerWaitfor {
				return idx
			}
		}
	}

	return -1
}

func waitForEventOperandInIndex(tokens []antlr.Token, start int) int {
	var delimiters [8]int
	open := delimiters[:0]
	selected := -1

	for idx := start; idx < len(tokens); idx++ {
		tokenType := tokens[idx].GetTokenType()
		if len(open) == 0 {
			if isWaitForOperandBoundary(tokenType) {
				break
			}

			if tokenType == fql.FqlLexerIn {
				selected = idx
			}
		}

		var inScope bool
		open, inScope = advanceTokenScope(open, tokenType)
		if !inScope {
			break
		}
	}

	return selected
}

func missingWaitForOperand(tokens []antlr.Token, event, operand int) bool {
	if operand >= len(tokens) {
		return true
	}

	tokenType := tokens[operand].GetTokenType()
	if isWaitForOperandBoundary(tokenType) {
		return true
	}

	if !isScopeCloser(tokenType) {
		return false
	}

	// The closer supplies evidence only when it matches the wait's
	// enclosing scope.
	var delimiters [8]int
	open := delimiters[:0]
	for _, token := range tokens[:event] {
		var inScope bool
		open, inScope = advanceTokenScope(open, token.GetTokenType())
		if !inScope {
			open = open[:0]
		}
	}

	return len(open) > 0 && open[len(open)-1] == tokenType
}

func isWaitForOperandBoundary(tokenType int) bool {
	switch tokenType {
	case fql.FqlLexerTemplateExprEnd,
		fql.FqlLexerWhen,
		fql.FqlLexerSemiColon,
		fql.FqlLexerReturn,
		fql.FqlLexerLet,
		fql.FqlLexerVar,
		fql.FqlLexerFor,
		fql.FqlLexerDelete:
		return true
	default:
		return false
	}
}

func waitForEventMissingInBoundary(src source.Source, stream *antlr.CommonTokenStream, event, first antlr.Token) (source.Span, antlr.Interval) {
	// Only a real token following a recovery-free expression proves the
	// insertion boundary. A skipped terminal escape can only precede EOF.
	validation := newRuleValidation(stream)
	cursor, valid := validation.parse(first.GetTokenIndex(), stream.Size()-1, fql.FqlParserRULE_expression)
	if next := cursor.LT(1); valid && next.GetTokenType() != antlr.TokenEOF {
		// Recovery may later reject a closer inside this already valid operand.
		return spanFromTokenSafe(next, src), antlr.NewInterval(first.GetTokenIndex(), next.GetTokenIndex())
	}

	return spanFromTokenSafe(event, src), antlr.Interval{}
}

func waitForEmptyGroup(tokens []antlr.Token, offending antlr.Token) (string, string, source.Span, bool) {
	type candidate struct {
		mode            string
		synchronization string
		span            source.Span
		distance        int
	}

	var selected *candidate
	for idx, token := range tokens {
		if token.GetTokenType() != fql.FqlLexerWaitfor {
			continue
		}

		cursor := idx + 1
		var modeParts []string
		for cursor < len(tokens) && len(modeParts) < 2 {
			tokenType := tokens[cursor].GetTokenType()
			if tokenType == fql.FqlLexerAny || tokenType == fql.FqlLexerAll {
				break
			}

			modeParts = append(modeParts, strings.ToUpper(tokens[cursor].GetText()))
			cursor++
		}

		if cursor+2 >= len(tokens) {
			continue
		}

		modeText := strings.Join(modeParts, " ")
		switch modeText {
		case "", "EVENT", "EXISTS", "VALUE", "NOT EXISTS":
		default:
			continue
		}

		synchronizationToken := tokens[cursor]
		if synchronizationToken.GetTokenType() != fql.FqlLexerAny && synchronizationToken.GetTokenType() != fql.FqlLexerAll {
			continue
		}

		open := tokens[cursor+1]
		close := tokens[cursor+2]
		if open.GetTokenType() != fql.FqlLexerOpenBrace || close.GetTokenType() != fql.FqlLexerCloseBrace {
			continue
		}

		distance, related := waitForEmptyGroupDistance(tokens, idx, cursor+2, offending)
		if !related {
			continue
		}

		mode := ""
		if modeText != "" {
			mode = modeText + " "
		}

		found := candidate{
			mode:            mode,
			synchronization: strings.ToUpper(synchronizationToken.GetText()),
			span: source.Span{
				Start: open.GetStart(),
				End:   close.GetStop() + 1,
			},
			distance: distance,
		}

		if selected == nil || found.distance < selected.distance {
			selected = &found
		}
	}

	if selected == nil {
		return "", "", source.Span{}, false
	}

	return selected.mode, selected.synchronization, selected.span, true
}

func waitForEmptyGroupDistance(tokens []antlr.Token, waitForIndex, closeIndex int, offending antlr.Token) (int, bool) {
	waitFor := tokens[waitForIndex]
	close := tokens[closeIndex]
	offendingStart := offending.GetStart()
	if offendingStart >= waitFor.GetStart() && offendingStart <= close.GetStop() {
		return 0, true
	}

	nextIndex := closeIndex + 1
	if nextIndex < len(tokens) {
		next := tokens[nextIndex]
		if next.GetTokenType() == offending.GetTokenType() && next.GetStart() == offendingStart {
			return next.GetStart() - close.GetStop(), true
		}

		return 0, false
	}

	if offending.GetTokenType() == antlr.TokenEOF {
		return offendingStart - close.GetStop(), true
	}

	return 0, false
}

func waitForPredicateKeyword(offending *TokenNode) (string, *TokenNode) {
	if offending == nil {
		return "", nil
	}

	for _, node := range [2]*TokenNode{offending, offending.Prev()} {
		if is(node, "EXISTS") {
			if is(node.Prev(), "NOT") {
				return "NOT EXISTS", node
			}

			return "EXISTS", node
		}

		if is(node, "VALUE") {
			return "VALUE", node
		}
	}

	return "", nil
}

func waitForTriggerInlineWaitfor(offending *TokenNode) *TokenNode {
	if offending == nil {
		return nil
	}

	if is(offending, "TRIGGER") && is(offending.Next(), "WAITFOR") && hasWaitforBefore(offending) {
		return offending
	}

	for curr := offending; curr != nil; curr = curr.Prev() {
		if is(curr, "TRIGGER") {
			return nil
		}

		if is(curr, "WAITFOR") && is(curr.Prev(), "TRIGGER") && hasWaitforBefore(curr.Prev()) {
			return curr.Prev()
		}
	}

	return nil
}

func waitForTriggerInvalidBody(offending *TokenNode) *TokenNode {
	if offending == nil {
		return nil
	}

	if is(offending, "TRIGGER") && hasWaitforBefore(offending) {
		return offending
	}

	prev := offending.Prev()
	if is(prev, "TRIGGER") && hasWaitforBefore(prev) {
		return prev
	}

	return nil
}

func waitForEventEveryClause(tokens []antlr.Token, offending antlr.Token) (source.Span, bool) {
	event := waitForEventOperandEventIndex(tokens, offending)
	if event < 0 {
		return source.Span{}, false
	}

	// Prediction can rewind before a nested operand. Count lookahead at the
	// wait's level so the operand neither supplies a clause nor hides one.
	var delimiters [8]int
	open := delimiters[:0]
	ahead := 0
	for _, tok := range tokens[event+1:] {
		tokenType := tok.GetTokenType()
		if len(open) == 0 {
			if tok.GetStart() > offending.GetStop() {
				ahead++
				if ahead > 16 || stopsWaitForEventEveryScan(tok) {
					break
				}
			}

			if tokenType == fql.FqlLexerEvery {
				return SpanFromToken(tok), true
			}
		}

		var inScope bool
		open, inScope = advanceTokenScope(open, tokenType)
		if !inScope {
			break
		}
	}

	return source.Span{}, false
}

func stopsWaitForEventEveryScan(tok antlr.Token) bool {
	switch tok.GetTokenType() {
	case fql.FqlLexerSemiColon,
		fql.FqlLexerReturn,
		fql.FqlLexerLet,
		fql.FqlLexerVar,
		fql.FqlLexerFor,
		fql.FqlLexerWaitfor,
		fql.FqlLexerDispatch,
		fql.FqlLexerDelete,
		fql.FqlLexerQuery:
		return true
	case fql.FqlLexerIdentifier:
		return strings.EqualFold(tok.GetText(), "ON")
	default:
		return false
	}
}

func waitForMissingClauseValue(offending *TokenNode) (string, *TokenNode) {
	if offending == nil {
		return "", nil
	}

	for _, node := range [2]*TokenNode{offending, offending.Prev()} {
		if (is(node, "TIMEOUT") || is(node, "EVERY") || is(node, "BACKOFF") || is(node, "JITTER")) && hasWaitforBefore(node) {
			return strings.ToUpper(node.GetText()), node
		}
	}

	return "", nil
}

func hasWaitforBefore(node *TokenNode) bool {
	for curr := node.Prev(); curr != nil; curr = curr.Prev() {
		if is(curr, "WAITFOR") {
			return true
		}
	}

	return false
}
