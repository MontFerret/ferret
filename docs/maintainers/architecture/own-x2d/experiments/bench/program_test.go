package bench

import (
	"context"
	"testing"
)

func run(b *testing.B, runner *Runner, err error) {
	b.Helper()

	if err != nil {
		b.Fatal(err)
	}

	defer runner.Close()

	ctx := context.Background()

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
}

// BenchmarkVM runs the ordinary workload families on the raw VM.
func BenchmarkVM(b *testing.B) {
	for _, w := range Ordinary() {
		b.Run(w.Name, func(b *testing.B) {
			runner, err := RawVM(w)
			run(b, runner, err)
		})
	}
}

// BenchmarkX1VM and BenchmarkX1Engine are the OWN.X1 resource-free set on
// both execution paths: the identical twenty.
func BenchmarkX1VM(b *testing.B) {
	for _, w := range X1Free() {
		b.Run(w.Name, func(b *testing.B) {
			runner, err := RawVM(w)
			run(b, runner, err)
		})
	}
}

func BenchmarkX1Engine(b *testing.B) {
	for _, w := range X1Free() {
		b.Run(w.Name, func(b *testing.B) {
			runner, err := Engine(w, false)
			run(b, runner, err)
		})
	}
}

func engineSet() []Workload {
	var set []Workload

	keep := map[string]bool{
		"const": true, "short-native-call": true, "short-host-traversal": true,
		"native-fixed1-128": true, "host-short-traversals-128": true, "count-host-128": true,
		"reverse-host-128": true,
	}

	for _, w := range Ordinary() {
		if keep[w.Name] {
			set = append(set, w)
		}
	}

	return set
}

// BenchmarkEngine runs the public engine path with a new session per
// execution, including encoding and result disposal.
func BenchmarkEngine(b *testing.B) {
	for _, w := range engineSet() {
		b.Run(w.Name, func(b *testing.B) {
			runner, err := Engine(w, false)
			run(b, runner, err)
		})
	}
}

// BenchmarkSession runs repeated short executions on one reused session.
func BenchmarkSession(b *testing.B) {
	for _, w := range engineSet() {
		b.Run(w.Name, func(b *testing.B) {
			runner, err := Engine(w, true)
			run(b, runner, err)
		})
	}
}
