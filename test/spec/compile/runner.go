package compile

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/test/spec"
)

func RunSpecsWith(t *testing.T, level compiler.OptimizationLevel, specs []spec.Spec) {
	t.Helper()

	RunSpecsLevels(t, specs, level)
}

func RunSpecs(t *testing.T, useCases []spec.Spec) {
	t.Helper()

	RunSpecsWith(t, compiler.None, useCases)
}

func RunSpecsLevels(t *testing.T, specs []spec.Spec, levels ...compiler.OptimizationLevel) {
	t.Helper()

	if len(specs) == 0 {
		t.Fatal("compile-only matrix requires at least one case")
	}

	if len(levels) == 0 {
		levels = []compiler.OptimizationLevel{compiler.None}
	}

	spec.RunOptimizationLevels(t, levels, func(c *spec.SourceCompiler) {
		runner := spec.Runner{Name: "Compiler/" + c.Level().String(), Source: c, CompileOnly: true}
		runner.Run(t, specs)
	})
}
