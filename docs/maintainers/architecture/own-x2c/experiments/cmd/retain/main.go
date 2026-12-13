// Command retain measures what expired authority keeps alive. Each mode runs
// in a fresh process: it builds N retained objects, forces two collections
// and reports the live-heap growth per object.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments/own"
)

type (
	res struct{}

	payloadKey struct{}

	payload struct {
		data []byte
	}
)

func (*res) Close() error { return nil }

func open(context.Context) (*res, error) { return &res{}, nil }

func heap() uint64 {
	runtime.GC()
	runtime.GC()

	var m runtime.MemStats

	runtime.ReadMemStats(&m)

	return m.HeapAlloc
}

func report(mode string, n int, before, after uint64) {
	delta := int64(after) - int64(before)

	fmt.Printf("mode=%s n=%d retained_bytes=%d per_item=%.1f\n", mode, n, delta, float64(delta)/float64(n))
}

func main() {
	mode := flag.String("mode", "", "what to retain")
	n := flag.Int("n", 32768, "number of retained objects")
	flag.Parse()

	bg := context.Background()

	switch *mode {
	case "execution-contexts":
		kept := make([]context.Context, *n)
		before := heap()

		for i := range kept {
			ctx, exec := own.Begin(bg)
			_, _ = own.Acquire(ctx, open)
			_ = exec.Abort()
			kept[i] = ctx
		}

		report(*mode, *n, before, heap())
		runtime.KeepAlive(kept)
	case "scope-contexts-b1":
		kept := make([]context.Context, *n)
		ctx, exec := own.Begin(bg)
		before := heap()

		for i := range kept {
			sctx, h := own.OpenScope(ctx)
			_, _ = own.Acquire(sctx, open)
			_ = h.End()
			kept[i] = sctx
		}

		_ = exec.Abort()
		report(*mode, *n, before, heap())
		runtime.KeepAlive(kept)
	case "capture-handles-b2":
		kept := make([]own.ScopeHandle, *n)
		ctx, exec := own.Begin(bg)
		before := heap()

		for i := range kept {
			bracket := own.Enter(ctx)
			_, _ = own.Acquire(ctx, open)
			h := bracket.Capture()
			_ = h.End()
			kept[i] = h
		}

		_ = exec.Abort()
		report(*mode, *n, before, heap())
		runtime.KeepAlive(kept)
	case "settled-grants":
		kept := make([]own.Grant, *n)
		ctx, exec := own.Begin(bg)
		before := heap()

		for i := range kept {
			_, g, _ := own.AcquireGrant(ctx, open)
			_ = g.Release()
			kept[i] = g
		}

		_ = exec.Abort()
		report(*mode, *n, before, heap())
		runtime.KeepAlive(kept)
	case "invocation-views-c1":
		kept := make([]context.Context, *n)
		ctx, exec := own.Begin(bg)
		before := heap()

		for i := range kept {
			ictx, inv := own.WithInvocation(ctx)
			inv.End()
			kept[i] = ictx
		}

		_ = exec.Abort()
		report(*mode, *n, before, heap())
		runtime.KeepAlive(kept)
	case "invocation-views-c2-one-per-chunk":
		// One retained view per arena chunk: the whole chunk stays.
		kept := make([]context.Context, *n)
		ctx, exec := own.Begin(bg)
		arena := own.NewArena(ctx)
		before := heap()

		for i := range kept {
			for j := 0; j < own.ArenaChunk; j++ {
				ictx, inv := arena.Next(ctx)
				inv.End()

				if j == 0 {
					kept[i] = ictx
				}
			}
		}

		arena = nil
		_ = exec.Abort()
		report(*mode, *n, before, heap())
		runtime.KeepAlive(kept)
	case "parent-8mib-context", "parent-8mib-grant", "parent-8mib-scope-handle-b1", "parent-8mib-capture-handle-b2":
		var kept any

		before := heap()

		func() {
			parent := context.WithValue(bg, payloadKey{}, &payload{data: make([]byte, 8<<20)})
			ctx, exec := own.Begin(parent)

			switch *mode {
			case "parent-8mib-context":
				_, _ = own.Acquire(ctx, open)
				kept = ctx
			case "parent-8mib-grant":
				_, g, _ := own.AcquireGrant(ctx, open)
				_ = g.Release()
				kept = g
			case "parent-8mib-scope-handle-b1":
				sctx, h := own.OpenScope(ctx)
				_, _ = own.Acquire(sctx, open)
				_ = h.End()
				kept = h
			default:
				bracket := own.Enter(ctx)
				_, _ = own.Acquire(ctx, open)
				h := bracket.Capture()
				_ = h.End()
				kept = h
			}

			_ = exec.Abort()
		}()

		report(*mode, 1, before, heap())
		runtime.KeepAlive(kept)
	case "live-ledger":
		// One long-lived duty among a million short-lived ones.
		ctx, exec := own.Begin(bg)
		_, _ = own.Acquire(ctx, open)
		before := heap()

		for i := 0; i < 1_000_000; i++ {
			_, g, _ := own.AcquireGrant(ctx, open)
			_ = g.Release()
		}

		after := heap()
		st := exec.Stats()

		fmt.Printf("mode=%s short_lived=1000000 retained_bytes=%d live_records=%d accepted=%d\n", *mode, int64(after)-int64(before), st.Live, st.Accepted)
		_ = exec.Abort()
	default:
		fmt.Fprintln(os.Stderr, "unknown mode")
		os.Exit(2)
	}
}
