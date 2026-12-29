package parser_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/parser"
	parserd "github.com/MontFerret/ferret/v2/pkg/parser/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestLogicalExpressionsParseAtStatementEnd(t *testing.T) {
	queries := []string{
		`RETURN false ? 1 : true OR false`,
		`LET a = false ? 1 : true OR false RETURN a`,
		`RETURN 2 AND true OR true AND 0`,
		`RETURN NOT ((true) OR (NOT (2)))`,
		`RETURN [false ? 1 : true OR false]`,
		`RETURN false OR true AND false`,
		`RETURN 0 OR 1 AND 2`,
		`RETURN NOT (true OR false)`,
		`RETURN NOT NOT (true OR false)`,
		`RETURN true ? false : true OR false`,
		`RETURN false ? true OR false : true AND false`,
		`RETURN true ? false OR true : false AND true`,
		`RETURN 1 ? 2 : 3 AND 4`,
		`RETURN false ? 1 : true OR false OR true`,
		`RETURN true ? 1 : false ? 2 : true OR false`,
		`LET a = false ? 1 : true OR false
RETURN a`,
		`VAR a = 0
a = false ? 1 : true OR false
RETURN a`,
		`FUNC f() => false ? 1 : true OR false
RETURN f()`,
		`FUNC f() { RETURN false ? 1 : true OR false }
RETURN f()`,
		`RETURN FOR i IN [1, 2] FILTER i == 1 OR false RETURN i`,
		`RETURN FOR i IN [1, 2] FILTER false ? 1 : true OR false RETURN i`,
		`LET ready = true
ready OR false
RETURN ready`,
	}

	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			parseLogicalExpressionProgram(t, query)
		})
	}
}

func TestIncompleteLogicalExpressionsStillFail(t *testing.T) {
	queries := []string{
		`RETURN true OR`,
		`RETURN false ? 1 : true OR`,
		`RETURN true AND`,
		`LET a = true OR RETURN a`,
	}

	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			src := source.NewAnonymous(query)
			handler := parserd.NewErrorHandler(src, 10)
			p := parser.New(src.Content())
			p.RemoveErrorListeners()
			p.AddErrorListener(parserd.NewErrorListener(src, handler, nil))
			p.Program()
			if !handler.HasErrors() {
				t.Fatal("expected a syntax error")
			}
		})
	}
}

func parseLogicalExpressionProgram(t *testing.T, input string) {
	t.Helper()

	src := source.NewAnonymous(input)
	handler := parserd.NewErrorHandler(src, 10)
	p := parser.New(src.Content())
	p.RemoveErrorListeners()
	p.AddErrorListener(parserd.NewErrorListener(src, handler, nil))
	p.Program()
	if handler.HasErrors() {
		t.Fatalf("unexpected parse errors:\n%s", handler.Errors().Format())
	}
}
