package ownx1_test

import (
	"fmt"
	"runtime"
	"testing"
)

func TestGraphRetention(t *testing.T) {
	for _, size := range []int{0, 16 << 10} {
		for _, mode := range []string{"R", "P", "G"} {
			before := graphHeap()
			provider, result := graphRun(mode, 1024, 16, size)
			held := graphHeap()
			open := provider.open

			if result.read() != 1024 {
				t.Fatal("dead survivor", mode)
			}

			result.close()
			closed := graphHeap()
			runtime.KeepAlive(&result)
			runtime.KeepAlive(provider)

			if !provider.stopped || provider.releases != 1024 {
				t.Fatal("incomplete cleanup", mode)
			}

			t.Logf("mode=%s payload=%d open=%d baseline_B=%d held_delta_B=%d closed_delta_B=%d",
				mode, size, open, before, held-before, closed-before)
		}
	}
}

func BenchmarkGraph(b *testing.B) {
	for _, workload := range []struct{ leases, nodes int }{
		{0, 10000}, {1, 10000}, {1, 16}, {1024, 16},
	} {
		for _, mode := range []string{"R", "P", "G"} {
			name := fmt.Sprintf("leases=%d/nodes=%d/%s", workload.leases, workload.nodes, mode)
			b.Run(name, func(b *testing.B) {
				b.ReportAllocs()

				for i := 0; i < b.N; i++ {
					provider, result := graphRun(mode, workload.leases, workload.nodes, 0)
					value := result.read()
					result.close()

					if value != workload.leases || provider.releases != workload.leases || !provider.stopped {
						b.Fatal("invalid handoff")
					}
				}
			})
		}
	}
}

func graphRun(mode string, count, depth, size int) (*graphProvider, graphResult) {
	provider := &graphProvider{}
	batch := make([]*graphLease, count)

	for i := range batch {
		batch[i] = provider.acquire(size)
	}

	nodes := make([]graphNode, depth)
	edges := make([]int, depth-1)

	for i := range edges {
		edges[i] = i + 1
		nodes[i].edges = edges[i : i+1]
	}

	if count > 0 {
		last := batch[count-1]
		nodes[depth-1].view = last

		if mode == "P" {
			return provider, provider.handoff(mode, batch, nodes, last)
		}
	}

	return provider, provider.handoff(mode, batch, nodes)
}

func graphHeap() int64 {
	runtime.GC()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return int64(m.HeapAlloc)
}
