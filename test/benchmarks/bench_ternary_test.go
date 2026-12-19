package benchmarks_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
)

// Compile-time cost of ternary declarations. A chained ternary goes through
// ANTLR full-context prediction for each additional branch, the same cost
// coalesce chains already pay, so the coalesce shape is the control. Each
// query declares 400 variables and returns the first.
func buildTernaryCompileQuery(expression string) string {
	var b strings.Builder

	for i := range 400 {
		fmt.Fprintf(&b, "LET v%d = %s\n", i, expression)
	}

	b.WriteString("RETURN v0")

	return b.String()
}

var (
	ternaryPlainCompileQuery    = buildTernaryCompileQuery("TRUE ? 1 : 2")
	ternaryChainedCompileQuery  = buildTernaryCompileQuery("TRUE ? 1 : FALSE ? 2 : 3")
	coalesceChainedCompileQuery = buildTernaryCompileQuery("NULL ?? NULL ?? 1")
)

func BenchmarkCompilerCompileTernaryPlain_None(b *testing.B) {
	benchmarkCompileQuery(b, ternaryPlainCompileQuery, compiler.None)
}

func BenchmarkCompilerCompileTernaryChained_None(b *testing.B) {
	benchmarkCompileQuery(b, ternaryChainedCompileQuery, compiler.None)
}

func BenchmarkCompilerCompileCoalesceChained_None(b *testing.B) {
	benchmarkCompileQuery(b, coalesceChainedCompileQuery, compiler.None)
}
