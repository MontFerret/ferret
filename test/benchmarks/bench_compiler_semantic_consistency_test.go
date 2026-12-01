package benchmarks_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/source"
)

func BenchmarkCompilerSemanticConsistency(b *testing.B) {
	c := mustNewCompiler(b)

	for _, workload := range []struct {
		name  string
		query string
	}{
		{"ManyReachable", semanticConsistencyFunctions(true)},
		{"ManyUnused", semanticConsistencyFunctions(false)},
		{"UnusedInvalid", "FUNC f() { LET v = 1\n missing + v }\nRETURN 1"},
		{"MatchScalar", `RETURN MATCH 1 {1 => 10, 2 => 20, _ => 0}`},
		{"MatchNonScalar", `LET obj = @obj RETURN MATCH 1 {1 => 10, 2 => obj.value, _ => 0}`},
		{"MatchRepeatedMember", `LET obj = @obj RETURN MATCH @key {1 => obj.value, 2 => obj.value, _ => 0}`},
		{"MatchManyScalarArms", semanticConsistencyMatch()},
	} {
		src := source.New(workload.name, workload.query)
		b.Run(workload.name+"/Compile", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _ = c.Compile(b.Context(), src)
			}
		})
		b.Run(workload.name+"/Analyze", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, _ = c.Analyze(src)
			}
		})
	}
}

func semanticConsistencyMatch() string {
	const count = 128
	var query strings.Builder
	for i := range count {
		fmt.Fprintf(&query, "LET v%d = %d\n", i, i)
	}

	query.WriteString("RETURN MATCH 0 {0 => 7,")
	for i := 1; i < count; i++ {
		fmt.Fprintf(&query, "%d => 0,", i)
	}

	fmt.Fprintf(&query, "%d => v1, _ => 0}", count)
	return query.String()
}

func semanticConsistencyFunctions(reachable bool) string {
	const count = 32
	var query strings.Builder

	query.WriteString("LET base = 10\n")
	for i := range count {
		fmt.Fprintf(&query, "FUNC f%d(x) {\n FUNC child(y) => base + x + y\n RETURN child(1)\n}\n", i)
	}

	query.WriteString("RETURN [0")
	if reachable {
		for i := range count {
			fmt.Fprintf(&query, ", f%d(%d)", i, i)
		}
	}

	query.WriteString("]")
	return query.String()
}
