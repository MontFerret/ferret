package parser

import "github.com/antlr4-go/antlr/v4"

// TokenStreamTransformer wraps the token stream before the parser is created.
// It must not read tokens: lexing starts with the first parse call, after the
// caller has installed its error listeners.
type TokenStreamTransformer func(antlr.TokenStream) antlr.TokenStream
