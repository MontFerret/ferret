package debugger

import (
	"github.com/MontFerret/ferret/v2/pkg/parser"
	"github.com/MontFerret/ferret/v2/pkg/parser/fql"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func parseDebugExpression(text string) (fql.IExpressionContext, error) {
	reports := &expressionDiagnostics{text: text}
	p := parser.New(text)
	p.RemoveErrorListeners()
	p.AddErrorListener(reports)

	expr := p.Expression()
	// Checking EOF can trigger a final lexical callback.
	atEOF := p.AtEOF()
	if err := reports.err(); err != nil {
		return nil, err
	}

	if !atEOF {
		return nil, runtime.Error(runtime.ErrInvalidArgument, "debug expression contains unsupported trailing input")
	}

	return expr, nil
}
