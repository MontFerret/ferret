package own

import (
	"context"
	"runtime"
	"testing"
	"weak"
)

type (
	payload struct {
		data []byte
	}

	bigRes struct {
		ballast *payload
	}

	payloadKey struct{}
)

func (*bigRes) Close() error { return nil }

func collected[T any](p weak.Pointer[T]) bool {
	for i := 0; i < 4; i++ {
		runtime.GC()
	}

	return p.Value() == nil
}

// CX11. What an expired authority keeps alive. A retained context keeps its
// Go parent, as every derived context does. Nothing else is reachable from
// it: not the account, not a released resource, not the result. A settled
// grant and an ended scope's handle retain nothing at all.
func TestCX11ExpiredAuthorityRetention(t *testing.T) {
	const size = 8 << 20

	build := func() (ctx, scopeCtx context.Context, g Grant, parent weak.Pointer[payload], resource weak.Pointer[payload], acct weak.Pointer[account], result weak.Pointer[Result]) {
		parentPayload := &payload{data: make([]byte, size)}
		resourcePayload := &payload{data: make([]byte, size)}
		base := context.WithValue(context.Background(), payloadKey{}, parentPayload)

		ctx, e := Begin(base)
		_, g, _ = AcquireGrant(ctx, func(context.Context) (*bigRes, error) {
			return &bigRes{ballast: resourcePayload}, nil
		})

		var h ScopeHandle

		scopeCtx, h = OpenScope(ctx)
		_, _ = Acquire(scopeCtx, func(context.Context) (*bigRes, error) {
			return &bigRes{ballast: resourcePayload}, nil
		})
		_ = h.End()

		acct = weak.Make(e.c.acct.Load())
		r, _ := e.Handoff()
		_ = r.Close()

		return ctx, scopeCtx, g, weak.Make(parentPayload), weak.Make(resourcePayload), acct, weak.Make(r)
	}

	t.Run("retained execution context", func(t *testing.T) {
		ctx, _, _, parent, resource, acct, result := build()

		if r, a, res := collected(resource), collected(acct), collected(result); !r || !a || !res {
			t.Fatalf("an expired execution context reaches the ledger state: collected resource=%v ledger=%v result=%v", r, a, res)
		}

		if collected(parent) {
			t.Fatal("expected the retained context to keep its Go parent")
		}

		runtime.KeepAlive(ctx)
	})

	t.Run("retained scope context", func(t *testing.T) {
		_, scopeCtx, _, parent, resource, acct, result := build()

		if r, a, res := collected(resource), collected(acct), collected(result); !r || !a || !res {
			t.Fatalf("an ended scope context reaches the ledger state: collected resource=%v ledger=%v result=%v", r, a, res)
		}

		if collected(parent) {
			t.Fatal("expected the retained scope context to keep its Go parent")
		}

		runtime.KeepAlive(scopeCtx)
	})

	t.Run("retained settled grant", func(t *testing.T) {
		_, _, g, parent, resource, acct, result := build()

		if !collected(parent) || !collected(resource) || !collected(acct) || !collected(result) {
			t.Fatal("a settled grant retains its parent, resource, ledger or result")
		}

		runtime.KeepAlive(g)
	})
}

func goroutines() int {
	return runtime.NumGoroutine()
}
