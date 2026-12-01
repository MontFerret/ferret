package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func matchWhileLoopErrors(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition, inspect func() []antlr.Token) bool {
	if matchInvalidWhileLoopBinding(src, err, offending, event, inspect) {
		return true
	}

	if matchMissingWhileLoopCondition(src, err, offending) {
		return true
	}

	if matchStandaloneWhileLoop(src, err, offending, event) {
		return true
	}

	return false
}

func matchInvalidWhileLoopBinding(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition, inspect func() []antlr.Token) bool {
	head := findPrevToken(offending, "FOR", 4)
	if head == nil && is(offending.Next(), "FOR") {
		head = offending.Next()
	}
	if head == nil {
		return false
	}

	tokens := inspect()
	at := findLexedTokenIndex(tokens, head.Token())
	if at < 0 || at+2 >= len(tokens) {
		return false
	}

	binding := tokens[at+1]
	if binding.GetTokenType() == fql.FqlLexerDo || binding.GetTokenType() == fql.FqlLexerWhile ||
		isLoopVariableToken(&TokenNode{token: binding}) {
		return false
	}

	while := at + 2
	if tokens[while].GetTokenType() == fql.FqlLexerDo {
		while++
	}
	if while >= len(tokens) || tokens[while].GetTokenType() != fql.FqlLexerWhile {
		return false
	}

	reported := event.offender
	if reported == nil {
		reported = offending.Token()
	}
	if reported == nil || reported.GetStart() < tokens[at].GetStart() || reported.GetStart() > tokens[while].GetStart() {
		return false
	}

	err.Message = "Expected identifier before 'WHILE'"
	err.Hint = "Use 'FOR WHILE [condition]' or 'FOR x WHILE [condition]' syntax."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(spanFromTokenSafe(binding, src), "invalid binding"),
	}

	return true
}

func matchMissingWhileLoopCondition(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode) bool {
	whileToken := findWhileLoopHeaderToken(offending)
	if whileToken == nil {
		return false
	}

	span := spanFromTokenSafe(whileToken.Token(), src)
	err.Message = "Expected condition after 'WHILE'"
	err.Hint = "Use 'FOR WHILE [condition]' or 'FOR x WHILE [condition]' syntax."
	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "missing condition"),
	}

	return true
}

func matchStandaloneWhileLoop(src source.Source, err *diagnostics.Diagnostic, offending *TokenNode, event recognition) bool {
	loopKind, span, ok := findStandaloneWhileLoopSpan(src, offending, event)
	if !ok {
		return false
	}

	switch loopKind {
	case "DO WHILE":
		err.Message = "Standalone DO WHILE loops are not supported"
		err.Hint = "Use 'FOR DO WHILE [condition]' or 'FOR x DO WHILE [condition]' syntax."
	default:
		err.Message = "Standalone WHILE loops are not supported"
		err.Hint = "Use 'FOR WHILE [condition]' or 'FOR x WHILE [condition]' syntax."
	}

	err.Spans = []diagnostics.ErrorSpan{
		diagnostics.NewMainErrorSpan(span, "unsupported loop"),
	}

	return true
}

func findStandaloneWhileLoopSpan(src source.Source, offending *TokenNode, event recognition) (string, source.Span, bool) {
	whileToken := findStandaloneWhileLoopToken(offending)
	if whileToken == nil {
		if is(offending, "DO") && !hasPrevToken(offending, "FOR", 4) {
			if next := event.neighbor(offending.Token(), 1); tokenKind(next) == fql.FqlParserWhile {
				span := spanFromTokenSafe(offending.Token(), src)
				span.End = spanFromTokenSafe(next, src).End

				return "DO WHILE", span, true
			}
		}

		return "", source.Span{}, false
	}

	if is(whileToken.Prev(), "DO") {
		doSpan := spanFromTokenSafe(whileToken.Prev().Token(), src)
		whileSpan := spanFromTokenSafe(whileToken.Token(), src)

		return "DO WHILE", source.Span{
			Start: doSpan.Start,
			End:   whileSpan.End,
		}, true
	}

	return "WHILE", spanFromTokenSafe(whileToken.Token(), src), true
}

func findStandaloneWhileLoopToken(offending *TokenNode) *TokenNode {
	for _, node := range whileLoopTokenCandidates(offending) {
		if !is(node, "WHILE") {
			continue
		}

		if isWhileLoopHeaderToken(node) || hasPrevToken(node, "FOR", 4) {
			continue
		}

		return node
	}

	return nil
}

func findWhileLoopHeaderToken(offending *TokenNode) *TokenNode {
	for _, node := range whileLoopTokenCandidates(offending) {
		if isWhileLoopHeaderToken(node) {
			return node
		}
	}

	return nil
}

func isWhileLoopHeaderToken(node *TokenNode) bool {
	if !is(node, "WHILE") {
		return false
	}

	prev := node.Prev()
	switch {
	case is(prev, "FOR"):
		return true
	case is(prev, "DO") && is(prev.Prev(), "FOR"):
		return true
	case isLoopVariableToken(prev) && is(prev.Prev(), "FOR"):
		return true
	case is(prev, "DO") && isLoopVariableToken(prev.Prev()) && is(prev.PrevAt(2), "FOR"):
		return true
	default:
		return false
	}
}

func whileLoopTokenCandidates(offending *TokenNode) []*TokenNode {
	if offending == nil {
		return nil
	}

	candidates := []*TokenNode{offending}

	for i := 1; i <= 3; i++ {
		candidates = append(candidates, offending.PrevAt(i), offending.NextAt(i))
	}

	return candidates
}
