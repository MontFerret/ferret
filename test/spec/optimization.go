package spec

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
)

// AllOptimizationLevels returns a caller-owned selection in increasing order.
func AllOptimizationLevels() []compiler.OptimizationLevel {
	return []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full}
}

// RunOptimizationLevels validates the complete selection before making compilers.
func RunOptimizationLevels(t *testing.T, levels []compiler.OptimizationLevel, run func(*SourceCompiler)) {
	t.Helper()

	if len(levels) == 0 {
		t.Fatal("select at least one optimization level")
	}

	seen := make(map[compiler.OptimizationLevel]bool, len(levels))
	for _, level := range levels {
		switch level {
		case compiler.None, compiler.Basic, compiler.Full:
		default:
			t.Fatalf("unsupported optimization level %d", level)
		}

		if seen[level] {
			t.Fatalf("duplicate optimization level %s", level)
		}
		seen[level] = true
	}

	for _, level := range levels {
		c, err := compiler.New(compiler.WithOptimizationLevel(level))
		if err != nil {
			t.Fatalf("compiler construction for %s: %v", level, err)
		}
		run(&SourceCompiler{compiler: c, level: level})
	}
}

// NewDebugCompiler selects source-level debugger metadata and effective None.
func NewDebugCompiler(t *testing.T) *SourceCompiler {
	t.Helper()
	c, err := compiler.New(compiler.WithDebugInfo())
	if err != nil {
		t.Fatalf("debug compiler construction: %v", err)
	}

	profile := &SourceCompiler{compiler: c, level: compiler.None, debug: true}
	program, err := profile.Resolve(t, "debug configuration probe", NewExpressionInput("RETURN 0"))
	if err != nil {
		t.Fatalf("debug configuration probe compilation: %v", err)
	}
	if len(program.Metadata.DebugPoints) == 0 {
		t.Fatal("debug configuration probe returned no debug points")
	}

	return profile
}
