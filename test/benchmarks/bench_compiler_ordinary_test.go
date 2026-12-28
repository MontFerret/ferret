//go:build compilercontrols

package benchmarks_test

import (
	"flag"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// BenchmarkCompilerOrdinary measures the cost of scaling changes on short
// queries with the default compiler. For Cold, run exactly one leaf in a fresh
// process with no tests, other benchmarks or repetitions.
func BenchmarkCompilerOrdinary(b *testing.B) {
	for _, query := range []struct{ name, text string }{
		{"Trivial", "RETURN 1"},
		{"Add", "RETURN @a + 1 + 2 + 3"},
		{"Call", "RETURN F(1, @a, 3, 4)"},
		{"Branch", "RETURN @a > 1 AND @a < 10 ? @a : 0"},
		{"Concat", buildConcatCompileQuery(false)},
		{"Capture", compilerUdfTransitiveCaptureQuery},
		{"Mixed", compilerMatchQueryMixQuery},
	} {
		for _, regime := range []string{"Cold", "Warm"} {
			b.Run(query.name+"/"+regime, func(b *testing.B) {
				if regime == "Cold" {
					if flag.Lookup("test.run").Value.String() != "^$" ||
						flag.Lookup("test.benchtime").Value.String() != "1x" ||
						ordinaryCompiled {
						b.Skip("select one cold case with -run='^$' -benchtime=1x in a fresh process")
					}
				}

				ordinaryCompiled = true
				c := mustNewCompiler(b)
				src := source.New("ordinary", query.text)
				compile := func() {
					p, err := c.Compile(b.Context(), src)
					if err != nil {
						b.Fatal(err)
					}

					if p.Metadata.OptimizationLevel != int(compiler.Full) {
						b.Fatal("expected the default Full optimization level")
					}
				}

				if regime == "Warm" {
					compile()
				}

				b.ReportAllocs()

				for b.Loop() {
					compile()
				}

				b.ReportMetric(float64(len(query.text)), "src-B")
			})
		}
	}
}

// A second leaf in this benchmark would reuse the prediction cache.
var ordinaryCompiled bool
