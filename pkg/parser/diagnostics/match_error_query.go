package diagnostics

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func matchQueryErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, p antlr.Parser) bool {
	if err == nil || offending == nil {
		return false
	}

	if !isMismatched(err.Message) && !isMissing(err.Message) && !isNoAlternative(err.Message) && !isExtraneous(err.Message) && !has(err.Message, "queryexpression failed predicate") {
		return false
	}

	var stream antlr.TokenStream
	if p != nil {
		query := failingQuery(p)
		if query == nil {
			return false
		}

		stream = p.GetTokenStream()

		if with := p.GetCurrentToken(); with.GetTokenType() == fql.FqlParserWith && query.QueryOptionsOpt() != nil {
			err.Message = "WITH must appear before OPTIONS in QUERY"
			err.Hint = "Move the WITH clause before OPTIONS."
			err.Spans = []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(spanFromTokenSafe(with, src), "out-of-order WITH clause")}

			return true
		}
	} else if !hasPrevToken(offending, "QUERY", 64) && !is(offending, "QUERY") && !hasPrevToken(offending, "USING", 2) {
		return false
	}

	if (is(offending, "WITH") || is(offending, "OPTIONS")) && !hasPrevToken(offending, "USING", 2) {
		clause := offending.GetText()
		span := spanFromTokenSafe(offending.Token(), src)
		err.Message = fmt.Sprintf("Expected query %s expression after %s", queryClauseValueName(clause), clause)
		err.Hint = queryClauseHint(clause)
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing expression"),
		}
		return true
	}

	if prev := offending.Prev(); prev != nil && (is(prev, "WITH") || is(prev, "OPTIONS")) {
		span := spanFromTokenSafe(prev.Token(), src)
		clause := prev.GetText()
		err.Message = fmt.Sprintf("Expected query %s expression after %s", queryClauseValueName(clause), clause)
		err.Hint = queryClauseHint(clause)
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing expression"),
		}
		return true
	}

	if isMissingQueryLiteral(err.Message, offending) {
		spanNode := offending
		if prev := offending.Prev(); prev != nil && is(prev, "QUERY") {
			spanNode = prev
		}

		span := spanFromTokenSafe(spanNode.Token(), src)
		err.Message = "QUERY requires a query expression"
		err.Hint = "Provide a query expression, e.g. QUERY `.items` IN doc, QUERY email.body IN doc, or QUERY (prefix + selector) IN doc."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing query expression"),
		}

		return true
	}

	if expectsKeyword(err.Message, "in") && hasPrevToken(offending, "QUERY", 10) && hasQueryLiteralBetween(offending, 10) && !hasTokenBefore(offending, "QUERY", "IN", 10) {
		span := spanFromTokenSafe(offending.Token(), src)
		err.Message = "Expected IN after query expression"
		err.Hint = "Add IN <expr> after the query expression. Wrap computed query payloads in parentheses, e.g. QUERY (prefix + selector) IN doc."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing 'IN'"),
		}

		return true
	}

	if (is(offending, "USING") || is(offending, "WITH") || is(offending, "OPTIONS") || isEOF(offending)) && hasPrevToken(offending, "IN", 2) {
		span := spanFromTokenSafe(offending.Token(), src)
		err.Message = "Expected expression after IN"
		err.Hint = "Provide a source expression, e.g. QUERY `.items` IN doc."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "missing expression"),
		}

		return true
	}

	if span, ok := queryInvalidDialectLiteralSpan(src, offending, stream); ok {
		err.Message = "Dialect after USING must be an identifier"
		err.Hint = "Provide a dialect identifier such as css or xpath."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "invalid dialect"),
		}

		return true
	}

	if invalidDialect := queryInvalidDialectStringNode(offending); invalidDialect != nil {
		span := spanFromTokenSafe(invalidDialect.Token(), src)
		err.Message = "Dialect after USING must be an identifier"
		err.Hint = "Provide a dialect identifier such as css or xpath."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "invalid dialect"),
		}

		return true
	}

	if hasPrevToken(offending, "USING", 2) {
		if is(offending, "USING") {
			if next := offending.Next(); next != nil {
				if isEOF(next) {
					span := spanFromTokenSafe(offending.Token(), src)
					err.Message = "Expected dialect identifier after USING"
					err.Hint = "Provide a dialect identifier, e.g. USING css."
					err.Spans = []diagnostics.ErrorSpan{
						diagnostics.NewMainErrorSpan(span, "missing dialect"),
					}

					return true
				}

				if !isIdentifier(next) {
					span := spanFromTokenSafe(next.Token(), src)
					err.Message = "Dialect after USING must be an identifier"
					err.Hint = "Provide a dialect identifier such as css or xpath."
					err.Spans = []diagnostics.ErrorSpan{
						diagnostics.NewMainErrorSpan(span, "invalid dialect"),
					}

					return true
				}
			} else if dialectTokenInMessage(err.Message) {
				span := spanFromTokenSafe(offending.Token(), src)
				err.Message = "Dialect after USING must be an identifier"
				err.Hint = "Provide a dialect identifier such as css or xpath."
				err.Spans = []diagnostics.ErrorSpan{
					diagnostics.NewMainErrorSpan(span, "invalid dialect"),
				}

				return true
			} else if next := offending.Next(); next == nil || isEOF(next) || is(next, "WITH") || is(next, "OPTIONS") {
				span := spanFromTokenSafe(offending.Token(), src)
				err.Message = "Expected dialect identifier after USING"
				err.Hint = "Provide a dialect identifier, e.g. USING css."
				err.Spans = []diagnostics.ErrorSpan{
					diagnostics.NewMainErrorSpan(span, "missing dialect"),
				}

				return true
			}
		}

		if is(offending, "WITH") || is(offending, "OPTIONS") || isEOF(offending) {
			span := spanFromTokenSafe(offending.Token(), src)
			err.Message = "Expected dialect identifier after USING"
			err.Hint = "Provide a dialect identifier, e.g. USING css."
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "missing dialect"),
			}
			return true
		}

		if !isIdentifier(offending) {
			span := spanFromTokenSafe(offending.Token(), src)
			err.Message = "Dialect after USING must be an identifier"
			err.Hint = "Provide a dialect identifier such as css or xpath."
			err.Spans = []diagnostics.ErrorSpan{
				diagnostics.NewMainErrorSpan(span, "invalid dialect"),
			}
			return true
		}
	}

	if (is(offending, ".") || isStringLiteral(offending)) && hasPrevToken(offending, "USING", 4) {
		span := spanFromTokenSafe(offending.Token(), src)
		err.Message = "Dialect after USING must be an identifier"
		err.Hint = "Provide a dialect identifier such as css or xpath."
		err.Spans = []diagnostics.ErrorSpan{
			diagnostics.NewMainErrorSpan(span, "invalid dialect"),
		}
		return true
	}

	return false
}

func queryInvalidDialectLiteralSpan(src source.Source, offending *TokenNode, stream antlr.TokenStream) (source.Span, bool) {
	using := findPrevToken(offending, "USING", 64)
	if using == nil || using.Token().GetTokenType() != fql.FqlLexerUsing || src.Empty() {
		return source.Span{}, false
	}

	if tok := nextBufferedToken(stream, using.Token()); tok != nil {
		switch tok.GetTokenType() {
		case fql.FqlLexerStringLiteral:
			return SpanFromToken(tok), true
		case fql.FqlLexerBacktickOpen, fql.FqlLexerUnknownIdentifier:
			// The quoted fragment can extend beyond this token.
		default:
			return source.Span{}, false
		}
	} else if next := using.Next(); isStringLiteral(next) {
		return spanFromTokenSafe(next.Token(), src), true
	}

	// A partial history or a template can require inspecting the source.
	base := using.Token().GetStop() + 1
	lexer := lexerAtRune(src, using.Token(), base)
	if lexer == nil {
		return source.Span{}, false
	}

	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	first := tokens.LT(1)
	last := first

	switch first.GetTokenType() {
	case fql.FqlLexerStringLiteral:
	case fql.FqlLexerBacktickOpen:
		p := fql.NewFqlParser(tokens)
		p.RemoveErrorListeners()
		p.SetErrorHandler(NewErrorStrategy())
		// The opener already rules out an identifier. Extend the span only
		// through a real closer reached without recovery.
		problems := &ruleErrors{}
		lexical := &inspectionLexicalLimit{end: lexer.GetInputStream().Size()}
		lexer.AddErrorListener(lexical)
		p.AddErrorListener(problems)
		literal := p.TemplateLiteral()
		if close := literal.BacktickClose(); !problems.failed && close != nil && close.GetSymbol().GetTokenIndex() >= 0 && close.GetSymbol().GetStop() < lexical.end {
			last = close.GetSymbol()
		}
	default:
		// An unclosed single or double quote is lexed separately. Keep
		// the contiguous fragment as the invalid dialect in that case.
		if first.GetText() != "'" && first.GetText() != `"` {
			return source.Span{}, false
		}

		for {
			tokens.Consume()
			next := tokens.LT(1)
			if next.GetTokenType() == antlr.TokenEOF || next.GetStart() != last.GetStop()+1 {
				break
			}

			last = next
		}
	}

	return source.Span{Start: base + first.GetStart(), End: base + last.GetStop() + 1}, true
}

// Lookahead can buffer a token without consuming it into history. Reading
// only buffered tokens leaves both the lexer and parser cursors untouched.
func nextBufferedToken(stream antlr.TokenStream, after antlr.Token) antlr.Token {
	if stream == nil || after.GetTokenIndex() < 0 {
		return nil
	}

	for i := after.GetTokenIndex() + 1; i < stream.Size(); i++ {
		if tok := stream.Get(i); tok.GetChannel() == antlr.TokenDefaultChannel {
			return tok
		}
	}

	return nil
}

func queryInvalidDialectStringNode(offending *TokenNode) *TokenNode {
	for current, steps := offending, 0; current != nil && steps < 6; current, steps = current.Prev(), steps+1 {
		if isStringLiteral(current) && hasPrevToken(current, "USING", 4) {
			return current
		}
	}

	for current, steps := offending.Next(), 0; current != nil && steps < 6; current, steps = current.Next(), steps+1 {
		if isStringLiteral(current) && hasPrevToken(current, "USING", 4) {
			return current
		}
	}

	return nil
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

func isMissingQueryLiteral(msg string, offending *TokenNode) bool {
	if offending == nil {
		return false
	}

	if is(offending, "IN") && is(offending.Prev(), "QUERY") {
		return true
	}

	if is(offending, "QUERY") && is(offending.Next(), "IN") {
		return true
	}

	if hasPrevToken(offending, "QUERY", 10) && !hasQueryLiteralBetween(offending, 10) {
		return true
	}

	if has(msg, "stringliteral") || has(msg, "backtickopen") {
		return true
	}

	if isMismatched(msg) || isNoAlternative(msg) {
		if prev := offending.Prev(); prev != nil && is(prev, "QUERY") {
			return true
		}
	}

	if has(msg, "queryexpression failed predicate") {
		return true
	}

	return false
}

func expectsKeyword(msg string, keyword string) bool {
	return strings.Contains(strings.ToLower(msg), strings.ToLower(keyword))
}

func isEOF(node *TokenNode) bool {
	return node != nil && is(node, "<EOF>")
}

func hasTokenBefore(node *TokenNode, stopToken string, tokenText string, max int) bool {
	current := node
	for i := 0; i < max && current != nil; i++ {
		if is(current, stopToken) {
			return false
		}
		if is(current, tokenText) {
			return true
		}
		current = current.Prev()
	}
	return false
}

func hasQueryLiteralBetween(node *TokenNode, max int) bool {
	current := node
	for i := 0; i < max && current != nil; i++ {
		if is(current, "QUERY") {
			return false
		}
		if isStringLiteral(current) || isBacktickToken(current) || isParamToken(current) || isIdentifier(current) || (isSafeReservedWordToken(current) && !isQueryModifierToken(current)) {
			return true
		}
		current = current.Prev()
	}
	return false
}

func dialectTokenInMessage(msg string) bool {
	if has(msg, "stringliteral") || has(msg, "backtickopen") {
		return true
	}

	mismatched := extractMismatchedInput(msg)
	if mismatched == "" {
		mismatched = extractExtraneousInput(msg)
	}
	if isValidString(mismatched) || mismatched == "." {
		return true
	}

	return false
}

func isBacktickToken(node *TokenNode) bool {
	if node == nil || node.Token() == nil {
		return false
	}

	tt := node.Token().GetTokenType()
	return tt == fql.FqlLexerBacktickOpen || tt == fql.FqlLexerBacktickClose
}

func isParamToken(node *TokenNode) bool {
	if node == nil || node.Token() == nil {
		return false
	}

	return node.Token().GetTokenType() == fql.FqlLexerParam
}

func isQueryModifierToken(node *TokenNode) bool {
	if node == nil || node.Token() == nil {
		return false
	}

	switch node.Token().GetTokenType() {
	case fql.FqlLexerExists,
		fql.FqlLexerCount,
		fql.FqlLexerOne:
		return true
	default:
		return false
	}
}

func isSafeReservedWordToken(node *TokenNode) bool {
	if node == nil || node.Token() == nil {
		return false
	}

	switch node.Token().GetTokenType() {
	case fql.FqlLexerAnd,
		fql.FqlLexerOr,
		fql.FqlLexerAs,
		fql.FqlLexerDistinct,
		fql.FqlLexerFilter,
		fql.FqlLexerSort,
		fql.FqlLexerLimit,
		fql.FqlLexerCollect,
		fql.FqlLexerSortDirection,
		fql.FqlLexerInto,
		fql.FqlLexerKeep,
		fql.FqlLexerWith,
		fql.FqlLexerAll,
		fql.FqlLexerAny,
		fql.FqlLexerAt,
		fql.FqlLexerLeast,
		fql.FqlLexerAggregate,
		fql.FqlLexerEvent,
		fql.FqlLexerTimeout,
		fql.FqlLexerOptions,
		fql.FqlLexerEvery,
		fql.FqlLexerBackoff,
		fql.FqlLexerJitter,
		fql.FqlLexerExists,
		fql.FqlLexerValue,
		fql.FqlLexerCount,
		fql.FqlLexerOne:
		return true
	default:
		return false
	}
}
