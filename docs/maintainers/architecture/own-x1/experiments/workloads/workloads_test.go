package workloads

import (
	"context"
	"testing"
)

type level struct {
	prepare func(Workload) (*Runner, error)
	name    string
}

var levels = []level{
	{name: "engine", prepare: Engine},
	{name: "vm", prepare: VM},
}

// TestWorkloads runs every workload once per level and reports what it opened
// and closed. A workload that fails here cannot be benchmarked.
func TestWorkloads(t *testing.T) {
	for _, lvl := range levels {
		for _, w := range append(append(Free(), Tiny()...), Resourceful()...) {
			runner, err := lvl.prepare(w)
			if err != nil {
				t.Errorf("%s/%s: prepare: %v", lvl.name, w.Name, err)

				continue
			}

			if err := runner.Run(context.Background()); err != nil {
				t.Errorf("%s/%s: run: %v", lvl.name, w.Name, err)
			}

			opened := runner.Stats.Opened.Load()
			if opened != int64(w.Resources) {
				t.Errorf("%s/%s: opened %d resources, declared %d", lvl.name, w.Name, opened, w.Resources)
			}

			t.Logf("%-6s %-32s opened=%-5d leaked=%-5d extra-close=%d", lvl.name, w.Name,
				opened, runner.Stats.Leaked(), runner.Stats.Extra.Load())

			if err := runner.Close(); err != nil {
				t.Errorf("%s/%s: close: %v", lvl.name, w.Name, err)
			}
		}
	}
}

func BenchmarkFree(b *testing.B) {
	bench(b, Free())
}

func BenchmarkTiny(b *testing.B) {
	bench(b, Tiny())
}

func BenchmarkResources(b *testing.B) {
	bench(b, Resourceful())
}

func bench(b *testing.B, set []Workload) {
	ctx := context.Background()

	for _, lvl := range levels {
		for _, w := range set {
			b.Run(lvl.name+"/"+w.Name, func(b *testing.B) {
				runner, err := lvl.prepare(w)
				if err != nil {
					b.Fatal(err)
				}

				// One execution outside the timer warms caches and pools.
				if err := runner.Run(ctx); err != nil {
					b.Fatal(err)
				}

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					if err := runner.Run(ctx); err != nil {
						b.Fatal(err)
					}
				}

				b.StopTimer()

				if w.Resources > 0 {
					b.ReportMetric(float64(runner.Stats.Leaked())/float64(b.N+1), "leaked/op")
					b.ReportMetric(float64(runner.Stats.Extra.Load())/float64(b.N+1), "extra-close/op")
				}

				if err := runner.Close(); err != nil {
					b.Fatal(err)
				}
			})
		}
	}
}
