package xqualification

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/lifetime"
	r "github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

func TestEmptyAuthorityReuse(t *testing.T) {
	var root, child context.Context
	var current witness
	m, env := program(t, compiler.Full, "RETURN REMEMBER()", 1, vm.WithFunction("REMEMBER", func(ctx context.Context, _ ...r.Value) (r.Value, error) {
		if root == nil {
			root = ctx
			// Deliberately leave the child idle. Expiry depends on the root.
			child, _ = lifetime.Open(ctx, false)
			return r.Int(1), nil
		}

		_, err := sdk.Acquire(ctx, current.open)
		refused(t, root, sdk.ErrExpiredAuthority)
		refused(t, child, sdk.ErrExpiredAuthority)
		return r.Int(2), err
	}))
	first, err := m.Run(t.Context(), env)
	ok(t, err)
	if first.Root() != r.Int(1) || child == root {
		t.Fatal("missing child")
	}
	ok(t, first.Close())
	refused(t, root, sdk.ErrExpiredAuthority)
	refused(t, child, sdk.ErrExpiredAuthority)
	second, err := m.Run(t.Context(), env)
	ok(t, err)
	if second.Root() != r.Int(2) {
		t.Fatal(second.Root())
	}
	current.check(t, 1, 0)
	ok(t, second.Close())
	ok(t, m.Close())
	current.check(t, 1, 1)
	refused(t, root, sdk.ErrExpiredAuthority)
	refused(t, child, sdk.ErrExpiredAuthority)
}

func TestDetachedPublication(t *testing.T) {
	for _, owner := range []string{"root", "result"} {
		t.Run(owner, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				started, resume := make(chan struct{}), make(chan struct{})
				fault := errors.New("publication release")
				var attempts atomic.Int32
				grant := sdk.NewGrant(func() error {
					if attempts.Add(1) == 1 {
						close(started)
					}
					<-resume
					return fault
				})
				ctx := context.Background()
				var dispose func() error
				if owner == "root" {
					root, end := sdk.Standalone(ctx, 1)
					ok(t, sdk.Transfer(root, grant))
					dispose = end
				} else {
					m, env := program(t, compiler.Full, "RETURN 1", 1)
					res, err := m.Run(ctx, env)
					ok(t, err)
					ok(t, vm.TransferToResult(ctx, res, grant))
					ok(t, m.Close())
					dispose = res.Close
				}
				first, later := make(chan error, 1), make(chan error, 1)
				go func() { first <- dispose() }()
				<-started
				go func() { later <- dispose() }()
				synctest.Wait()
				select {
				case <-first:
					t.Fatal("custodian returned during release")
				default:
				}
				// A later disposer may already have returned. Do not require a join.
				close(resume)
				want(t, <-first, fault)
				ok(t, <-later)
				ok(t, dispose())
				if attempts.Load() != 1 {
					t.Fatal(attempts.Load())
				}
			})
		})
	}
}
