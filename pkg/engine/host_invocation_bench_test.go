package engine

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func BenchmarkHostInvocationReplacementContext(b *testing.B) {
	key := struct{}{}
	replacement := context.WithValue(b.Context(), key, 42)
	engine, err := New(WithBeforeRunHook(func(context.Context) (context.Context, error) { return replacement, nil }), WithFunctionsRegistrar(func(ns runtime.Namespace) {
		ns.Function().A0().Add("READ_CONTEXT", func(ctx runtime.CallContext) (runtime.Value, error) {
			if ctx.Value(key) != 42 {
				b.Fatal("replacement value lost")
			}
			return runtime.Int(42), nil
		})
	}))
	if err != nil {
		b.Fatal(err)
	}
	defer engine.Close()
	plan, err := engine.Compile(b.Context(), source.NewAnonymous("RETURN READ_CONTEXT()"))
	if err != nil {
		b.Fatal(err)
	}
	defer plan.Close()
	session, err := plan.NewSession(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	defer session.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		output, e := collectSession(session, b.Context())
		if e != nil {
			b.Fatal(e)
		}
		if output == nil || string(output.Data) != "42" {
			b.Fatalf("output=%v", output)
		}
	}
}
