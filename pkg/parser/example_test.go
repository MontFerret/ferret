package parser_test

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func ExampleNew_eagerTransformer() {
	src := source.NewAnonymous("RETURN `x\\")
	handler := parserd.NewErrorHandler(src, 10)
	listener := parserd.NewErrorListener(src, handler, nil)
	p := parser.New(src.Content(), func(stream antlr.TokenStream) antlr.TokenStream {
		lexer := stream.GetTokenSource().(antlr.Lexer)
		lexer.RemoveErrorListeners()
		lexer.AddErrorListener(listener)

		return stream
	}, func(stream antlr.TokenStream) antlr.TokenStream {
		stream.(*antlr.CommonTokenStream).Fill()

		return stream
	})

	fmt.Println(handler.Errors().First())
	p.RemoveErrorListeners()
	p.AddErrorListener(listener)
	p.Program()
	// Output:
	// Incomplete escape sequence in template literal
}
