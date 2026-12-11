package vm

import (
	"context"
	"fmt"
	"testing"
	"unsafe"

	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
)

// Isolate invocation bookkeeping from FQL compilation and result allocation.
func BenchmarkHostAttemptStorage(b *testing.B) {
	for _, sites := range []int{1, 128} {
		for _, calls := range []int{0, 1, 2, 32, 33, 34, 64, 65, 66, 128, 1024, 65536} {
			b.Run(fmt.Sprintf("sites=%d/calls=%d", sites, calls), func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					var route cleanupRoute
					route.resolve(context.Background(), nil)
					for range calls {
						route.nextHostAttempt().finish()
					}
					route.take()
				}
			})
		}
	}
}

func BenchmarkHostAttemptLateLookup(b *testing.B) {
	var route cleanupRoute
	route.resolve(context.Background(), nil)
	a := route.nextHostAttempt()
	a.finish()
	cleanup.ScopeOf(a)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		cleanup.ScopeOf(a)
	}
}

func TestHostAttemptLayout(t *testing.T) {
	t.Logf("route=%d owned=%d attempt=%d host=%d scope=%d result=%d", unsafe.Sizeof(cleanupRoute{}), unsafe.Sizeof(ownedRoute{}), unsafe.Sizeof(hostAttempt{}), unsafe.Sizeof(hostCallContext{}), unsafe.Sizeof(cleanup.Scope{}), unsafe.Sizeof(Result{}))
}
