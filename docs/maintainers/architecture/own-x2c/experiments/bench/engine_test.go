package bench

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/fixture"
)

// BenchmarkEngine runs compiled plans through the public engine path: a new
// session, the run, encoding and disposal. It puts the fixed cost of an
// execution context next to what an execution costs an embedder.
func BenchmarkEngine(b *testing.B) {
	queries := []struct{ name, query string }{
		{"return-constant", `RETURN 1`},
		{"native-128", `RETURN LENGTH(FLATTEN([(FOR x IN 1..128 RETURN PROBE(x))]))`},
	}

	for _, q := range queries {
		b.Run(q.name, func(b *testing.B) {
			w := fixture.NewWorld()

			eng, err := engine.New(engine.WithFunctionsRegistrar(func(ns runtime.Namespace) {
				w.Register(ns.Function())
			}))
			if err != nil {
				b.Fatal(err)
			}

			ctx := context.Background()

			plan, err := eng.Compile(ctx, source.NewAnonymous(q.query))
			if err != nil {
				b.Fatal(err)
			}

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				session, err := plan.NewSession(ctx)
				if err != nil {
					b.Fatal(err)
				}

				out, err := session.Run(ctx)
				if err != nil {
					b.Fatal(err)
				}

				if _, err := out.Collect(ctx); err != nil {
					b.Fatal(err)
				}

				if err := out.Close(); err != nil {
					b.Fatal(err)
				}

				if err := session.Close(); err != nil {
					b.Fatal(err)
				}
			}

			b.StopTimer()
			_ = plan.Close()
			_ = eng.Close()
		})
	}
}
