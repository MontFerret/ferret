package benchmarks_test

import (
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/test/internal/compilerscaling"
)

// BenchmarkCompilerScalingWarm measures the two #1089 workloads after one
// untimed compile per leaf. Cold starts and larger cases stay in test/integration/compiler.
func BenchmarkCompilerScalingWarm(b *testing.B) {
	for _, shape := range []struct {
		build func(int) string
		name  string
	}{
		{compilerscaling.LiteralAddition, "LiteralAddition"},
		{compilerscaling.SumArguments, "SumArguments"},
	} {
		for _, n := range []int{256, 500, 1000} {
			b.Run(fmt.Sprintf("%s/n=%d/Full", shape.name, n), func(b *testing.B) {
				text := shape.build(n)
				src := source.New("scaling", text)
				c := mustNewCompiler(b, compiler.WithOptimizationLevel(compiler.Full))

				program, err := c.Compile(b.Context(), src)
				if err != nil {
					b.Fatal(err)
				}

				if got := program.Metadata.OptimizationLevel; got != int(compiler.Full) {
					b.Fatalf("effective optimization level = %d, want Full", got)
				}

				b.ReportAllocs()

				for b.Loop() {
					if _, err := c.Compile(b.Context(), src); err != nil {
						b.Fatal(err)
					}
				}

				b.ReportMetric(float64(len(text)), "src-B")
			})
		}
	}
}
