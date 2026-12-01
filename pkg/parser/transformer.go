package parser

import "github.com/antlr4-go/antlr/v4"

// TokenStreamTransformer wraps or reads the stream during New. To observe lexical
// failures during eager reads, configure the original stream's token source
// (an antlr.Lexer) in the first transformer, before reading or buffering tokens.
// Listener changes after New apply only to subsequent callbacks.
type TokenStreamTransformer func(antlr.TokenStream) antlr.TokenStream
