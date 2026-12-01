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

func matchWaitForErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, stream *antlr.CommonTokenStream, analysis *syntaxAnalysis) bool {
	if err == nil || offending == nil || offending.Token() == nil {
		return false
	}

	var tokens []antlr.Token
	if !src.Empty() && offending.Token() != nil {
		stream, tokens = waitForInspectionTokens(src.Content(), stream)
	}

	if mode, synchronization, openSpan, ok := waitForEmptyGroup(tokens, offending.Token()); ok {
		err.Message = fmt.Sprintf("WAITFOR %s%s group requires at least one arm", mode, synchronization)
		err.Hint = "Add at least one expression or event subscription between the braces."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(openSpan, "empty synchronization group"),
		}

		return true
	}

	// History can end at a completed group after prediction rewinds. A repair
	// at the earlier offender wins only when its operand parsed without recovery;
	// otherwise the inspected inner expression still owns its failure.
	operandOffender := offending.Token()
	if next := offending.Next(); next != nil && next.Token() != nil {
		operandOffender = next.Token()
	}

	issue, ok := waitForEventOperandError(src, tokens, stream, operandOffender)
	rewound := operandOffender.GetStart() < offending.Token().GetStart()
	if operandOffender != offending.Token() && (!ok || rewound && issue.verified.Stop <= issue.verified.Start) {
		issue, ok = waitForEventOperandError(src, tokens, stream, offending.Token())
	}

	if ok {
		if analysis != nil && issue.verified.Stop > issue.verified.Start {
			analysis.verified = append(analysis.verified, issue.verified)
		}

		err.Message = issue.message
		err.Hint = issue.hint
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(issue.span, issue.label),
		}

		return true
	}

	if has(err.Message, "waitforpredicate failed predicate") {
		if keyword, spanNode := waitForPredicateKeyword(offending); keyword != "" {
			span := spanFromTokenSafe(spanNode.Token(), src)
			err.Message = fmt.Sprintf("Expected expression after '%s' in WAITFOR predicate", keyword)
			err.Hint = fmt.Sprintf("Provide an expression after %s, e.g. WAITFOR %s x.", keyword, keyword)
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing expression"),
			}

			return true
		}
	}

	if keyword, spanNode := waitForPredicateKeyword(offending); keyword != "" {
		if is(offending, "RETURN") || isMissing(err.Message) || isNoAlternative(err.Message) {
			span := spanFromTokenSafe(spanNode.Token(), src)
			err.Message = fmt.Sprintf("Expected expression after '%s' in WAITFOR predicate", keyword)
			err.Hint = fmt.Sprintf("Provide an expression after %s, e.g. WAITFOR %s x.", keyword, keyword)
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing expression"),
			}

			return true
		}
	}

	if spanNode := waitForTriggerInlineWaitfor(offending); spanNode != nil {
		span := spanFromTokenSafe(spanNode.Token(), src)
		err.Message = "Nested WAITFOR in TRIGGER shorthand must use a parenthesized block"
		err.Hint = "Use TRIGGER (...), e.g. TRIGGER (WAITFOR EVENT \"ready\" IN target)."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "parenthesize nested wait"),
		}

		return true
	}

	if spanNode := waitForTriggerInvalidBody(offending); spanNode != nil {
		span := spanFromTokenSafe(spanNode.Token(), src)
		err.Message = "Expected trigger statement after 'TRIGGER' in WAITFOR EVENT"
		err.Hint = "Use a side-effect statement or TRIGGER (...), e.g. TRIGGER target <- \"click\"."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing trigger statement"),
		}

		return true
	}

	if span, ok := waitForEventEveryClause(tokens, offending); ok {
		err.Message = "EVERY is not valid for WAITFOR EVENT"
		err.Hint = "Remove EVERY; event waits subscribe to the event stream and use TIMEOUT as the wait deadline. Use WAITFOR VALUE ... EVERY ... for polling expressions."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "unsupported clause"),
		}

		return true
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

		return true
	}

	return false
}

type waitForEventOperandIssue struct {
	message  string
	hint     string
	label    string
	span     source.Span
	verified antlr.Interval
}

// All WAITFOR inspections share one tokenization from the start of the source,
// including template mode transitions and the original rune offsets.
func waitForInspectionTokens(text string, stream *antlr.CommonTokenStream) (*antlr.CommonTokenStream, []antlr.Token) {
	if stream == nil {
		stream = antlr.NewCommonTokenStream(inspectionLexer(asciiUpper(text)), antlr.TokenDefaultChannel)
	} else if !slices.ContainsFunc(stream.GetAllTokens(), func(tok antlr.Token) bool { return tok.GetTokenType() == fql.FqlLexerWaitfor }) {
		// A wait owning this offender must already have been buffered.
		return stream, nil
	}

	stream.Fill()
	var tokens []antlr.Token
	for _, tok := range stream.GetAllTokens() {
		if tok.GetChannel() == antlr.TokenDefaultChannel && tok.GetTokenType() != antlr.TokenEOF {
			tokens = append(tokens, tok)
		}
	}

	return stream, tokens
}

func waitForEventOperandError(src source.Source, tokens []antlr.Token, stream *antlr.CommonTokenStream, offending antlr.Token) (waitForEventOperandIssue, bool) {
	eventIndex := waitForEventOperandEventIndex(tokens, offending)
	if eventIndex < 0 {
		return waitForEventOperandIssue{}, false
	}

	event := tokens[eventIndex]
	if eventIndex+1 >= len(tokens) {
		return waitForEventOperandIssue{
			message: "Expected event expression after 'EVENT' in WAITFOR",
			hint:    `Provide an event name expression, e.g. WAITFOR EVENT "message" IN source.`,
			label:   "missing event expression",
			span:    spanFromTokenSafe(event, src),
		}, true
	}

	first := tokens[eventIndex+1]
	if first.GetTokenType() == fql.FqlLexerAny || first.GetTokenType() == fql.FqlLexerAll {
		return waitForEventOperandIssue{}, false
	}

	if first.GetTokenType() == fql.FqlLexerIn || waitForEventOperandStatementBoundary(first) {
		return waitForEventOperandIssue{
			message: "Expected event expression after 'EVENT' in WAITFOR",
			hint:    `Provide an event name expression, e.g. WAITFOR EVENT "message" IN source.`,
			label:   "missing event expression",
			span:    spanFromTokenSafe(event, src),
		}, true
	}

	inIndex := waitForEventOperandInIndex(tokens, eventIndex+1)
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
	if inIndex+1 >= len(tokens) || waitForEventOperandStatementBoundary(tokens[inIndex+1]) {
		return waitForEventOperandIssue{
			message: "Expected source expression after 'IN' in WAITFOR EVENT",
			hint:    `Provide an observable source expression, e.g. WAITFOR EVENT "message" IN source.`,
			label:   "missing source expression",
			span:    spanFromTokenSafe(delimiter, src),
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
	depth := 0
	selected := -1

	for idx := start; idx < len(tokens); idx++ {
		token := tokens[idx]
		if depth == 0 && waitForEventOperandStatementBoundary(token) {
			break
		}

		switch token.GetTokenType() {
		case fql.FqlLexerOpenParen, fql.FqlLexerOpenBracket, fql.FqlLexerOpenBrace, fql.FqlLexerBacktickOpen:
			depth++
		case fql.FqlLexerCloseParen, fql.FqlLexerCloseBracket, fql.FqlLexerCloseBrace, fql.FqlLexerBacktickClose:
			if depth > 0 {
				depth--
			}
		case fql.FqlLexerIn:
			if depth == 0 {
				selected = idx
			}
		}
	}

	return selected
}

func waitForEventOperandStatementBoundary(token antlr.Token) bool {
	switch token.GetTokenType() {
	case fql.FqlLexerTemplateExprEnd, fql.FqlLexerWhen,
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

	if is(offending, "EXISTS") {
		if is(offending.Prev(), "NOT") {
			return "NOT EXISTS", offending
		}

		return "EXISTS", offending
	}

	if is(offending, "VALUE") {
		return "VALUE", offending
	}

	if is(offending.Prev(), "EXISTS") {
		if is(offending.Prev().Prev(), "NOT") {
			return "NOT EXISTS", offending.Prev()
		}

		return "EXISTS", offending.Prev()
	}

	if is(offending.Prev(), "VALUE") {
		return "VALUE", offending.Prev()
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

func waitForEventEveryClause(tokens []antlr.Token, offending *TokenNode) (source.Span, bool) {
	if !hasWaitforBefore(offending) {
		return source.Span{}, false
	}

	event := waitForEventOperandEventIndex(tokens, offending.Token())
	if event < 0 {
		return source.Span{}, false
	}

	// Count lookahead in default-channel tokens. A keyword inside template
	// interpolation belongs to that expression, even when it spells EVERY.
	templateDepth, ahead := 0, 0
	for _, tok := range tokens[event+1:] {
		after := tok.GetStart() > offending.Token().GetStop()
		if after {
			ahead++
			if ahead > 16 {
				break
			}
		}

		switch tok.GetTokenType() {
		case fql.FqlLexerBacktickOpen:
			templateDepth++
		case fql.FqlLexerBacktickClose:
			templateDepth--
		case fql.FqlLexerTemplateExprEnd:
			if templateDepth == 0 {
				return source.Span{}, false
			}
		case fql.FqlLexerEvery:
			if templateDepth == 0 {
				return SpanFromToken(tok), true
			}
		default:
			if after && templateDepth == 0 && stopsWaitForEventEveryScan(tok) {
				return source.Span{}, false
			}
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

func asciiUpper(input string) string {
	out := []byte(input)

	for i, ch := range out {
		if ch >= 'a' && ch <= 'z' {
			out[i] = ch - ('a' - 'A')
		}
	}

	return string(out)
}

func waitForMissingClauseValue(offending *TokenNode) (string, *TokenNode) {
	if offending == nil {
		return "", nil
	}

	if is(offending, "TIMEOUT") || is(offending, "EVERY") || is(offending, "BACKOFF") || is(offending, "JITTER") {
		if hasWaitforBefore(offending) {
			return strings.ToUpper(offending.GetText()), offending
		}
	}

	prev := offending.Prev()
	if prev != nil {
		if is(prev, "TIMEOUT") || is(prev, "EVERY") || is(prev, "BACKOFF") || is(prev, "JITTER") {
			if hasWaitforBefore(prev) {
				return strings.ToUpper(prev.GetText()), prev
			}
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
