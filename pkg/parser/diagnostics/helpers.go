package diagnostics

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/source"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

func SpanFromRuleContext(ctx antlr.ParserRuleContext) source.Span {
	start := ctx.GetStart()
	stop := ctx.GetStop()

	if start == nil || stop == nil {
		return source.Span{Start: 0, End: 0}
	}

	return source.Span{Start: start.GetStart(), End: stop.GetStop() + 1}
}

func SpanFromToken(tok antlr.Token) source.Span {
	if tok == nil {
		return source.Span{Start: 0, End: 0}
	}

	return source.Span{Start: tok.GetStart(), End: tok.GetStop() + 1}
}

func spanFromTokenSafe(tok antlr.Token, src source.Source) source.Span {
	if tok == nil {
		return source.Span{Start: 0, End: 0}
	}

	start := tok.GetStart()
	end := tok.GetStop() + 1 // exclusive end

	if start < 0 {
		start = 0
	}

	if end < start {
		end = start
	}

	var maxLen int
	if input := tok.GetInputStream(); input != nil {
		maxLen = input.Size()
	} else {
		maxLen = utf8.RuneCountInString(src.Content())
	}

	if end > maxLen {
		end = maxLen
	}

	if start > maxLen {
		start = maxLen
	}

	return source.Span{Start: start, End: end}
}

// end is the exclusive end of the faithfully tokenized prefix. A speculative
// parser may look past the fragment it ultimately consumes.
type inspectionLexicalLimit struct {
	*antlr.DefaultErrorListener
	end int
}

func (l *inspectionLexicalLimit) SyntaxError(recognizer antlr.Recognizer, _ any, _, _ int, _ string, _ antlr.RecognitionException) {
	lexer := recognizer.(*antlr.BaseLexer)
	l.end = min(l.end, lexer.TokenStartCharIndex)
}

// inspectionLexer lexes text for diagnostic inspection. It has no console or publishing
// listener. Validators can attach a local recorder before reading tokens.
func inspectionLexer(text string) *fql.FqlLexer {
	lexer := fql.NewFqlLexer(antlr.NewInputStream(text))
	lexer.RemoveErrorListeners()

	return lexer
}

// Lex a suffix without moving the original parser's cursor. The new tokens
// have local rune coordinates relative to start.
func lexerAtRune(src source.Source, tok antlr.Token, start int) *fql.FqlLexer {
	input := tok.GetInputStream()
	if input == nil {
		input = antlr.NewInputStream(src.Content())
	}

	if start < 0 || start >= input.Size() {
		return nil
	}

	text := input.GetText(start, input.Size()-1)

	return inspectionLexer(asciiUpper(text))
}

// Insertion points do not consume source characters, including at EOF. Keep
// ANTLR offsets here; compiler and formatter publication converts them to bytes.
func insertionSpanAfterToken(tok antlr.Token, src source.Source) source.Span {
	span := spanFromTokenSafe(tok, src)
	span.Start = span.End

	return span
}

func isIdentifier(node *TokenNode) bool {
	if node == nil {
		return false
	}

	token := node.Token()

	if token == nil {
		return false
	}

	tt := token.GetTokenType()

	return tt == fql.FqlLexerIdentifier || tt == fql.FqlLexerIgnoreIdentifier
}

func isLoopVariableToken(node *TokenNode) bool {
	if node == nil {
		return false
	}

	token := node.Token()

	if token == nil {
		return false
	}

	switch token.GetTokenType() {
	case fql.FqlLexerIdentifier,
		fql.FqlLexerIgnoreIdentifier,
		fql.FqlLexerAnd,
		fql.FqlLexerOr,
		fql.FqlLexerAs,
		fql.FqlLexerDistinct,
		fql.FqlLexerFilter,
		fql.FqlLexerSort,
		fql.FqlLexerLimit,
		fql.FqlLexerCollect,
		fql.FqlLexerCount,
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
		fql.FqlLexerOne:
		return true
	default:
		return false
	}
}

func isKeyword(node *TokenNode) bool {
	if node == nil {
		return false
	}

	token := node.Token()

	if token == nil {
		return false
	}

	ttype := token.GetTokenType()

	// 0 is usually invalid; <EOF> is -1
	if ttype <= 0 || ttype >= len(fql.FqlLexerLexerStaticData.LiteralNames) {
		return false
	}

	lit := fql.FqlLexerLexerStaticData.LiteralNames[ttype]

	return strings.HasPrefix(lit, "'") && strings.HasSuffix(lit, "'")
}

func isQuote(input string) bool {
	if input == "\"" || input == "'" || input == "`" {
		return true
	}

	return false
}

func isValidString(input string) bool {
	if input == "" {
		return false
	}

	if isQuote(input) {
		return true
	}

	if len(input) >= 2 {
		first := input[0:1]
		last := input[len(input)-1:]
		return isQuote(first) && isQuote(last) && first == last
	}

	return false
}

func is(node *TokenNode, expected string) bool {
	if node == nil || node.token == nil {
		return false
	}

	// Reading token text copies it, so reject longer tokens first. Case
	// conversion keeps the rune count, and expected has no more runes than bytes.
	if tokenLength(node.token) > len(expected) {
		return false
	}

	text := node.GetText()

	return text != "" && strings.ToUpper(text) == expected
}

func anyIs(first, second *TokenNode, expected string) *TokenNode {
	if is(first, expected) {
		return first
	}

	if is(second, expected) {
		return second
	}

	return nil
}

func has(msg string, substr string) bool {
	return strings.Contains(strings.ToLower(msg), strings.ToLower(substr))
}

// ANTLR excerpts contain user text. Only the leading report identifies the
// inline-recovery family or a missing token.
func reportStartsWith(msg, prefix string) bool {
	msg = strings.TrimPrefix(msg, "Syntax error: ")

	return len(msg) >= len(prefix) && strings.EqualFold(msg[:len(prefix)], prefix)
}

func isMismatched(msg string) bool {
	return reportStartsWith(msg, "mismatched input ")
}

func isNoAlternative(msg string) bool {
	return reportStartsWith(msg, "no viable alternative at input ")
}

func isMissing(msg string) bool {
	return reportStartsWith(msg, "missing ")
}

func isMissingToken(msg string, token string) bool {
	return reportStartsWith(msg, "missing '"+token+"' at ")
}

func extractNoAlternativeInput(msg string) string {
	re := regexp.MustCompile(`no viable alternative at input\s+(?P<input>.+)`)
	match := re.FindStringSubmatch(msg)

	if match == nil || len(match) <= re.SubexpIndex("input") {
		return ""
	}

	return strings.Trim(match[re.SubexpIndex("input")], "'")
}

func extractNoAlternativeInputs(msg string) []string {
	re := regexp.MustCompile(`no viable alternative at input\s+(?P<input>.+)`)
	match := re.FindStringSubmatch(msg)

	if match == nil || len(match) <= re.SubexpIndex("input") {
		return []string{}
	}

	input := match[re.SubexpIndex("input")]
	input = strings.TrimPrefix(input, "'")
	input = strings.TrimSuffix(input, "'")

	return strings.Fields(input)
}

func isExtraneous(msg string) bool {
	return reportStartsWith(msg, "extraneous input ")
}

func extractExtraneousInput(msg string) string {
	re := regexp.MustCompile(`extraneous input\s+(?P<input>.+?)\s+expecting`)
	match := re.FindStringSubmatch(msg)

	if match == nil || len(match) <= re.SubexpIndex("input") {
		return ""
	}

	input := match[re.SubexpIndex("input")]
	input = strings.TrimPrefix(input, "'")
	input = strings.TrimSuffix(input, "'")

	return input
}

func extractMismatchedInput(msg string) string {
	re := regexp.MustCompile(`mismatched input\s+(?P<input>.+?)\s+expecting`)
	match := re.FindStringSubmatch(msg)

	if match == nil || len(match) <= re.SubexpIndex("input") {
		return ""
	}

	input := match[re.SubexpIndex("input")]
	input = strings.TrimPrefix(input, "'")
	input = strings.TrimSuffix(input, "'")

	return input
}

func expectsToken(p antlr.Parser, token int) bool {
	for _, interval := range p.GetExpectedTokens().GetIntervals() {
		if interval.Contains(token) {
			return true
		}
	}
	return false
}

// A rejected suffix can surface after its owning rule returned. Follow only the
// right edge whose last consumed token is immediately before the failure.
func completedRule(p antlr.Parser, rule int) antlr.ParserRuleContext {
	previous := p.GetTokenStream().LT(-1)
	ctx := p.GetParserRuleContext()
	for ctx != nil && ctx.GetChildCount() > 0 {
		if ctx.GetRuleIndex() == rule && ctx.GetStop() == previous {
			return ctx
		}

		ctx, _ = ctx.GetChild(ctx.GetChildCount() - 1).(antlr.ParserRuleContext)
	}

	return nil
}

func atStatementBoundary(kind int) bool {
	switch kind {
	case antlr.TokenEOF, fql.FqlParserLet, fql.FqlParserVar, fql.FqlParserReturn:
		return true
	}

	return false
}
