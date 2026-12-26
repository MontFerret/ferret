package parser_test

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

func BenchmarkIdentifierLexing(b *testing.B) {
	input := "RETURN ENCODING::JSON_PARSE(CONCAT(foo_123, sha256, value1x, namespace2::value_))"
	b.ReportAllocs()

	for b.Loop() {
		lexer := fql.NewFqlLexer(antlr.NewInputStream(input))
		lexer.GetAllTokens()
	}
}

func TestIdentifierDigitUnderscore(t *testing.T) {
	for _, input := range []string{"base64_encode", "base64_decode", "a1_b", "value1_", "foo_123", "x1_y2_z3", "sha256"} {
		t.Run(input, func(t *testing.T) {
			tokens := fql.NewFqlLexer(antlr.NewInputStream(input)).GetAllTokens()
			if len(tokens) != 1 || tokens[0].GetTokenType() != fql.FqlLexerIdentifier || tokens[0].GetText() != input {
				t.Fatalf("identifier %q was split: %v", input, tokens)
			}

			tokens = fql.NewFqlLexer(antlr.NewInputStream(input + "::")).GetAllTokens()
			if len(tokens) != 1 || tokens[0].GetTokenType() != fql.FqlLexerNamespaceSegment {
				t.Fatalf("namespace %q was split: %v", input, tokens)
			}
		})
	}
}

func TestParamNameLexing(t *testing.T) {
	// Every keyword must be usable as a parameter name, including ones added later.
	names := []string{"foo_1", "AND", "OR", "NOT", "ASC", "DESC", "TRUE", "false"}
	for _, literal := range fql.NewFqlLexer(antlr.NewInputStream("")).GetLiteralNames() {
		name := strings.Trim(literal, "'")
		if name != "" && unicode.IsLetter(rune(name[0])) {
			names = append(names, name)
		}
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			tokens := fql.NewFqlLexer(antlr.NewInputStream("@" + name + "+RETURN")).GetAllTokens()
			want := []int{fql.FqlLexerParam, fql.FqlLexerIdentifier, fql.FqlLexerPlus, fql.FqlLexerReturn}

			if got := tokenTypes(tokens); !slices.Equal(got, want) {
				t.Fatalf("unexpected token types: got %v, want %v", got, want)
			}

			if got := tokens[1].GetText(); got != name {
				t.Fatalf("unexpected parameter name: got %q, want %q", got, name)
			}
		})
	}
}

func TestParamWithoutAdjacentNameKeepsNextToken(t *testing.T) {
	for input, want := range map[string][]int{
		"@":         {fql.FqlLexerParam},
		"@!":        {fql.FqlLexerParam, fql.FqlLexerNot},
		"@\nRETURN": {fql.FqlLexerParam, fql.FqlLexerLineTerminator, fql.FqlLexerReturn},
	} {
		if got := tokenTypes(fql.NewFqlLexer(antlr.NewInputStream(input)).GetAllTokens()); !slices.Equal(got, want) {
			t.Errorf("unexpected token types for %q: got %v, want %v", input, got, want)
		}
	}
}

func tokenTypes(tokens []antlr.Token) []int {
	types := make([]int, 0, len(tokens))
	for _, token := range tokens {
		types = append(types, token.GetTokenType())
	}

	return types
}
