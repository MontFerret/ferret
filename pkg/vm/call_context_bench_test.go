package vm

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Measure repeated scalar host dispatch against a cancellable parent.
func BenchmarkCallContextHostLoop(b *testing.B) {
	program := benchmarkCompileCancellationProgram(b, mustNewCompiler(b, compiler.WithOptimizationLevel(compiler.Full)), "FOR x IN 1..128 RETURN ECHO(x)")
	env, err := NewEnvironment([]EnvironmentOption{WithFunction("ECHO", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
		return args[0], nil
	})})
	if err != nil {
		b.Fatal(err)
	}

	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()
	benchmarkCancellationSafepoint(b, program, env, ctx)
}
