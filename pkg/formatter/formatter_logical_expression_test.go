package formatter

import (
	"bytes"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/test/spec"
)

func TestFormatterLogicalExpressionsRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "ternary false branch or", input: "RETURN false ? 1 : true OR false"},
		{name: "parenthesized ternary false branch or", input: "RETURN false ? 1 : (true OR false)"},
		{name: "let ternary false branch or", input: "LET a = false ? 1 : true OR false RETURN a"},
		{name: "parenthesized let ternary false branch or", input: "LET a = false ? 1 : (true OR false) RETURN a"},
		{name: "chained and or", input: "RETURN 2 AND true OR true AND 0"},
		{name: "parenthesized chained and or", input: "RETURN (2 AND true) OR (true AND 0)"},
		{name: "not grouped logical", input: "RETURN NOT ((true) OR (NOT (2)))"},
		{name: "array ternary false branch or", input: "RETURN [false ? 1 : true OR false]"},
		{name: "or then and", input: "RETURN false OR true AND false"},
		{name: "numeric or then and", input: "RETURN 0 OR 1 AND 2"},
		{name: "not parenthesized or", input: "RETURN NOT (true OR false)"},
		{name: "double not parenthesized or", input: "RETURN NOT NOT (true OR false)"},
		{name: "ternary false branch nested or", input: "RETURN true ? false : true OR false"},
		{name: "ternary both branches logical", input: "RETURN false ? true OR false : true AND false"},
		{name: "ternary true branch or", input: "RETURN true ? false OR true : false AND true"},
		{name: "ternary false branch and", input: "RETURN 1 ? 2 : 3 AND 4"},
		{name: "ternary false branch chained or", input: "RETURN false ? 1 : true OR false OR true"},
		{name: "assignment ternary false branch or", input: "VAR a = 0\na = false ? 1 : true OR false\nRETURN a"},
		{name: "function arrow ternary false branch or", input: "FUNC f() => false ? 1 : true OR false\nRETURN f()"},
		{name: "filter logical or", input: "RETURN FOR i IN [1, 2] FILTER i == 1 OR false RETURN i"},
		{name: "expression statement logical or", input: "LET ready = true\nready OR false\nRETURN ready"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			formatted := formatParenthesesStable(t, test.input)

			for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Full} {
				t.Run(optimizationNameForFormatter(level), func(t *testing.T) {
					originalProgram, err := spec.Compile(test.input, level)
					if err != nil {
						t.Fatalf("compile original: %v", err)
					}

					formattedProgram, err := spec.Compile(formatted, level)
					if err != nil {
						t.Fatalf("compile formatted: %v\n%s", err, formatted)
					}

					originalResult, err := spec.Run(originalProgram)
					if err != nil {
						t.Fatalf("run original: %v", err)
					}

					formattedResult, err := spec.Run(formattedProgram)
					if err != nil {
						t.Fatalf("run formatted: %v", err)
					}

					if !bytes.Equal(originalResult, formattedResult) {
						t.Fatalf("execution changed: original %s, formatted %s\n%s", originalResult, formattedResult, formatted)
					}
				})
			}
		})
	}
}

// A nested predicate may report a non-exact ambiguity when redundant grouping
// is removed. Check both the formatted text and the actual result.
func TestFormatterNestedPredicateRoundTrip(t *testing.T) {
	const input = "RETURN [true, false] ANY == (false == false)"
	const expected = "return [true, false] any == false == false"
	formatted := formatParenthesesStable(t, input)
	if formatted != expected {
		t.Fatalf("formatted output: %s, want %s", formatted, expected)
	}

	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		t.Run(optimizationNameForFormatter(level), func(t *testing.T) {
			for _, query := range []struct {
				name string
				text string
			}{
				{"original", input},
				{"formatted", formatted},
			} {
				t.Run(query.name, func(t *testing.T) {
					program, err := spec.Compile(query.text, level)
					if err != nil {
						t.Fatalf("compile query: %v", err)
					}

					result, err := spec.Run(program)
					if err != nil {
						t.Fatalf("run query: %v", err)
					}

					if !bytes.Equal(result, []byte("true")) {
						t.Fatalf("result: %s, want true", result)
					}
				})
			}
		})
	}
}
