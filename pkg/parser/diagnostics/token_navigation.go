package diagnostics

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

func tokenIsOn(token antlr.Token) bool {
	return token.GetTokenType() == fql.FqlLexerIdentifier && tokenLength(token) == 2 && strings.EqualFold(token.GetText(), "ON")
}

func isMemberNamePrefix(kind int) bool {
	return kind == fql.FqlParserDot || kind == fql.FqlParserNamespaceSegment
}

func hasPrevToken(node *TokenNode, tokenText string, steps int) bool {
	return findPrevToken(node, tokenText, steps) != nil
}

func findPrevToken(node *TokenNode, tokenText string, steps int) *TokenNode {
	current := node
	for i := 0; i < steps && current != nil; i++ {
		if is(current, tokenText) {
			return current
		}
		current = current.Prev()
	}

	return nil
}

func findNextToken(node *TokenNode, tokenText string, steps int) *TokenNode {
	current := node
	for i := 0; i < steps && current != nil; i++ {
		if is(current, tokenText) {
			return current
		}
		current = current.Next()
	}

	return nil
}

func bufferedTokenStream(stream antlr.TokenStream) *antlr.CommonTokenStream {
	if tracking, ok := stream.(*TrackingTokenStream); ok {
		stream = tracking.TokenStream
	}

	tokens, _ := stream.(*antlr.CommonTokenStream)

	return tokens
}

// Trivia does not consume the lookbehind budget for a parser decision.
func recoveryWindowStart(stream antlr.TokenStream, start, end int) int {
	if end-start <= recoveryWindow {
		return start
	}

	i := end
	for left := recoveryWindow; i > start && left > 0; {
		i--
		if stream.Get(i).GetChannel() == antlr.TokenDefaultChannel {
			left--
		}
	}

	return i
}

func analyzedTokenNode(history *TokenHistory, offending antlr.Token, p antlr.Parser) *TokenNode {
	var node *TokenNode
	if history != nil {
		node = cloneTokenChain(history.Last())
	} else if p != nil {
		stream := p.GetTokenStream()
		end := stream.Index()
		buffered := NewTokenHistory(recoveryWindow)
		for i := recoveryWindowStart(stream, 0, end); i < end; i++ {
			if token := stream.Get(i); token.GetChannel() == antlr.TokenDefaultChannel {
				buffered.Add(token)
			}
		}

		node = buffered.Last()
	}

	if node == nil {
		if offending == nil {
			return nil
		}

		return &TokenNode{token: offending}
	}

	if offending == nil || sameToken(node.token, offending) {
		return node
	}

	offendingNode := &TokenNode{token: offending, prev: node}
	node.next = offendingNode

	return node
}

func cloneTokenChain(head *TokenNode) *TokenNode {
	if head == nil {
		return nil
	}

	clonedHead := &TokenNode{token: head.token}
	clonedPrev := clonedHead

	for curr := head.Prev(); curr != nil; curr = curr.Prev() {
		cloned := &TokenNode{token: curr.token}
		clonedPrev.prev = cloned
		cloned.next = clonedPrev
		clonedPrev = cloned
	}

	return clonedHead
}

func sameToken(a, b antlr.Token) bool {
	if a == nil || b == nil {
		return a == b
	}

	return a.GetTokenType() == b.GetTokenType() &&
		a.GetStart() == b.GetStart() &&
		a.GetStop() == b.GetStop()
}

// advanceTokenScope tracks expected closers. An unmatched or mismatched
// closer ends the region that can supply evidence for the current repair.
func advanceTokenScope(open []int, tokenType int) ([]int, bool) {
	switch tokenType {
	case fql.FqlLexerOpenParen:
		return append(open, fql.FqlLexerCloseParen), true
	case fql.FqlLexerOpenBracket:
		return append(open, fql.FqlLexerCloseBracket), true
	case fql.FqlLexerOpenBrace:
		return append(open, fql.FqlLexerCloseBrace), true
	case fql.FqlLexerBacktickOpen:
		return append(open, fql.FqlLexerBacktickClose), true
	case fql.FqlLexerTemplateExprStart:
		return append(open, fql.FqlLexerTemplateExprEnd), true
	}

	if !isScopeCloser(tokenType) {
		return open, true
	}

	if len(open) == 0 || open[len(open)-1] != tokenType {
		return open, false
	}

	return open[:len(open)-1], true
}

func isScopeCloser(tokenType int) bool {
	switch tokenType {
	case fql.FqlLexerCloseParen, fql.FqlLexerCloseBracket, fql.FqlLexerCloseBrace,
		fql.FqlLexerBacktickClose, fql.FqlLexerTemplateExprEnd:
		return true
	default:
		return false
	}
}
