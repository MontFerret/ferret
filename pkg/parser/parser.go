//go:generate antlr -Xexact-output-dir -o fql -package fql -visitor -Dlanguage=Go antlr/FqlLexer.g4 antlr/FqlParser.g4
//go:generate go run ./tools/patch_lexer.go
package parser

import (
	antlr "github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
)

type Parser struct {
	lexer   antlr.Lexer
	tree    *fql.FqlParser
	program *fql.ProgramContext
}

// New applies transformers synchronously, in order, to the query's token stream.
// Listener methods configure the parser and the final stream's lexer. If the
// stream hides its lexer, they configure the original lexer. With lazy streams,
// callers can install listeners before the first token read (including AtEOF).
func New(query string, tr ...TokenStreamTransformer) *Parser {
	input := antlr.NewInputStream(query)
	// converts tokens to upper case, so now it doesn't matter
	// in which case the tokens were entered
	upper := newCaseChangingStream(input, true)
	var lexer antlr.Lexer = fql.NewFqlLexer(upper)

	var stream antlr.TokenStream
	stream = antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	// Apply all transformations to the token stream
	for _, transform := range tr {
		stream = transform(stream)
	}
	if active, ok := stream.GetTokenSource().(antlr.Lexer); ok {
		lexer = active
	}

	p := fql.NewFqlParser(stream)
	p.BuildParseTrees = true
	p.SetErrorHandler(diagnostics.NewErrorStrategy())

	return &Parser{lexer: lexer, tree: p}
}

// Expression parses a standalone expression.
func (p *Parser) Expression() fql.IExpressionContext {
	return p.tree.Expression()
}

// AtEOF reports whether the parser consumed the complete input.
func (p *Parser) AtEOF() bool {
	return p.tree.GetCurrentToken().GetTokenType() == antlr.TokenEOF
}

func (p *Parser) GetLiteralNames() []string {
	return p.tree.GetLiteralNames()[:]
}

// AddErrorListener adds listener to the lexer and the parser. A lexical failure
// is reported with ANTLR's base lexer as recognizer and a nil offending symbol; a syntax
// error is reported with the parser and its offending token.
func (p *Parser) AddErrorListener(listener antlr.ErrorListener) {
	p.lexer.AddErrorListener(listener)
	p.tree.AddErrorListener(listener)
}

// RemoveErrorListeners removes every listener from the lexer and the parser,
// including ANTLR's console listeners.
func (p *Parser) RemoveErrorListeners() {
	p.lexer.RemoveErrorListeners()
	p.tree.RemoveErrorListeners()
}

// Program parses and returns the source program, caching the parse tree so
// syntax diagnostics can be inspected before visitors consume it.
func (p *Parser) Program() *fql.ProgramContext {
	if p.program == nil {
		p.program = p.tree.Program().(*fql.ProgramContext)
	}

	return p.program
}

func (p *Parser) Visit(visitor fql.FqlParserVisitor) interface{} {
	return visitor.VisitProgram(p.Program())
}

func (p *Parser) Walk(listener fql.FqlParserListener) {
	antlr.ParseTreeWalkerDefault.Walk(listener, p.Program())
}
