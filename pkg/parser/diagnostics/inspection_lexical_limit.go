package diagnostics

import "github.com/antlr4-go/antlr/v4"

// inspectionLexicalLimit records where tokenization first skipped input. A
// speculative parser may look past the fragment it ultimately consumes.
type inspectionLexicalLimit struct {
	antlr.DefaultErrorListener
	end int
}

func (l *inspectionLexicalLimit) SyntaxError(recognizer antlr.Recognizer, _ any, _, _ int, _ string, _ antlr.RecognitionException) {
	lexer := recognizer.(*antlr.BaseLexer)
	l.end = min(l.end, lexer.TokenStartCharIndex)
}
