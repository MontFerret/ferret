package benchmarks_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// Both forms discard a local read and its empty debug point. Only the
// protected form records catch boundaries before discovering the empty range.
func BenchmarkCompilerDebugEmptyStatements(b *testing.B) {
	for _, workload := range []struct{ name, statement string }{
		{"Plain", "LET _ = a\n"},
		{"Protected", "LET _ = (a)?\n"},
	} {
		for _, count := range []int{1024, 4096, 16384, 32768} {
			b.Run(workload.name+"/"+strconv.Itoa(count), func(b *testing.B) {
				c := mustNewCompiler(b, compiler.WithDebugInfo())
				src := source.NewAnonymous("LET a = 1\n" + strings.Repeat(workload.statement, count) + "RETURN a")

				program, err := c.Compile(b.Context(), src)
				if err != nil {
					b.Fatal(err)
				}

				if got := len(program.Metadata.DebugPoints); got != 2 {
					b.Fatalf("debug points = %d, want only the declaration and return", got)
				}

				if got := len(program.CatchTable); got != 0 {
					b.Fatalf("catch regions = %d, want 0", got)
				}

				b.ReportAllocs()

				for b.Loop() {
					if _, err := c.Compile(b.Context(), src); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
