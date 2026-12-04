package vm_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/exec"
)

func mustNewCompiler(t testing.TB, options ...compiler.Option) *compiler.Compiler {
	t.Helper()

	compilerInstance, err := compiler.New(options...)
	if err != nil {
		t.Fatalf("create compiler: %v", err)
	}

	return compilerInstance
}

func runSpecsAtAllLevels(t *testing.T, cases []spec.Spec, opts ...vm.EnvironmentOption) {
	t.Helper()

	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		exec.RunSpecsWith(t, "VM/"+level.String(), mustNewCompiler(t, compiler.WithOptimizationLevel(level)), cases, opts...)
	}
}
