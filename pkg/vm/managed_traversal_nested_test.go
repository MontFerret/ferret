package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
	"github.com/MontFerret/ferret/v2/pkg/stdlib/collections"
)

func TestManagedTraversalPrivateAuthority(t *testing.T) {
	for _, path := range []string{"host", "passive", "private", "wrapped", "includes", "includesDeclared"} {
		t.Run(path, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				checkPrivateAuthority(t, level, policy, path)
			})
		})
	}
}

func TestManagedTraversalNestedLoans(t *testing.T) {
	for _, name := range []string{"count", "collections::count"} {
		for _, path := range []string{"direct", "nested", "wrappedAtCapacity"} {
			for _, kind := range []string{"declared", "undeclared"} {
				t.Run(name+"/"+path+"/"+kind, func(t *testing.T) {
					traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
						checkNestedLoans(t, level, policy, name, path, kind)
					})
				})
			}
		}
	}
}

func checkPrivateAuthority(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, path string) {
	t.Helper()

	var callback, owner slotProbe
	deny := func(ctx context.Context) error {
		if err := callback.acquire(ctx); !errors.Is(err, sdk.ErrMissingAuthority) {
			t.Errorf("implicit acquisition = %v", err)
			return err
		}

		return nil
	}
	child := &nestedLoan{Value: runtime.String("child"), backing: []byte("live"), read: deny}
	outer := &nestedLoan{Value: runtime.String("outer"), read: deny}
	wantCloses, wantChildReads := 0, 0
	if path == "passive" {
		outer.read = nil
	}
	if path == "includes" || path == "includesDeclared" {
		// Membership owns an undeclared iterator. The count inside
		// its Next borrows the child, even with no declaration.
		outer.row = runtime.Int(10)
		wantChildReads = 1
		if path == "includes" {
			wantCloses = 1
		}
		outer.read = func(ctx context.Context) error {
			if err := deny(ctx); err != nil {
				return err
			}
			_, err := collections.Count(ctx, child)

			return err
		}
	}

	walk := func(ctx context.Context) error {
		if path == "wrapped" {
			ctx = context.WithoutCancel(ctx)
		}

		var src runtime.Value = &declaredNestedLoan{outer}
		if path == "includes" {
			src = outer
		}
		if outer.row != nil {
			found, err := collections.Includes(ctx, src, outer.row)
			if err != nil || found != runtime.True {
				t.Errorf("membership=%v err=%v", found, err)
			}
		} else if count, err := collections.Count(ctx, src); err != nil || count != runtime.ZeroInt {
			t.Errorf("count=%v err=%v", count, err)
		}

		return owner.acquire(ctx)
	}
	host := WithFunction("walkx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
		if path == "host" {
			return runtime.Int(7), walk(ctx)
		}

		return runtime.Int(7), sdk.WithPrivate(ctx, walk)
	})

	m := mustNewVM(t, mustCompileAt(t, level, "RETURN walkx()"), WithResourceLimit(1), WithPanicPolicy(policy),
		WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))
	out, err := m.Run(t.Context(), mustNewEnvironment(t, host))
	if err != nil || out == nil || out.Root() != runtime.Int(7) {
		t.Errorf("result=%v err=%v", out, err)
	}
	if path != "host" && owner.releases != 1 {
		t.Errorf("private releases before result close = %d", owner.releases)
	}
	if out != nil {
		requireManaged(t, out.Close())
	}
	requireManaged(t, m.Close())
	if callback != (slotProbe{}) || owner != (slotProbe{1, 1}) {
		t.Errorf("callback=%+v owner=%+v", callback, owner)
	}
	if outer.reads != 1 || outer.closes != wantCloses || child.reads != wantChildReads ||
		child.closes != 0 || string(child.backing) != "live" {
		t.Errorf("outer=%d/%d child=%d/%d data=%q", outer.reads, outer.closes, child.reads, child.closes, child.backing)
	}
}

func checkNestedLoans(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, name, path, kind string) {
	t.Helper()

	child := &nestedLoan{Value: runtime.String("child"), backing: []byte("live")}
	var loan runtime.Value = child
	if kind == "declared" {
		loan = &declaredNestedLoan{child}
	}

	var held slotProbe
	keep := WithFunction("keepx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
		return runtime.ZeroInt, held.acquire(ctx)
	})

	query := "RETURN " + name + "(@src)"
	if path == "wrappedAtCapacity" {
		query = "RETURN keepx() + " + name + "(@src)"
	}
	src := loan
	if path != "direct" {
		parent := &nestedLoan{Value: runtime.String("parent"), read: func(ctx context.Context) error {
			if path == "wrappedAtCapacity" {
				if held != (slotProbe{1, 0}) {
					t.Error("expected the only slot to be in use")
				}
				ctx = context.WithoutCancel(ctx)
			}
			count, err := collections.Count(ctx, loan)
			if count != runtime.ZeroInt {
				t.Errorf("inner count=%v", count)
			}

			return err
		}}
		src = &declaredNestedLoan{parent}
	}

	m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy),
		WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))
	out, err := m.Run(t.Context(), mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("src", src), keep))
	requireManaged(t, err)
	if out.Root() != runtime.ZeroInt {
		t.Errorf("count=%v", out.Root())
	}
	requireManaged(t, out.Close())
	requireManaged(t, m.Close())
	if child.reads != 1 || child.closes != 0 || string(child.backing) != "live" || held.releases != held.starts {
		t.Fatalf("reads=%d closes=%d data=%q held=%+v", child.reads, child.closes, child.backing, held)
	}
}
