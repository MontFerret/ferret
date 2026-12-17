package formatter_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/test/spec"
)

func TestFormatterNestedTernaryLogicalOperands(t *testing.T) {
	// A nested false branch can expose a logical operator to the outer
	// expression. Check the round trip without requiring a particular spelling.
	for _, tc := range []struct {
		name, input, want string
	}{
		{"or condition", "RETURN false ? 1 : (true OR false ? 2 : 3)", "2"},
		{"and condition", "RETURN false ? 1 : (true AND false ? 2 : 3)", "3"},
		{"symbolic or condition", "RETURN false ? 1 : (true || false ? 2 : 3)", "2"},
		{"symbolic and condition", "RETURN false ? 1 : (true && false ? 2 : 3)", "3"},
		{"logical fallback", "RETURN false ? 1 : (false ? 2 : true && false)", "false"},
		// The nested branch is parenthesized itself. Its own parentheses are
		// redundant inside the nested ternary, so dropping them must not let the
		// enclosing parentheses go as well.
		{"parenthesized logical fallback", "RETURN false ? 1 : (false ? 2 : (true AND false))", "false"},
		{"parenthesized or condition", "RETURN false ? 1 : ((true OR false) ? 2 : 3)", "2"},
		{"parenthesized elvis fallback", "RETURN false ? : (1 ? : (2 OR false))", "1"},
		{"parenthesized fallback before statement", "LET v = false ? 1 : (false ? 2 : (true AND false)) RETURN v", "false"},
		{"parenthesized fallback in true branch", "RETURN true ? (false ? 2 : (true AND false)) : 1", "false"},
		// A branch rooted in a unary operator is loose too: NOT (...) and
		// !(...) only compile inside brackets, so the enclosing parentheses
		// must stay.
		{"unary fallback", "RETURN false ? 1 : (2 ? 3 : NOT (true OR false))", "3"},
		{"unary true branch", "RETURN false ? 1 : (2 ? NOT (true AND false) : 3)", "true"},
		{"unary condition", "RETURN false ? 1 : (NOT (true AND false) ? 2 : 3)", "2"},
		{"symbolic unary fallback", "RETURN false ? 1 : (2 ? 3 : !(true AND false))", "3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			formatted := formatSource(t, tc.input)

			spec.RunOptimizationLevels(t, spec.AllOptimizationLevels(), func(c *spec.SourceCompiler) {
				t.Run(c.Level().String(), func(t *testing.T) {
					for _, query := range []string{tc.input, formatted} {
						program, err := c.Resolve(t, t.Name(), spec.NewExpressionInput(query))
						if err != nil {
							t.Fatalf("compile %q: %v", query, err)
						}

						result, err := spec.Run(program)
						if err != nil || string(result) != tc.want {
							t.Fatalf("run %q: got %s, want %s, error %v", query, result, tc.want, err)
						}
					}
				})
			})

			t.Run("second format", func(t *testing.T) {
				if second := formatSource(t, formatted); second != formatted {
					t.Fatalf("second format changed output:\n%s\nfirst:\n%s", second, formatted)
				}
			})
		})
	}
}
