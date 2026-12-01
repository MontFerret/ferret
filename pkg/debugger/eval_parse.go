package debugger

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"

	"github.com/MontFerret/ferret/v2/pkg/internal/sourceoffset"
	"github.com/MontFerret/ferret/v2/pkg/parser"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// Standalone expressions keep ANTLR's default handling of prediction notices.
// Allocate Ferret's diagnostic state on the first recognition failure.
type expressionDiagnostics struct {
	*antlr.DefaultErrorListener
	listener antlr.ErrorListener
	handler  *parserd.ErrorHandler
	text     string
}

func parseDebugExpression(text string) (fql.IExpressionContext, error) {
	reports := &expressionDiagnostics{text: text}
	p := parser.New(text)
	p.RemoveErrorListeners()
	p.AddErrorListener(reports)

	expr := p.Expression()
	atEOF := p.AtEOF()
	if reports.handler != nil && reports.handler.HasErrors() {
		return nil, reports.err()
	}

	if !atEOF {
		return nil, runtime.Error(runtime.ErrInvalidArgument, "debug expression contains unsupported trailing input")
	}

	return expr, nil
}

func (d *expressionDiagnostics) SyntaxError(recognizer antlr.Recognizer, offending any, line, column int, msg string, cause antlr.RecognitionException) {
	if d.listener == nil {
		src := source.NewAnonymous(d.text)
		d.handler = parserd.NewErrorHandler(src, 10)
		d.listener = parserd.NewErrorListener(src, d.handler, nil)
	}

	d.listener.SyntaxError(recognizer, offending, line, column, msg, cause)
}

func (d *expressionDiagnostics) err() error {
	errs := make([]error, 0, d.handler.Errors().Size())
	var offsets sourceoffset.Prefix
	for _, issue := range d.handler.Errors().Errors() {
		message := issue.Message
		for _, span := range issue.Spans {
			if span.Main {
				// Debugger text uses one-based character columns, including
				// column one at EOF immediately following a newline.
				start := offsets.Span(d.text, span.Span).Start
				prefix := d.text[:start]
				line := strings.Count(prefix, "\n") + 1
				column := utf8.RuneCountInString(prefix[strings.LastIndexByte(prefix, '\n')+1:]) + 1
				message = fmt.Sprintf("line %d:%d %s", line, column, message)

				break
			}
		}

		errs = append(errs, errors.New(message))
	}

	return errors.Join(errs...)
}
