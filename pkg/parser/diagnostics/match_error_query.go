package diagnostics

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func matchQueryErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition, analysis *syntaxAnalysis) bool {
	if err == nil || offending.Token() == nil {
		return false
	}

	predicate := event.failedPredicateIn(fql.FqlParserRULE_queryExpression)
	if !event.is(inputMismatch|missingTokenReport|predictionFailure|extraTokenReport) && !predicate {
		return false
	}

	if event.parser == nil {
		return matchQueryFromHistory(src, err, offending)
	}

	p := event.parser
	query := failingQuery(p)
	if query == nil {
		if stop := predictedQueryPayload(event, analysis); stop != nil {
			reportMissingQueryIn(src, err, stop)

			return true
		}

		return false
	}

	current := p.GetCurrentToken()
	context := p.GetParserRuleContext()
	payload := query.QueryPayload()
	previous := event.neighbor(event.offender, -1)

	if query.In() == nil {
		if predicate && queryModifierKind(tokenKind(current)) && tokenKind(event.neighbor(current, 1)) == fql.FqlParserIn ||
			payload != nil && context == payload && tokenKind(payload.GetStart()) == fql.FqlParserIn {
			reportMissingQueryPayload(src, err, query.GetStart())

			return true
		}

		if context == query && payload != nil && payload.GetStop() != nil && sameToken(previous, payload.GetStop()) &&
			!event.is(extraTokenReport) && event.expects(fql.FqlParserIn) {
			reportMissingQueryIn(src, err, payload.GetStop())

			return true
		}

		if payload != nil && current.GetTokenType() == fql.FqlParserQuestionMark && context.GetRuleIndex() == fql.FqlParserRULE_memberExpressionPath {
			return matchComputedQueryPayload(src, err, payload.GetStart(), current, analysis)
		}

		return false
	}

	in := query.In().GetSymbol()
	if sameToken(event.neighbor(current, -1), in) {
		switch current.GetTokenType() {
		case antlr.TokenEOF, fql.FqlParserUsing, fql.FqlParserWith, fql.FqlParserOptions:
			reportMissingQuerySource(src, err, in)

			return true
		}
	}

	if current.GetTokenType() == fql.FqlParserWith && query.QueryOptionsOpt() != nil &&
		(context == query || context.GetRuleIndex() == fql.FqlParserRULE_program) {
		err.Message = "WITH must appear before OPTIONS in QUERY"
		err.Hint = "Move the WITH clause before OPTIONS."
		err.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(spanFromTokenSafe(current, src), "out-of-order WITH clause")}

		return true
	}

	if tokenKind(previous) == fql.FqlParserWith || tokenKind(previous) == fql.FqlParserOptions {
		if context.GetParent() == query.QueryWithOpt() || context.GetParent() == query.QueryOptionsOpt() {
			reportMissingQueryClause(src, err, previous)

			return true
		}
	}

	if (context == query || context.GetRuleIndex() == fql.FqlParserRULE_program || context.GetRuleIndex() == fql.FqlParserRULE_body) &&
		(current.GetTokenType() == fql.FqlParserWith || current.GetTokenType() == fql.FqlParserOptions) &&
		queryClauseHasNoValue(p.GetTokenStream().LA(2)) {
		reportMissingQueryClause(src, err, current)

		return true
	}

	var using antlr.Token
	if current.GetTokenType() == fql.FqlParserUsing && (context == query || context.GetRuleIndex() == fql.FqlParserRULE_program) {
		using = current
	} else if clause := query.Using(); context == query && clause != nil && sameToken(previous, clause.GetSymbol()) {
		using = previous
	}
	if using == nil {
		return false
	}

	var tokens *antlr.CommonTokenStream
	if analysis != nil {
		tokens = analysis.tokens
	}

	return matchQueryDialect(src, err, using, tokens)
}

func queryClauseHasNoValue(kind int) bool {
	switch kind {
	case antlr.TokenEOF, fql.FqlParserCloseParen, fql.FqlParserCloseBrace, fql.FqlParserCloseBracket, fql.FqlParserTemplateExprEnd, fql.FqlParserComma:
		return true
	default:
		return false
	}
}

// A ternary can fail while predicting a postfix member path. Diagnose the
// grouping only when the complete expression before the outer IN parses.
func matchComputedQueryPayload(src source.Source, err *diagnostics.Diagnostic, start, question antlr.Token, analysis *syntaxAnalysis) bool {
	if analysis == nil || start == nil || start.GetTokenIndex() < 0 {
		return false
	}

	var scope []int
	for i := start.GetTokenIndex(); i >= 0 && i-start.GetTokenIndex() <= recoveryWindow; i = analysis.tokens.NextTokenOnChannel(i+1, antlr.TokenDefaultChannel) {
		token := analysis.tokens.Get(i)
		if atStatementBoundary(token.GetTokenType()) && len(scope) == 0 {
			return false
		}

		if token.GetTokenType() == fql.FqlParserIn && len(scope) == 0 && i > question.GetTokenIndex() {
			if !analysis.complete(start.GetTokenIndex(), i, fql.FqlParserRULE_expression, false) {
				return false
			}

			span := spanFromTokenSafe(start, src)
			span.End = spanFromTokenSafe(analysis.tokens.Get(analysis.previous(i)), src).End
			err.Message = "Parenthesize the computed QUERY payload"
			err.Hint = "Wrap the query expression in parentheses before IN."
			err.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, "needs parentheses")}

			return true
		}

		var ok bool
		scope, ok = advanceTokenScope(scope, token.GetTokenType())
		if !ok {
			return false
		}
	}

	return false
}

func matchQueryFromHistory(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	if using := findPrevToken(offending, "USING", 2); using != nil && hasPrevToken(using, "QUERY", 64) {
		return matchQueryDialect(src, err, using.Token(), nil)
	}

	for _, query := range []*TokenNode{offending, offending.Prev(), offending.PrevAt(2)} {
		if !is(query, "QUERY") {
			continue
		}

		next := query.Next()
		if queryModifierKind(tokenKind(next.Token())) {
			next = next.Next()
		}
		if is(next, "IN") {
			reportMissingQueryPayload(src, err, query.Token())

			return true
		}
	}

	if in := offending.Prev(); is(in, "IN") && isEOF(offending) && hasPrevToken(in, "QUERY", 64) {
		reportMissingQuerySource(src, err, in.Token())

		return true
	}

	return false
}

// A failed decision can rewind before the QUERY rule. Its expected set says
// nothing about the offender. Validate a local payload ending at that token.
func predictedQueryPayload(event recognition, analysis *syntaxAnalysis) antlr.Token {
	if !event.is(predictionFailure) || analysis == nil || event.offender == nil {
		return nil
	}

	current := event.parser.GetCurrentToken()
	if current.GetTokenType() != fql.FqlParserQuery || !sameToken(current, event.parser.GetParserRuleContext().GetStart()) {
		return nil
	}

	start, end := analysis.next(current.GetTokenIndex()+1), event.offender.GetTokenIndex()
	if start >= end || end >= analysis.tokens.Size() || end-start > recoveryWindow || event.offender.GetTokenType() == fql.FqlParserIn {
		return nil
	}

	if queryModifierKind(analysis.tokens.Get(start).GetTokenType()) {
		start = analysis.next(start + 1)
	}
	if start >= end {
		return nil
	}

	cursor, valid := analysis.parseRule(start, end, fql.FqlParserRULE_queryPayload)
	if valid && cursor.LA(1) == antlr.TokenEOF {
		return cursor.LT(-1)
	}

	return nil
}

func queryModifierKind(kind int) bool {
	return kind == fql.FqlParserExists || kind == fql.FqlParserCount || kind == fql.FqlParserOne
}

func reportMissingQueryPayload(src source.Source, err *diagnostics.Diagnostic, query antlr.Token) {
	err.Message = "QUERY requires a query expression"
	err.Hint = "Provide a query expression, e.g. QUERY `.items` IN doc, QUERY email.body IN doc, or QUERY (prefix + selector) IN doc."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(spanFromTokenSafe(query, src), "missing query expression"),
	}
}

func reportMissingQueryIn(src source.Source, err *diagnostics.Diagnostic, stop antlr.Token) {
	err.Message = "Expected IN after query expression"
	err.Hint = "Add IN <expr> after the query expression. Wrap computed query payloads in parentheses, e.g. QUERY (prefix + selector) IN doc."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(insertionSpanAfterToken(stop, src), "missing 'IN'"),
	}
}

func reportMissingQuerySource(src source.Source, err *diagnostics.Diagnostic, in antlr.Token) {
	err.Message = "Expected expression after IN"
	err.Hint = "Provide a source expression, e.g. QUERY `.items` IN doc."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(insertionSpanAfterToken(in, src), "missing expression"),
	}
}

func reportMissingQueryClause(src source.Source, err *diagnostics.Diagnostic, token antlr.Token) {
	clause := strings.ToUpper(token.GetText())
	err.Message = fmt.Sprintf("Expected query %s expression after %s", queryClauseValueName(clause), clause)
	err.Hint = queryClauseHint(clause)
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(spanFromTokenSafe(token, src), "missing expression"),
	}
}

func matchQueryDialect(src source.Source, err *diagnostics.Diagnostic, using antlr.Token, tokens *antlr.CommonTokenStream) bool {
	kind, span := queryDialectToken(src, using, tokens)
	switch kind {
	case antlr.TokenEOF, fql.FqlParserWith, fql.FqlParserOptions:
		reportMissingQueryDialect(err, spanFromTokenSafe(using, src))
	case fql.FqlParserIdentifier:
		return false
	default:
		reportInvalidQueryDialect(err, span)
	}

	return true
}

func reportInvalidQueryDialect(err *diagnostics.Diagnostic, span source.Span) {
	err.Message = "Dialect after USING must be an identifier"
	err.Hint = "Provide a dialect identifier such as css or xpath."
	err.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, "invalid dialect")}
}

func reportMissingQueryDialect(err *diagnostics.Diagnostic, span source.Span) {
	err.Message = "Expected dialect identifier after USING"
	err.Hint = "Provide a dialect identifier, e.g. USING css."
	err.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, "missing dialect")}
}

func queryDialectToken(src source.Source, using antlr.Token, tokens *antlr.CommonTokenStream) (int, source.Span) {
	// The production buffer retains absolute coordinates and lexer modes.
	// A source-only caller starts just after the default-mode USING token.
	base, start := 0, using.GetTokenIndex()+1
	var lexical *inspectionLexicalLimit
	if tokens == nil || start <= 0 {
		base = using.GetStop() + 1
		lexer := lexerAtRune(src, using, base)
		if lexer == nil {
			return antlr.TokenEOF, source.Span{}
		}

		lexical = &inspectionLexicalLimit{end: lexer.GetInputStream().Size()}
		lexer.AddErrorListener(lexical)
		tokens = antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
		start = 0
	}

	at := tokens.NextTokenOnChannel(start, antlr.TokenDefaultChannel)
	if at < 0 {
		return antlr.TokenEOF, source.Span{}
	}

	first := tokens.Get(at)
	last := first
	switch first.GetTokenType() {
	case fql.FqlLexerBacktickOpen:
		// Copy only a fully buffered stream so the speculative parser can
		// never fetch tokens independently from the live lexer.
		tokens.Fill()
		cursor, valid := newRuleValidation(tokens).parse(at, tokens.Size()-1, fql.FqlParserRULE_templateLiteral)
		if close := cursor.LT(-1); valid && tokenKind(close) == fql.FqlLexerBacktickClose && (lexical == nil || close.GetStop() < lexical.end) {
			last = close
		}
	case fql.FqlLexerUnknownIdentifier:
		// An unclosed quote is lexed separately. Keep its contiguous prefix.
		switch first.GetText() {
		case "'", `"`, "´":
			for i := tokens.NextTokenOnChannel(at+1, antlr.TokenDefaultChannel); i >= 0; i = tokens.NextTokenOnChannel(i+1, antlr.TokenDefaultChannel) {
				next := tokens.Get(i)
				if next.GetTokenType() == antlr.TokenEOF || next.GetStart() != last.GetStop()+1 {
					break
				}

				last = next
			}
		}
	}

	return first.GetTokenType(), source.Span{Start: base + first.GetStart(), End: base + last.GetStop() + 1}
}

func queryClauseHint(clause string) string {
	switch clause {
	case "WITH":
		return "Provide a params expression, e.g. WITH { params: [1] }."
	case "OPTIONS":
		return "Provide an options expression, e.g. OPTIONS { timeout: 5000 }."
	default:
		return "Provide a query clause expression."
	}
}

func queryClauseValueName(clause string) string {
	switch clause {
	case "WITH":
		return "params"
	case "OPTIONS":
		return "options"
	default:
		return "clause"
	}
}

// A rejected trailing clause may be reported by program after queryExpression
// has returned. Its completed query is on the right edge of the parsed tree.
func failingQuery(p antlr.Parser) fql.IQueryExpressionContext {
	ctx := p.GetParserRuleContext()

	for parent := ctx; parent != nil; parent, _ = parent.GetParent().(antlr.ParserRuleContext) {
		if q, ok := parent.(fql.IQueryExpressionContext); ok {
			return q
		}
	}

	switch p.GetCurrentToken().GetTokenType() {
	case fql.FqlParserWith, fql.FqlParserOptions, fql.FqlParserUsing:
	default:
		return nil
	}

	query, _ := completedRule(p, fql.FqlParserRULE_queryExpression).(fql.IQueryExpressionContext)

	return query
}

func isEOF(node *TokenNode) bool {
	return tokenKind(node.Token()) == antlr.TokenEOF || is(node, "<EOF>")
}
