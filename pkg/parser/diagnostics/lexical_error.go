package diagnostics

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type syntaxRepair uint8

const (
	noSyntaxRepair syntaxRepair = iota
	templateClosingRepair
	genericEOFRepair
)

const (
	incompleteTemplateEscapeMessage = "Incomplete escape sequence in template literal"
	incompleteTemplateEscapeHint    = "Complete the escape sequence or remove the trailing backslash, then add a closing '`'."
)

// ANTLR calls the authoritative listener before Recover skips the failed
// match. Unless matching reached EOF, recovery skips one additional rune.
func (d *ErrorListener) lexicalError(lexer *antlr.BaseLexer) {
	input := lexer.GetInputStream()
	span := source.Span{Start: lexer.TokenStartCharIndex, End: min(lexer.GetCharIndex()+1, input.Size())}
	first := input.GetText(span.Start, span.Start)
	if first == `\` && span.Start+1 == input.Size() {
		// Default mode has a catch-all. Only a template escape can fail here.
		d.escapeEnd = span.End
		d.handler.addLexical(&diagnostics.Diagnostic{
			Kind:    SyntaxError,
			Source:  d.src,
			Message: incompleteTemplateEscapeMessage,
			Hint:    incompleteTemplateEscapeHint,
			Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, "incomplete escape sequence")},
		})

		return
	}

	d.handler.addLexical(&diagnostics.Diagnostic{
		Kind:    SyntaxError,
		Source:  d.src,
		Message: fmt.Sprintf("Unexpected character '%s'", textDisplay(first)),
		Hint:    "Remove or replace this character.",
		Spans:   []diagnostics.ErrorSpan{diagnostics.NewMainErrorSpan(span, "unexpected character")},
	})
}

// Prediction can report an earlier token while a matcher repairs the final
// template. Compare the actual proposed correction at admission, after any
// lookahead performed during classification has had a chance to report the escape.
func (d *ErrorListener) explainsTemplateRepair(repair syntaxRepair, err *diagnostics.Diagnostic) bool {
	if d.escapeEnd == 0 || repair == noSyntaxRepair {
		return false
	}

	for _, span := range err.Spans {
		if !span.Main || span.Span.Start != span.Span.End {
			continue
		}

		switch repair {
		case templateClosingRepair:
			return span.Span.Start == d.escapeEnd-1 || span.Span.Start == d.escapeEnd
		case genericEOFRepair:
			return span.Span.Start == d.escapeEnd
		}
	}

	return false
}
