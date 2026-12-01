package parser

import "github.com/antlr4-go/antlr/v4"

// TokenStreamTransformer wraps or reads the stream during New. To observe lexical
// failures during eager reads, configure the lexer supplying those tokens
// before reading them. A transformer that hides a replacement lexer behind a
// different token source owns its listeners. Listener changes after New apply
// only to subsequent callbacks.
type TokenStreamTransformer func(antlr.TokenStream) antlr.TokenStream
