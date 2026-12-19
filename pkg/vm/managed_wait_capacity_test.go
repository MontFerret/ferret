package vm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestManagedWaitSingleCapacity(t *testing.T) {
	const query = "LET event = WAITFOR EVENT 'a' IN srcx() WHEN checkx(.) RETURN event + keepx()"
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		type key struct{}
		ctx, cancel := context.WithTimeout(context.WithValue(t.Context(), key{}, 17), 5*time.Second)
		defer cancel()
		deadline, _ := ctx.Deadline()
		var blocked, kept slotProbe
		var saved context.Context
		var checks, grants, releases int
		full := func(ctx context.Context) {
			checks++
			if err := blocked.acquire(ctx); !errors.Is(err, sdk.ErrResourceLimit) {
				t.Errorf("expected full account, got %v", err)
			}
		}
		isolated := func(ctx context.Context) {
			d, ok := ctx.Deadline()
			if !ok || !d.Equal(deadline) || ctx.Value(key{}) != 17 || !errors.Is(blocked.acquire(ctx), sdk.ErrMissingAuthority) {
				t.Error("lost request state or leaked admission authority")
			}
		}
		src := &waitDeclaration{runtime.String("a"), func(ctx context.Context) (runtime.StreamGrant, error) {
			grants++
			isolated(ctx)

			return runtime.FreshStream(func(ctx context.Context) (runtime.Stream, error) {
				isolated(ctx)
				full(saved)
				messages := make(chan runtime.Message, 1)
				messages <- runtime.NewValueMessage(runtime.Int(5))

				return &waitCanonical{runtime.NewAcquisition(func() error {
					full(saved)
					releases++

					return nil
				}), messages}, nil
			}), nil
		}}
		env := mustNewEnvironment(t,
			WithFunction("srcx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				saved = ctx

				return src, nil
			}),
			WithFunction("checkx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				full(ctx)

				return runtime.True, nil
			}),
			WithFunction("keepx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				return runtime.Int(7), kept.acquire(ctx)
			}))
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy))
		out, err := m.Run(ctx, env)
		requireManaged(t, err)
		requireManaged(t, m.Close())
		if out.Root() != runtime.Int(12) || grants != 1 || checks != 3 || releases != 1 || blocked.starts != 0 || kept.starts != 1 || kept.releases != 0 {
			t.Fatalf("result=%v grants=%d checks=%d releases=%d blocked=%v kept=%v", out.Root(), grants, checks, releases, blocked, kept)
		}

		requireManaged(t, out.Close())
		if kept.releases != 1 {
			t.Fatalf("result releases=%d", kept.releases)
		}
	})
}

// The second arm can only match after the first one releases its slot.
// Its predicate publishes through that slot while arm two remains live.
func TestManagedWaitAllRetiresMatchedArm(t *testing.T) {
	const query = "LET v = WAITFOR EVENT ALL { 'a' IN @a 'b' IN @b WHEN keepx(.) } TRIGGER (armx()) RETURN v[0]*10 + v[1]"
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		var saved context.Context
		var blocked, kept slotProbe
		b := newOpenStrictObservable(nil)
		b.stream.events = make(chan runtime.Message, 1)
		a := &traversalObservable{newStrictObservable(runtime.NewValueMessage(runtime.Int(3))), func() error {
			if !errors.Is(blocked.acquire(saved), sdk.ErrResourceLimit) {
				t.Error("slot refunded before release returned")
			}

			b.stream.events <- runtime.NewValueMessage(runtime.Int(4))

			return nil
		}}
		env := mustNewEnvironment(t, WithParam("a", a), WithParam("b", b),
			WithFunction("armx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				saved = ctx

				return runtime.True, nil
			}),
			WithFunction("keepx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
				if a.stream.closeCount() != 1 || b.stream.closeCount() != 0 {
					t.Errorf("closes during second predicate=%d/%d", a.stream.closeCount(), b.stream.closeCount())
				}

				return runtime.True, kept.acquire(ctx)
			}))
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy))
		out, payload, err := runWithin(t, t.Context(), m, env)
		requireManaged(t, err)
		requireManaged(t, m.Close())
		if payload != nil || out == nil || out.Root() != runtime.Int(34) || b.stream.closeCount() != 1 || blocked.starts != 0 || kept.starts != 1 || kept.releases != 0 {
			t.Fatalf("out=%v panic=%v closes=%d blocked=%v kept=%v", out, payload, b.stream.closeCount(), blocked, kept)
		}

		requireManaged(t, out.Close())
		if kept.releases != 1 {
			t.Fatalf("result releases=%d", kept.releases)
		}
	})
}
