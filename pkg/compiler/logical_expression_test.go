package compiler_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestLogicalExpressionsCompileAtStatementEnd(t *testing.T) {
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

	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Full} {
		c, err := compiler.New(compiler.WithOptimizationLevel(level))
		if err != nil {
			t.Fatalf("create compiler: %v", err)
		}

		for _, query := range queries {
			t.Run(level.String()+"/"+query, func(t *testing.T) {
				if _, err := c.Compile(t.Context(), source.NewAnonymous(query)); err != nil {
					t.Fatalf("compile failed: %v", err)
				}

				if _, err := c.Analyze(source.NewAnonymous(query)); err != nil {
					t.Fatalf("analyze failed: %v", err)
				}
			})
		}
	}
}

func TestIncompleteLogicalExpressionsStillFailCompilation(t *testing.T) {
	c, err := compiler.New()
	if err != nil {
		t.Fatalf("create compiler: %v", err)
	}

	queries := []string{
		`RETURN true OR`,
		`RETURN false ? 1 : true OR`,
		`RETURN true AND`,
		`LET a = true OR RETURN a`,
	}

	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			if _, err := c.Compile(t.Context(), source.NewAnonymous(query)); err == nil {
				t.Fatal("expected compilation to fail")
			}
		})
	}
}
