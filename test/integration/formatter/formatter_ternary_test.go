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
