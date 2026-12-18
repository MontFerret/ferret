package benchmarks_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
)

func BenchmarkCompilerCollectScope(b *testing.B) {
	for _, workload := range []struct{ name, query string }{
		{"Loop", "RETURN FOR i IN @rows { LET x = i + 1 RETURN x }"},
		{"Grouped", "RETURN FOR i IN @rows { LET x = i + 1 COLLECT g = i % 2 AGGREGATE total = SUM(x) RETURN [g, total] }"},
		{"GroupedInto", "RETURN FOR i IN @rows { COLLECT g = i INTO groups = i + 100 RETURN [g, groups] }"},
		{"Nested", "RETURN FOR xs IN @rows { RETURN FOR i IN xs { COLLECT g = i RETURN g } }"},
		{"LoopEntry", `LET xs = [1, 2]
			RETURN WAITFOR VALUE (FOR x IN xs COLLECT AGGREGATE m = MAX(x) INTO g = x RETURN g)
				WHEN TICK() TIMEOUT 1s EVERY 0ms`},
	} {
		b.Run(workload.name, func(b *testing.B) { benchmarkCompileQuery(b, workload.query, compiler.Full) })
	}
}
