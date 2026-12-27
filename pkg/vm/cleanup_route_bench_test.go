package vm

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Use ordinary results so the cost of a run includes its own result storage.
func BenchmarkRunCleanupRoute(b *testing.B) {
	for _, tc := range []struct {
		name, query string
		want        runtime.Int
	}{
		{"Literal", "RETURN 42", 42},
		{"Parameter", "RETURN @value", 42},
		{"Conditional", "RETURN @flag ? 0 : @value", 42},
		{"Arithmetic", "RETURN @value + 1", 43},
		{"SkippedHost", "RETURN @flag ? PING() : @value", 42},
		{"Host", "RETURN PING()", 7},
	} {
		b.Run(tc.name, func(b *testing.B) {
			program := mustCompileAt(b, compiler.Full, tc.query)
			instance, err := New(program)
			if err != nil {
				b.Fatal(err)
			}
			defer instance.Close()

			env, err := NewEnvironment([]EnvironmentOption{
				WithParam("value", runtime.Int(42)),
				WithParam("flag", runtime.False),
				WithFunction("PING", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					return runtime.Int(7), nil
				}),
			})
			if err != nil {
				b.Fatal(err)
			}

			ctx := b.Context()
			b.ReportAllocs()

			for b.Loop() {
				result, err := instance.Run(ctx, env)
				if err != nil {
					b.Fatal(err)
				}

				got := result.Root()
				if err := result.Close(); err != nil {
					b.Fatal(err)
				}

				if got != tc.want {
					b.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}
