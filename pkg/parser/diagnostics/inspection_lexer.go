package diagnostics

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// inspectionLexer creates a silent lexer for diagnostic token inspection.
// Validators can attach a local recorder before reading tokens.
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

func asciiUpper(input string) string {
	out := []byte(input)

	for i, ch := range out {
		if ch >= 'a' && ch <= 'z' {
			out[i] = ch - ('a' - 'A')
		}
	}

	return string(out)
}

func lexDefaultTokens(input string) []antlr.Token {
	lexer := inspectionLexer(input)
	tokens := make([]antlr.Token, 0)

	for {
		token := lexer.NextToken()
		if token == nil || token.GetTokenType() == antlr.TokenEOF {
			break
		}

		if token.GetChannel() == antlr.TokenDefaultChannel {
			tokens = append(tokens, token)
		}
	}

	return tokens
}

func bufferedDefaultTokens(stream *antlr.CommonTokenStream) []antlr.Token {
	stream.Fill()

	var tokens []antlr.Token
	for _, token := range stream.GetAllTokens() {
		if token.GetChannel() == antlr.TokenDefaultChannel && token.GetTokenType() != antlr.TokenEOF {
			tokens = append(tokens, token)
		}
	}

	return tokens
}
