package lab

import (
	"context"
	"fmt"
	"runtime"
	"testing"
	"weak"
)

type (
	payload [8 << 20]byte
	marker  struct{}
)

func TestRetention(t *testing.T) {
	for _, kind := range []string{"none", "full", "link", "scope", "grant", "open", "closed", "slice", "aliases", "scoped"} {
		start := liveBytes()
		kept, witness := retain(t, kind)
		delta := liveBytes() - start
		live := witness.Value() != nil
		runtime.KeepAlive(kept)
		want := kind == "full" || kind == "open" || kind == "aliases" || kind == "scoped"
		if live != want {
			t.Fatal(kind, delta, live)
		}

		switch x := kept.(type) {
		case context.Context:
			refused(t, x, ErrExpired)
			if x.Value(marker{}) == nil {
				t.Fatal("lost value")
			}
		case *link:
			if x.target.Load() != nil {
				t.Fatal("attached")
			}
		case *Result:
			must(t, x.Close())
		case []context.Context:
			if x[0] != nil {
				refused(t, x[0], ErrExpired)
			}
		}

		kept = nil
		dropped := liveBytes() - start
		if witness.Value() != nil {
			t.Fatal("pinned after drop", kind)
		}

		fmt.Printf("heap\t%s\t%d\t%t\t%d\n", kind, delta, live, dropped)
	}
}

func liveBytes() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return int64(m.HeapAlloc)
}

//go:noinline
func retain(t *testing.T, kind string) (any, weak.Pointer[payload]) {
	buf := new(payload)
	buf[0] = 1
	witness := weak.Make(buf)
	p := context.WithValue(context.Background(), marker{}, buf)
	var kept any
	out, err := Run(p, 1, nil, func(ctx context.Context) error {
		switch kind {
		case "none":
		case "full":
			kept = ctx
		case "link":
			kept = ctx.Value(key{})
		case "scope":
			return WithScope(ctx, func(child context.Context) error {
				kept = child.Value(key{})

				return nil
			})
		case "grant", "closed", "open":
			g := NewGrant(func() error { runtime.KeepAlive(buf); return nil })
			kept = g

			return Transfer(ctx, g)
		case "aliases", "scoped", "slice":
			saved := make([]context.Context, 32768)
			for i := range saved {
				switch kind {
				case "aliases":
					saved[i] = ctx
				case "scoped":
					must(t, WithScope(ctx, func(op context.Context) error { saved[i] = op; return nil }))
				}
			}

			kept = saved
		}

		return nil
	})
	must(t, err)
	if kind != "open" {
		must(t, out.Close())
	}

	if kind == "open" || kind == "closed" {
		kept = out
	}

	return kept, witness
}
