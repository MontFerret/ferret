package micro

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

var sizes = []int{1, 16, 256, 4096}

type registryKind struct {
	make func() Registry
	name string
}

func registries() []registryKind {
	return []registryKind{
		{name: "stack", make: func() Registry { return &Stack{} }},
		{name: "locked-stack", make: func() Registry { return &LockedStack{} }},
		{name: "identity-map", make: func() Registry { return &IdentityMap{} }},
	}
}

func handles(n int) []io.Closer {
	out := make([]io.Closer, n)
	for i := range out {
		out[i] = &Handle{ID: uint64(i)}
	}

	return out
}

// BenchmarkRegisterCloseAll registers n resources and closes them all, the
// life of one query execution.
func BenchmarkRegisterCloseAll(b *testing.B) {
	for _, kind := range registries() {
		for _, n := range sizes {
			b.Run(fmt.Sprintf("%s/n=%d", kind.name, n), func(b *testing.B) {
				closers := handles(n)
				reg := kind.make()

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					for _, closer := range closers {
						reg.Add(closer)
					}

					reg.CloseAll()
				}

				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/resource")
			})
		}
	}

	for _, n := range sizes {
		b.Run(fmt.Sprintf("handle-table/n=%d", n), func(b *testing.B) {
			closers := handles(n)

			var table Table

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				for _, closer := range closers {
					table.Open(closer)
				}

				table.CloseAll()
			}

			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/resource")
		})
	}
}

// BenchmarkAcquireRelease registers one resource and releases it at once,
// with live registrations underneath: the life of a loop-scoped resource.
func BenchmarkAcquireRelease(b *testing.B) {
	for _, kind := range registries() {
		for _, live := range []int{0, 256} {
			b.Run(fmt.Sprintf("%s/live=%d", kind.name, live), func(b *testing.B) {
				reg := kind.make()

				for _, closer := range handles(live) {
					reg.Add(closer)
				}

				h := &Handle{}

				b.ReportAllocs()
				b.ResetTimer()

				for i := 0; i < b.N; i++ {
					slot := reg.Add(h)
					reg.Release(slot, h)
				}
			})
		}
	}
}

// BenchmarkRegisterMove measures what value-flow tracking adds to every
// register move, with and without resources among the values.
func BenchmarkRegisterMove(b *testing.B) {
	const size = 256

	for _, share := range []int{0, 10} {
		reg := make([]any, size)

		for i := range reg {
			if share > 0 && i%share == 0 {
				// Enough references that the benchmark never closes one.
				reg[i] = &Handle{Refs: 1 << 30}
			} else {
				reg[i] = i
			}
		}

		b.Run(fmt.Sprintf("plain/resources=%d%%", share), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				CopyPlain(reg, i&(size-1), (i+7)&(size-1))
			}
		})

		b.Run(fmt.Sprintf("counted/resources=%d%%", share), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				CopyCounted(reg, i&(size-1), (i+7)&(size-1))
			}
		})
	}
}

var sink io.Closer

// BenchmarkUse measures the per-use check: a pointer plus a closed flag
// against a table lookup with a generation comparison.
func BenchmarkUse(b *testing.B) {
	b.Run("pointer-and-flag", func(b *testing.B) {
		h := &Handle{}

		for i := 0; i < b.N; i++ {
			if !h.Closed {
				sink = h
			}
		}
	})

	b.Run("handle-table", func(b *testing.B) {
		var table Table

		for _, closer := range handles(255) {
			table.Open(closer)
		}

		ref := table.Open(&Handle{})

		for i := 0; i < b.N; i++ {
			sink = table.Get(ref)
		}
	})
}

type (
	scopeKey struct{}
	otherKey struct{ n int }

	// direct answers the scope lookup itself, as an execution driver that
	// owns its context type can.
	direct struct {
		context.Context
		scope *Stack
	}
)

func (d *direct) Value(key any) any {
	if _, ok := key.(scopeKey); ok {
		return d.scope
	}

	return d.Context.Value(key)
}

var scopeSink *Stack

// BenchmarkContextLookup measures finding the execution scope from a host
// function's context: the value sits under depth unrelated wrappers.
func BenchmarkContextLookup(b *testing.B) {
	for _, depth := range []int{0, 5, 10} {
		b.Run(fmt.Sprintf("with-value/depth=%d", depth), func(b *testing.B) {
			ctx := context.WithValue(context.Background(), scopeKey{}, &Stack{})

			for i := 0; i < depth; i++ {
				ctx = context.WithValue(ctx, otherKey{n: i}, i)
			}

			for i := 0; i < b.N; i++ {
				scopeSink, _ = ctx.Value(scopeKey{}).(*Stack)
			}
		})
	}

	b.Run("driver-context", func(b *testing.B) {
		ctx := context.Background()

		for i := 0; i < 5; i++ {
			ctx = context.WithValue(ctx, otherKey{n: i}, i)
		}

		var top context.Context = &direct{Context: ctx, scope: &Stack{}}

		for i := 0; i < b.N; i++ {
			scopeSink, _ = top.Value(scopeKey{}).(*Stack)
		}
	})
}

type payload struct {
	buf [64]byte
}

// BenchmarkEndIdle measures ending an execution that registered nothing, then
// reopening the storage, for each way of doing it.
func BenchmarkEndIdle(b *testing.B) {
	kinds := []struct {
		end    func(*Idle) bool
		reopen func(*Idle)
		name   string
	}{
		{name: "unsynchronized", end: (*Idle).EndUnsynchronized, reopen: (*Idle).ReopenPlain},
		{name: "two-atomic-flags", end: (*Idle).EndTwoFlags, reopen: (*Idle).ReopenTwoFlags},
		{name: "compare-and-swap", end: (*Idle).EndCompareAndSwap, reopen: (*Idle).ReopenCompareAndSwap},
		{name: "mutex", end: (*Idle).EndLocked, reopen: (*Idle).ReopenPlain},
	}

	for _, kind := range kinds {
		b.Run(kind.name, func(b *testing.B) {
			var (
				idle  Idle
				ended int
			)

			for i := 0; i < b.N; i++ {
				if kind.end(&idle) {
					ended++
				}

				kind.reopen(&idle)
			}

			if ended != b.N {
				b.Fatalf("ended idle %d of %d times", ended, b.N)
			}
		})
	}
}

// BenchmarkAddCleanup measures attaching a garbage-collector cleanup to each
// resource object, against allocating the same object without one.
func BenchmarkAddCleanup(b *testing.B) {
	b.Run("allocate-only", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			sinkPayload = &payload{}
		}
	})

	b.Run("allocate-and-add-cleanup", func(b *testing.B) {
		var cleaned atomic.Int64

		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			p := &payload{}
			runtime.AddCleanup(p, func(n *atomic.Int64) { n.Add(1) }, &cleaned)
			sinkPayload = p
		}
	})
}

var sinkPayload *payload

// TestGCCleanupLatency reports when garbage-collector cleanups run for
// resources that became unreachable at a known moment.
func TestGCCleanupLatency(t *testing.T) {
	const n = 1000

	var cleaned atomic.Int64

	open := func() {
		for i := 0; i < n; i++ {
			p := &payload{}
			runtime.AddCleanup(p, func(c *atomic.Int64) { c.Add(1) }, &cleaned)
		}
	}

	waitFor := func(want int64, limit time.Duration) time.Duration {
		start := time.Now()
		for cleaned.Load() < want && time.Since(start) < limit {
			time.Sleep(50 * time.Microsecond)
		}

		return time.Since(start)
	}

	// Phase 1: an idle process. Nothing triggers a collection.
	open()
	time.Sleep(200 * time.Millisecond)
	t.Logf("#gc idle process, 200ms after the resources became unreachable: %d of %d released", cleaned.Load(), n)

	// Phase 2: one forced collection.
	start := time.Now()
	runtime.GC()
	gcTime := time.Since(start)
	tail := waitFor(n, 5*time.Second)
	t.Logf("#gc forced collection: GC took %s, all %d released %s after it returned (released=%d)", gcTime, n, tail, cleaned.Load())

	// Phase 3: a busy process. Collections happen when the heap doubles.
	cleaned.Store(0)
	open()

	var (
		ms     runtime.MemStats
		before runtime.MemStats
	)

	runtime.ReadMemStats(&before)

	start = time.Now()
	garbage := 0

	for cleaned.Load() < n && time.Since(start) < 5*time.Second {
		sinkBytes = make([]byte, 64<<10)
		garbage += 64 << 10
	}

	runtime.ReadMemStats(&ms)
	t.Logf("#gc allocating process: all %d released after %s, %d MiB of unrelated allocation and %d collections (released=%d)",
		n, time.Since(start).Round(time.Microsecond), garbage>>20, ms.NumGC-before.NumGC, cleaned.Load())
}

var sinkBytes []byte
