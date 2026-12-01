package diagnostics

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

const (
	incompleteTemplateEscapeMessage = "Incomplete escape sequence in template literal"
	incompleteTemplateEscapeHint    = "Complete the escape sequence or remove the trailing backslash, then add a closing '`'."
)

// lexicalFailure is input the lexer could not tokenize. The lexer skips
// [start, resume) and emits its next token at resume. Offsets are runes of the
// operation's source.
type lexicalFailure struct {
	start, resume int
}

// lexicalError records a failure of the operation's own lexer. ANTLR reports
// it with the base lexer still positioned at the failed token.
func (d *ErrorListener) lexicalError(lexer *antlr.BaseLexer) {
	input := lexer.GetInputStream()
	failure := lexicalFailure{
		start: lexer.TokenStartCharIndex,
		// BaseLexer.Recover skips one more character unless the failed match
		// already reached the end of input.
		resume: min(lexer.GetCharIndex()+1, input.Size()),
	}

	d.lexical = append(d.lexical, failure)
	d.handler.addLexical(failure.diagnostic(d.src, input))
}

// The default lexer mode ends in a rule that matches any character, so only a
// template can fail. Its rules need one more character after a backslash.
func (f lexicalFailure) diagnostic(src source.Source, input antlr.CharStream) *diagnostics.Diagnostic {
	first := input.GetText(f.start, f.start)
	span := source.Span{Start: f.start, End: f.resume}

	if first == `\` && f.start+1 == input.Size() {
		return &diagnostics.Diagnostic{
			Kind:    SyntaxError,
			Source:  src,
			Message: incompleteTemplateEscapeMessage,
			Hint:    incompleteTemplateEscapeHint,
			Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, "incomplete escape sequence")},
		}
	}

	return &diagnostics.Diagnostic{
		Kind:    SyntaxError,
		Source:  src,
		Message: fmt.Sprintf("Unexpected character '%s'", textDisplay(first)),
		Hint:    "Remove or replace this character.",
		Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, "unexpected character")},
	}
}

// failureResumedBy returns the lexical failure whose skipped input ends where
// offending starts. A parser report at that token describes the token sequence
// without the skipped input.
func (d *ErrorListener) failureResumedBy(offending antlr.Token) *lexicalFailure {
	if offending == nil {
		return nil
	}

	for i := range d.lexical {
		if d.lexical[i].resume == offending.GetStart() {
			return &d.lexical[i]
		}
	}

	return nil
}

// explains reports whether err repairs the boundary where the lexer skipped
// input. Such a repair follows from the lexical failure, which is already
// reported. Repairs anchored earlier remain independent.
func (f lexicalFailure) explains(err *diagnostics.Diagnostic) bool {
	start, ok := mainSpanStart(err)

	return ok && f.start <= start && start <= f.resume
}
