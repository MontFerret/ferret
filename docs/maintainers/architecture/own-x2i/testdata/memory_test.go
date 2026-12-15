package measure

import (
	"runtime"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/x2fbench/corpus"
)

// TestMemory runs alone in an uninstrumented process. Reference and exercise
// both keep the warmed fixture and session reachable. The live snapshots
// sample boundaries, not a high-water mark inside VM.Run.
func TestMemory(t *testing.T) {
	if audit {
		t.Fatal("use uninstrumented binary")
	}

	for _, row := range corpus.Rows {
		if !corpus.Eligible(row, buildArm) {
			continue
		}

		switch row.Name {
		case "fixed", "native1000", "scan1000", "borrow1000", "project1000", "reverse1000", "lazy1000":
		default:
			continue
		}

		t.Run(row.Name, func(t *testing.T) {
			q := newQuery(row)
			defer q.close()
			q.execute()
			for _, repeat := range []int{0, 64} {
				start := snapshot()
				var sample runtime.MemStats
				var peak uint64
				for i := range 64 {
					if repeat != 0 {
						q.execute()
					}

					if i%8 == 7 {
						runtime.ReadMemStats(&sample)
						peak = max(peak, sample.HeapAlloc)
					}
				}

				end := snapshot()
				t.Logf("%s repeats=%d allocated=%d heapStart=%d maxSample=%d heapAfterGC=%d retainedDelta=%d", row.Name, repeat, sample.TotalAlloc-start.TotalAlloc, start.HeapAlloc, peak, end.HeapAlloc, int64(end.HeapAlloc)-int64(start.HeapAlloc))
			}

			base := snapshot()
			out, err := q.session.Run(q.ctx)
			check(err)
			held := snapshot()
			content, err := out.Collect(q.ctx)
			check(err)
			collected := snapshot()
			runtime.KeepAlive(content)
			check(out.Close())
			disposed := snapshot()
			runtime.KeepAlive(q)
			t.Logf("%s postGC warm=%d heldOutput=%d collected=%d disposed=%d", row.Name, base.HeapAlloc, held.HeapAlloc, collected.HeapAlloc, disposed.HeapAlloc)
		})
	}
}

func snapshot() runtime.MemStats {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return m
}
