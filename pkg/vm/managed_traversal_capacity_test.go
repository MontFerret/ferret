package vm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

// The producer gives the cursor and the optional row lease independent
// entitlements to one page. Only its final release invalidates the bytes.
func TestManagedTraversalCapacity(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		lease bool
	}{
		{"reuse", 1, false},
		{"refused lease", 1, true},
		{"published lease", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				const query = "LET rows = (FOR x, k IN @src LIMIT 1 RETURN rowx(x, k)) RETURN [rows, keepx()]"
				var trace strings.Builder
				src := &traversalSource{Value: runtime.String("A"), trace: &trace}
				m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(tc.limit), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { t.Errorf("unexpected report: %v", err) }))
				var saved context.Context
				page, refs, frees := []byte("row"), 1, 0
				drop := func() error {
					refs--
					if refs == 0 {
						frees++
						clear(page)
					}

					return nil
				}
				probe := func(ctx context.Context) {
					t.Helper()
					_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
						t.Error("started factory without capacity")

						return 0, nil, errors.New("unexpected open")
					})
					if !errors.Is(err, sdk.ErrResourceLimit) {
						t.Errorf("wanted full account, got %v", err)
					}
				}
				src.onRelease = func(int) error {
					if !tc.lease || tc.limit == 2 {
						probe(saved)
					}

					return drop()
				}
				row := WithFunction("rowx", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
					saved = ctx
					if args[0] != runtime.Int(10) || args[1] != runtime.Int(0) || trace.String() != "+A" {
						t.Fatalf("unexpected row or key %v at %s", args, trace.String())
					}
					trace.WriteString("R")
					if !tc.lease {
						probe(ctx)

						return args[0], nil
					}

					return sdk.Acquire(ctx, func(context.Context) (*sdk.HostValue[*[]byte], func() error, error) {
						refs++
						trace.WriteString("L")

						return sdk.NewHostValue(&page), drop, nil
					})
				})
				keep := WithFunction("keepx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
					return sdk.Acquire(ctx, func(context.Context) (runtime.Int, func() error, error) {
						trace.WriteString("K")

						return 7, func() error {
							trace.WriteString("k")

							return nil
						}, nil
					})
				})
				out, err := m.Run(t.Context(), mustNewEnvironment(t, WithParam("src", src), row, keep))
				if tc.lease && tc.limit == 1 {
					requireManaged(t, m.Close())
					if out != nil || !errors.Is(err, sdk.ErrResourceLimit) || trace.String() != "+AR-A" || refs != 0 || frees != 1 {
						t.Fatalf("refused row=%v err=%v trace=%s refs=%d frees=%d", out, err, trace.String(), refs, frees)
					}

					return
				}

				requireManaged(t, err)
				want := "+AR-AK"
				if tc.lease {
					want = "+ARL-AK"
					again, err := m.Run(t.Context(), mustNewEnvironment(t, WithParam("src", runtime.NewArray(0)), row,
						WithFunction("keepx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
							return runtime.Int(0), nil
						})))
					requireManaged(t, err)
					requireManaged(t, again.Close())
				}

				requireManaged(t, m.Close())
				if trace.String() != want || src.grants != 1 {
					t.Fatalf("grants=%d trace=%s", src.grants, trace.String())
				}

				_, err = MaterializeContext(t.Context(), out, func(ctx context.Context, root runtime.Value) (int, error) {
					result := root.(runtime.List)
					kept, err := result.At(ctx, 1)
					requireManaged(t, err)
					rows, err := result.At(ctx, 0)
					requireManaged(t, err)
					v, err := rows.(runtime.List).At(ctx, 0)
					requireManaged(t, err)
					if kept != runtime.Int(7) {
						t.Fatalf("publication=%v", kept)
					}
					if tc.lease {
						if v.(*sdk.HostValue[*[]byte]).Target() != &page || string(page) != "row" || frees != 0 || refs != 1 {
							t.Fatal("lost row backing before disposal")
						}
					} else if v != runtime.Int(10) || frees != 1 {
						t.Fatalf("borrowed row=%v frees=%d", v, frees)
					}

					probe(ctx)

					return 0, nil
				})
				requireManaged(t, err)
				requireManaged(t, out.Close())
				requireManaged(t, out.Close())
				if trace.String() != want+"k" || refs != 0 || frees != 1 || string(page) == "row" {
					t.Fatalf("disposal=%s refs=%d frees=%d", trace.String(), refs, frees)
				}
			})
		})
	}
}
