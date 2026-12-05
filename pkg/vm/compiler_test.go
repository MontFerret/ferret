package vm

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func mustNewCompiler(t testing.TB, options ...compiler.Option) *compiler.Compiler {
	t.Helper()

	compilerInstance, err := compiler.New(options...)
	if err != nil {
		t.Fatalf("create compiler: %v", err)
	}

	return compilerInstance
}

// mustCompileAt compiles query at an explicit optimization level and checks
// that the program records that level.
func mustCompileAt(t testing.TB, level compiler.OptimizationLevel, query string) *bytecode.Program {
	t.Helper()

	program, err := mustNewCompiler(t, compiler.WithOptimizationLevel(level)).Compile(t.Context(), source.NewAnonymous(query))
	if err != nil {
		t.Fatalf("compile %q: %v", query, err)
	}

	if effective := compiler.OptimizationLevel(program.Metadata.OptimizationLevel); effective != level {
		t.Fatalf("compiled optimization level %s, requested %s", effective, level)
	}

	return program
}

var optimizationLevels = []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full}
