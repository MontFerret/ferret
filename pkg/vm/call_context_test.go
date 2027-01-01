package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type legacyManagedReturn struct {
	runtime.Value
	runtime.ManagedResource
}

func TestProductionCallContextKeepsLegacyOwnership(t *testing.T) {
	for _, mode := range []string{"normal", "debug"} {
		t.Run(mode, func(t *testing.T) {
			type marker struct{}
			outer, err := ownership.NewExecution(1)
			if err != nil {
				t.Fatal(err)
			}
			physical := 0
			handle := runtime.NewAcquisition(func() error { physical++; return nil })
			value := &legacyManagedReturn{runtime.String("resource"), handle}
			_, err = invocation.Invoke(context.WithValue(t.Context(), marker{}, mode), outer, func(issued runtime.CallContext) (runtime.Value, error) {
				calls := 0
				env, err := NewEnvironment([]EnvironmentOption{WithFunction("OPEN", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
					calls++
					if ctx.Value(marker{}) != mode || ctx.Done() != issued.Done() {
						t.Fatal("lost execution context")
					}
					if err := ctx.(runtime.CallContext).Adopt(handle); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("production admission = %v", err)
					}
					if _, err := invocation.Reserve(ctx); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("production reservation = %v", err)
					}
					factory := func() (*runtime.Acquisition, error) {
						t.Fatal("production callback started a managed factory")

						return nil, nil
					}
					if _, err := sdk.AcquireManaged(ctx, factory); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("production SDK acquisition = %v", err)
					}
					if _, err := sdk.AcquireHost(ctx, factory); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("production SDK host acquisition = %v", err)
					}

					// The production callback context is a declared standalone
					// boundary. A fresh traversal under it, or under a context
					// derived from it, owns itself although the VM runs inside
					// a managed invocation whose budget is full.
					for name, traversal := range map[string]context.Context{"callback context": ctx, "derived context": context.WithValue(ctx, marker{}, mode)} {
						fresh := &freshEOFSource{eofCursorSource: &eofCursorSource{}}
						cursor, err := runtime.OpenCursor(traversal, fresh)
						if err != nil {
							t.Fatalf("production traversal under the %s = %v", name, err)
						}
						if err := cursor.Publish(); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
							t.Fatalf("production traversal under the %s published: %v", name, err)
						}
						if err := cursor.Close(); err != nil || fresh.opens != 1 || fresh.cursor.closes != 1 {
							t.Fatalf("production traversal under the %s: close = %v, opens = %d, closes = %d", name, err, fresh.opens, fresh.cursor.closes)
						}
					}

					return value, nil
				})})
				if err != nil {
					t.Fatal(err)
				}
				program, err := mustNewCompiler(t, compiler.WithDebugInfo()).Compile(t.Context(), source.NewAnonymous("RETURN OPEN()"))
				if err != nil {
					t.Fatal(err)
				}
				instance := mustNewVM(t, program)
				held, err := invocation.Reserve(issued)
				if err != nil {
					t.Fatal(err)
				}
				var result *Result
				if mode == "normal" {
					result, err = instance.Run(issued, env)
				} else {
					debug, err := NewDebugExecution(instance, env)
					if err != nil {
						t.Fatal(err)
					}
					defer func() {
						if err := debug.Close(); err != nil {
							t.Error(err)
						}
					}()
					event, err := debug.Start(t.Context())
					if err != nil || event.Reason != DebugStopEntry {
						t.Fatalf("debug start = %v, %v", event, err)
					}
					event, err = debug.Resume(issued, DebugResumeContinue, nil, nil)
					if err != nil || event.Reason != DebugStopCompleted {
						t.Fatalf("debug resume = %v, %v", event, err)
					}
					result = event.Result
				}
				if err != nil || result.Root() != value || physical != 0 || calls != 1 {
					t.Fatalf("legacy result = %v, error = %v, releases = %d, calls = %d", result, err, physical, calls)
				}
				if err := held.Cancel(); err != nil {
					t.Fatal(err)
				}
				slot, err := invocation.Reserve(issued)
				if err != nil {
					t.Fatalf("production spent outer capacity: %v", err)
				}
				if err := slot.Cancel(); err != nil {
					t.Fatal(err)
				}
				if err := result.Close(); err != nil || physical != 1 {
					t.Fatalf("legacy close = %v, releases = %d", err, physical)
				}
				return runtime.None, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := outer.Drain(); err != nil || physical != 1 {
				t.Fatalf("outer drain = %v, releases = %d", err, physical)
			}
		})
	}
}

// The test host owns a separate scope. Only scalars and errors cross into the
// legacy VM. Actual FQL recovery and retry observe the previous attempt's grant.
func TestIsolatedAcquisitionSurvivesProtectedCall(t *testing.T) {
	for _, query := range []string{"RETURN STEP() ON ERROR RETURN STEP()", "RETURN STEP() ON ERROR RETRY 1"} {
		t.Run(query, func(t *testing.T) {
			owner, err := ownership.NewExecution(1)
			if err != nil {
				t.Fatal(err)
			}
			releases, calls := 0, 0
			h := runtime.NewAcquisition(func() error { releases++; return nil })
			var previous runtime.CallContext
			env, err := NewEnvironment([]EnvironmentOption{WithFunction("STEP", func(parent context.Context, _ ...runtime.Value) (runtime.Value, error) {
				return invocation.Invoke(parent, owner, func(active runtime.CallContext) (runtime.Value, error) {
					calls++
					if calls == 1 {
						if err := active.Adopt(h); err != nil {
							t.Fatal(err)
						}
						previous = active
						return runtime.None, errors.New("first attempt failed")
					}
					if err := previous.Adopt(nil); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
						t.Fatalf("recovery reused authority: %v", err)
					}
					if err := h.Close(); !errors.Is(err, runtime.ErrAcquisitionOwned) || releases != 0 {
						t.Fatalf("recovery lost acquisition: %v, releases %d", err, releases)
					}
					return runtime.True, active.Adopt(h)
				})
			})})
			if err != nil {
				t.Fatal(err)
			}
			program, err := mustNewCompiler(t).Compile(t.Context(), source.NewAnonymous(query))
			if err != nil {
				t.Fatal(err)
			}
			result, err := mustNewVM(t, program).Run(t.Context(), env)
			if err != nil || result.Root() != runtime.True || calls != 2 {
				t.Fatalf("protected call = %v, %v, attempts %d", result, err, calls)
			}
			if err := result.Close(); err != nil || releases != 0 {
				t.Fatalf("scalar result closed isolated handle: %d, %v", releases, err)
			}
			if err := owner.Drain(); err != nil || releases != 1 {
				t.Fatalf("isolated drain: %d, %v", releases, err)
			}
		})
	}
}
