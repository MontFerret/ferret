package debugger

import "testing"

func BenchmarkEvaluateExpression(b *testing.B) {
	for _, tc := range []struct {
		name, expression string
		valid            bool
	}{
		{"value", "1", true},
		{"arithmetic", "(1 + 2) * 3", true},
		{"trailing", "1 +", false},
		{"syntax", "F(1,", false},
		{"escape", "`é😀\\", false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := evaluateExpression(b.Context(), tc.expression, evalScope{})
				if (err == nil) != tc.valid {
					b.Fatalf("%q: %v", tc.expression, err)
				}
			}
		})
	}
}
