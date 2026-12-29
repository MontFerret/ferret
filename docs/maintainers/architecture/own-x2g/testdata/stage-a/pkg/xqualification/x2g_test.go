package xqualification

import (
	"context"
	"io"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// An ordinary host source that acquires nothing but keeps its private context.
type idleSource struct {
	r.Value
	saved context.Context
}

func (s *idleSource) Iterate(ctx context.Context) (r.Iterator, error) { s.saved = ctx; return s, nil }
func (s *idleSource) Next(context.Context) (r.Value, r.Value, error) {
	return r.None, r.None, io.EOF
}

// Authority retained from a resource-free run stays expired after the VM is
// reused, including while the next run acquires through its own root.
func TestEmptyRunAuthorityExpires(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Basic, compiler.Full} {
		var root context.Context
		src := &idleSource{Value: r.ZeroInt}
		w := new(witness)
		stale := func(current context.Context) {
			t.Helper()
			for _, old := range []context.Context{root, src.saved} {
				refused(t, old, sdk.ErrExpiredAuthority)
				if e := sdk.Transfer(old, sdk.NewGrant(w.close)); e != sdk.ErrExpiredAuthority {
					t.Fatal("stale transfer", e)
				}
			}
			probe := new(witness)
			if _, _, e := sdk.AcquireGrant(src.saved, sdk.Private, probe.open); e != sdk.ErrExpiredAuthority {
				t.Fatal("stale private acquisition", e)
			}
			if current != nil {
				// The old private lifetime cannot be revived by a live request
				// of another run: the two contexts name different roots.
				if _, e := sdk.AcquirePrivate(src.saved, current, probe.open); e != sdk.ErrInvalidGrant {
					t.Fatal("old private context joined the new run", e)
				}
			}
			probe.check(t, 0, 0)
		}
		m, env := program(t, level, "LET a = KEEPX() LET rows = (FOR x IN @src RETURN x) RETURN LENGTH(rows) + a", 1,
			vm.WithParam("src", src),
			vm.WithFunction("KEEPX", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
				root = ctx
				return r.Int(7), nil
			}))
		first, e := m.Run(t.Context(), env)
		ok(t, e)
		if first.Root() != r.Int(7) || root == nil || src.saved == nil || root == src.saved {
			t.Fatal(first.Root())
		}
		stale(nil)
		ok(t, first.Close())
		stale(nil)

		env2, e := vm.NewEnvironment([]vm.EnvironmentOption{
			vm.WithParam("src", &idleSource{Value: r.ZeroInt}),
			vm.WithFunction("KEEPX", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
				stale(ctx)
				_, err := sdk.Acquire(ctx, w.open)
				stale(ctx)
				return r.Int(9), err
			})})
		ok(t, e)
		second, e := m.Run(t.Context(), env2)
		ok(t, e)
		if second.Root() != r.Int(9) {
			t.Fatal(second.Root())
		}
		w.check(t, 1, 0)
		stale(nil)
		ok(t, m.Close())
		w.check(t, 1, 0)
		ok(t, second.Close())
		w.check(t, 1, 1)
		stale(nil)
	}
}
