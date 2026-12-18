package vm

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"testing"
	"unsafe"
)

// Opt-in measurement, not a machine-specific CI assertion. Each point uses
// the same live reference count while dynamic invocation demand increases.
func TestHostAttemptRetentionEvidence(t *testing.T) {
	if os.Getenv("FERRET_RETENTION_EVIDENCE") != "1" {
		t.Skip("dedicated post-GC memory experiment")
	}
	for _, count := range []int{65536, 262144, 1048576} {
		for _, mode := range []string{"none", "one", "fixed16", "sparse32", "all"} {
			t.Run(fmt.Sprintf("%s/%d", mode, count), func(t *testing.T) {
				var before, allocated, live, released runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&before)
				var held []*hostAttempt
				var route cleanupRoute
				route.resolve(context.Background(), nil)
				for i := range count {
					a := route.nextHostAttempt()
					a.finish()
					if mode == "all" || mode == "one" && i == 0 || mode == "fixed16" && i < 16 || mode == "sparse32" && i%32 == 0 {
						held = append(held, a)
					}
				}
				route.take()
				runtime.ReadMemStats(&allocated)
				runtime.GC()
				runtime.ReadMemStats(&live)
				t.Logf("holder_count=%d holder_capacity_bytes=%d", len(held), uintptr(cap(held))*unsafe.Sizeof((*hostAttempt)(nil)))
				runtime.KeepAlive(held)
				held = nil
				runtime.GC()
				runtime.ReadMemStats(&released)
				t.Logf("allocated=%d live_delta=%d released_delta=%d", allocated.TotalAlloc-before.TotalAlloc, int64(live.HeapAlloc)-int64(before.HeapAlloc), int64(released.HeapAlloc)-int64(before.HeapAlloc))
			})
		}
	}
}
