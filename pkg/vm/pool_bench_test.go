package vm

import "testing"

// BenchmarkPoolAcquireRelease measures the pool boundary itself: a reused
// idle VM, and a VM that is constructed and disposed of on every cycle
// because the pool retains none.
func BenchmarkPoolAcquireRelease(b *testing.B) {
	for _, bench := range []struct {
		name string
		idle int
	}{
		{name: "Reuse", idle: 1},
		{name: "Dispose", idle: 0},
	} {
		b.Run(bench.name, func(b *testing.B) {
			pool := NewPool(newPoolTestProgram(), bench.idle)
			b.Cleanup(func() { _ = pool.Close() })

			b.ReportAllocs()

			for b.Loop() {
				instance, err := pool.Acquire()
				if err != nil {
					b.Fatal(err)
				}

				pool.Release(instance)
			}
		})
	}
}
