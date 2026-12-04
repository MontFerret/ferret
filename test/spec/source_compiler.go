package spec

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
)

// SourceCompiler couples a requested configuration with its compiler and checks
// the effective configuration before a compiled program can supply evidence.
type SourceCompiler struct {
	compiler *compiler.Compiler
	level    compiler.OptimizationLevel
	debug    bool
}

// Level returns the optimization level requested for direct source.
func (c *SourceCompiler) Level() compiler.OptimizationLevel {
	return c.level
}

// Resolve compiles direct source and checks the program's effective configuration.
func (c *SourceCompiler) Resolve(t *testing.T, name string, input Input) (*bytecode.Program, error) {
	t.Helper()

	if input.Source.Build != nil {
		t.Fatalf("source compilation requires direct source input, got %s", input.Origin())
	}

	program, err := input.Resolve(t, name, c.compiler)
	if err != nil {
		return nil, err
	}

	effective := compiler.OptimizationLevel(program.Metadata.OptimizationLevel)
	if effective != c.level {
		t.Fatalf("requested optimization %s, effective optimization %s (%d)", c.level, effective, effective)
	}

	if !c.debug && len(program.Metadata.DebugPoints) > 0 {
		t.Fatal("effective debug configuration: expected ordinary source without debug points")
	}

	t.Logf("direct source, effective optimization %s, debug %t, source points %d", effective, c.debug, len(program.Metadata.DebugPoints))

	return program, nil
}
