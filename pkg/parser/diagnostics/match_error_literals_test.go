package diagnostics

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestQueryDialectInspectionExtendsOnlyThroughRealCloser(t *testing.T) {
	const prefix = "// 😀\r\nRETURN QUERY `.x` IN @doc USING "
	for _, tc := range []struct{ tail, want string }{
		{"`é${1}`", "`é${1}`"},
		{"`é${WAITFOR EVENT 'x' ın @s}`", "`é${WAITFOR EVENT 'x' ın @s}`"},
		{"`é` `later\\", "`é`"},
		{"`é\\", "`"},
		{"`é", "`"},
		{"`é${1 + }`", "`"},
	} {
		q := prefix + tc.tail
		stream, tokens := waitForInspectionTokens(q, nil)
		var using *TokenNode
		for _, token := range tokens {
			if token.GetTokenType() == fql.FqlLexerUsing {
				using = &TokenNode{token: token}
				break
			}
		}
		for _, input := range []*antlr.CommonTokenStream{stream, nil} {
			kind, span := queryDialectToken(source.NewAnonymous(q), using.Token(), input)
			if kind != fql.FqlLexerBacktickOpen || string([]rune(q)[span.Start:span.End]) != tc.want {
				t.Errorf("%q (buffered=%v): span %+v, want %q", tc.tail, input != nil, span, tc.want)
			}
		}
	}
}
