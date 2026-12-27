package compiler_test

import (
	"flag"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// compilerScalingCompiled records that this process has already compiled a
// scaling workload, after which no later sample is a first compilation.
var compilerScalingCompiled bool

// BenchmarkCompilerScalingCold measures the first compilation in a process,
// which includes building the parser's prediction cache. Select exactly one
// workload and run it with -test.run='^$' -test.benchtime=1x in a fresh
// process, with no other benchmark selected; a test or benchmark that compiled
// anything before it would have built part of that cache. The benchmark skips
// after a test or another scaling workload. It cannot see another benchmark
// of this package that ran first.
func BenchmarkCompilerScalingCold(b *testing.B) {
	forEachCompilerScalingCase(b, func(b *testing.B, c *compiler.Compiler, src source.Source, w compilerScalingWorkload, level compiler.OptimizationLevel) {
		if value := flag.Lookup("test.benchtime"); value == nil || value.Value.String() != "1x" {
			b.Skip("a cold sample needs -test.benchtime=1x")
		}

		if value := flag.Lookup("test.run"); value == nil || value.Value.String() != "^$" {
			b.Skip("a cold sample needs -test.run='^$', so that no test compiles first")
		}

		if compilerScalingCompiled {
			b.Skip("a cold sample needs a fresh process; select one workload")
		}

		compilerScalingCompiled = true

		var (
			program *bytecode.Program
			err     error
		)

		b.ReportAllocs()

		for b.Loop() {
			program, err = c.Compile(b.Context(), src)
		}

		checkCompilerScalingResult(b, w, level, program, err)
	})
}

// BenchmarkCompilerScalingWarm measures compilation after one untimed
// compilation of the same source. Use a fixed iteration count to compare
// revisions on the same amount of timed work, and select workloads: on a
// revision without the optimizations of issue #1089 the whole family takes
// longer than the default test timeout and up to 8.6 GB of memory.
func BenchmarkCompilerScalingWarm(b *testing.B) {
	forEachCompilerScalingCase(b, func(b *testing.B, c *compiler.Compiler, src source.Source, w compilerScalingWorkload, level compiler.OptimizationLevel) {
		compilerScalingCompiled = true

		program, err := c.Compile(b.Context(), src)
		checkCompilerScalingResult(b, w, level, program, err)

		b.ReportAllocs()

		for b.Loop() {
			if _, err := c.Compile(b.Context(), src); (err != nil) != w.invalid {
				b.Fatalf("unexpected compile result: %v", err)
			}
		}
	})
}

func forEachCompilerScalingCase(
	b *testing.B,
	run func(*testing.B, *compiler.Compiler, source.Source, compilerScalingWorkload, compiler.OptimizationLevel),
) {
	levels := []struct {
		name  string
		level compiler.OptimizationLevel
	}{
		{"None", compiler.None},
		{"Basic", compiler.Basic},
		{"Full", compiler.Full},
	}

	for _, w := range compilerScalingWorkloads() {
		for _, n := range compilerScalingSizesOf(w) {
			for _, level := range levels {
				b.Run(fmt.Sprintf("%s/n=%d/%s", w.name, n, level.name), func(b *testing.B) {
					text := w.build(n)
					c := mustNewCompiler(b, compiler.WithOptimizationLevel(level.level))

					run(b, c, source.New("scaling", text), w, level.level)
					b.ReportMetric(float64(len(text)), "src-B")
				})
			}
		}
	}
}

func checkCompilerScalingResult(
	b *testing.B,
	w compilerScalingWorkload,
	level compiler.OptimizationLevel,
	program *bytecode.Program,
	err error,
) {
	b.Helper()

	if w.invalid {
		if err == nil {
			b.Fatal("malformed workload compiled")
		}

		return
	}

	if err != nil {
		b.Fatalf("workload does not compile: %v", err)
	}

	if program.Metadata.OptimizationLevel != int(level) {
		b.Fatalf("effective optimization level = %d, want %v", program.Metadata.OptimizationLevel, level)
	}
}
