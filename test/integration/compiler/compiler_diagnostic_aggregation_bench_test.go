package compiler_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/source"
)

func BenchmarkParserDiagnosticAggregation(b *testing.B) {
	c := mustNewCompiler(b)

	for _, count := range []int{1, 10, 11, 64, 256} {
		var declarations strings.Builder
		for i := range count {
			fmt.Fprintf(&declarations, "LET x%d =\n", i)
		}

		b.Run(fmt.Sprintf("independent/%d", count), func(b *testing.B) {
			benchmarkCompileDiagnostics(b, c, source.NewAnonymous(declarations.String()+"RETURN 1"), true)
		})
	}

	for _, tc := range []struct {
		name, query string
		invalid     bool
	}{
		{"array/12", "RETURN [" + strings.Repeat("1+,", 12) + "]", true},
		{"array/128", "RETURN [" + strings.Repeat("1+,", 128) + "]", true},
		{"object/12", "RETURN {" + strings.Repeat("a:1+,", 12) + "}", true},
		{"object/128", "RETURN {" + strings.Repeat("a:1+,", 128) + "}", true},
		{"cascade", "LET a = ]\nRETURN FOR x IN [1] RETURN x", true},
		{"expression", "RETURN 1" + strings.Repeat(" + 1", 256) + " +", true},
		{"terminal-escape", "LET a = [" + strings.Repeat("1, ", 256) + "2]\nRETURN " + "`x\\", true},
		{"valid", "LET a = [" + strings.Repeat("1, ", 256) + "2]\nRETURN a", false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			benchmarkCompileDiagnostics(b, c, source.NewAnonymous(tc.query), tc.invalid)
		})
	}
}
