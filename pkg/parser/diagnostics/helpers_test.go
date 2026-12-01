package diagnostics

import (
	"testing"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestIsMismatched(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"contains mismatched input", "mismatched input 'FOR' expecting", true},
		{"case insensitive", "MISMATCHED INPUT 'FOR' expecting", true},
		{"does not contain", "syntax error at position 5", false},
		{"partial match", "matched input error", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isMismatched(tt.msg)
			if result != tt.want {
				t.Errorf("isMismatched(%q) = %v, want %v", tt.msg, result, tt.want)
			}
		})
	}
}

func TestIsNoAlternative(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"contains no viable alternative", "no viable alternative at input 'FOR'", true},
		{"case insensitive", "NO VIABLE ALTERNATIVE at input 'FOR'", true},
		{"does not contain", "syntax error at position 5", false},
		{"partial match", "no alternative found", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isNoAlternative(tt.msg)
			if result != tt.want {
				t.Errorf("isNoAlternative(%q) = %v, want %v", tt.msg, result, tt.want)
			}
		})
	}
}

func TestIsMissing(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"contains missing", "missing ';' at 'FOR'", true},
		{"case insensitive", "MISSING token", true},
		{"does not contain", "syntax error at position 5", false},
		{"partial match", "miss token", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isMissing(tt.msg)
			if result != tt.want {
				t.Errorf("isMissing(%q) = %v, want %v", tt.msg, result, tt.want)
			}
		})
	}
}

func TestIsMissingToken(t *testing.T) {
	tests := []struct {
		name  string
		msg   string
		token string
		want  bool
	}{
		{"contains both missing and token", "missing ';' at 'FOR'", ";", true},
		{"case insensitive", "MISSING ';' AT 'FOR'", ";", true},
		{"missing but wrong token", "missing ';' at 'FOR'", ":", false},
		{"no missing", "syntax error at ';'", ";", false},
		{"no token", "missing something", ";", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isMissingToken(tt.msg, tt.token)
			if result != tt.want {
				t.Errorf("isMissingToken(%q, %q) = %v, want %v", tt.msg, tt.token, result, tt.want)
			}
		})
	}
}

func TestIsExtraneous(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"contains extraneous input", "extraneous input 'FOR' expecting", true},
		{"case insensitive", "EXTRANEOUS INPUT 'FOR' expecting", true},
		{"does not contain", "syntax error at position 5", false},
		{"partial match", "extra input error", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isExtraneous(tt.msg)
			if result != tt.want {
				t.Errorf("isExtraneous(%q) = %v, want %v", tt.msg, result, tt.want)
			}
		})
	}
}

func TestSpanFromTokenSafe_EdgeCases(t *testing.T) {
	src := source.New("test.fql", "LET x = 1") // Length: 9

	// Test nil token
	result := spanFromTokenSafe(nil, src)
	expected := source.Span{Start: 0, End: 0}
	if result != expected {
		t.Errorf("spanFromTokenSafe(nil, src) = %v, want %v", result, expected)
	}
}

func TestSpanFromTokenSafePreservesEmptyTokens(t *testing.T) {
	for _, text := range []string{"", "RETURN", "RETURN \"é😀\""} {
		t.Run(text, func(t *testing.T) {
			src := source.New("test.fql", text)
			if got := spanFromTokenSafe(nil, src); got != (source.Span{}) {
				t.Fatalf("nil token span = %+v, want [0,0)", got)
			}

			lexer := fql.NewFqlLexer(antlr.NewInputStream(text))
			for token := lexer.NextToken(); ; token = lexer.NextToken() {
				if token.GetTokenType() != antlr.TokenEOF {
					continue
				}

				offset := utf8.RuneCountInString(text)
				want := source.Span{Start: offset, End: offset}
				if got := spanFromTokenSafe(token, src); got != want {
					t.Fatalf("EOF span = %+v, want ANTLR insertion %+v", got, want)
				}

				break
			}
		})
	}
}

func TestSpanFromTokenSafeUnavailableCoordinates(t *testing.T) {
	for _, text := range []string{"", "RETURN", "// 😀"} {
		eof := utf8.RuneCountInString(text)
		for _, bounds := range [][2]int{{-1, -1}, {0, -1}, {99, 98}, {99, 100}, {2, 0}} {
			token := antlr.NewCommonToken(&antlr.TokenSourceCharStreamPair{}, 0, antlr.TokenDefaultChannel, bounds[0], bounds[1])
			span := spanFromTokenSafe(token, source.NewAnonymous(text))
			if span.Start < 0 || span.Start > span.End || span.End > eof {
				t.Fatalf("%q / %v: invalid fallback span %+v", text, bounds, span)
			}
			if bounds[0] > eof && span != (source.Span{Start: eof, End: eof}) {
				t.Fatalf("%q / %v: span = %+v, want insertion at %d", text, bounds, span, eof)
			}
		}
	}
}

func TestIsIdentifier_NilCases(t *testing.T) {
	if isIdentifier(nil) {
		t.Error("isIdentifier(nil) should return false")
	}

	node := &TokenNode{token: nil}
	if isIdentifier(node) {
		t.Error("isIdentifier with nil token should return false")
	}
}

func TestIsKeyword_NilCases(t *testing.T) {
	if isKeyword(nil) {
		t.Error("isKeyword(nil) should return false")
	}

	node := &TokenNode{token: nil}
	if isKeyword(node) {
		t.Error("isKeyword with nil token should return false")
	}
}
