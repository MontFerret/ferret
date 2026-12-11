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

type benchmarkBorrowedHostValue struct {
	runtime.Value
	closes int
}

func (v *benchmarkBorrowedHostValue) ResourceID() uint64 { return 1 }

func (v *benchmarkBorrowedHostValue) Close() error {
	v.closes++

	return nil
}

func BenchmarkCallContextBorrowedHostLoop(b *testing.B) {
	program := benchmarkCompileCancellationProgram(b, mustNewCompiler(b, compiler.WithOptimizationLevel(compiler.Full)),
		"FOR x IN 1..128 RETURN BORROW(@resource)")
	borrowed := &benchmarkBorrowedHostValue{Value: runtime.Int(42)}
	env, err := NewEnvironment([]EnvironmentOption{
		WithParam("resource", borrowed),
		WithFunction("BORROW", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
			return args[0].(*benchmarkBorrowedHostValue).Value, nil
		}),
	})
	if err != nil {
		b.Fatal(err)
	}

	benchmarkCancellationSafepoint(b, program, env, context.Background())
	if borrowed.closes != 0 {
		b.Fatalf("borrowed value closed %d times", borrowed.closes)
	}
}
