package vm

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/stdlib"
)

func TestManagedConstructionOverlap(t *testing.T) {
	for _, path := range []string{"managed", "refused", "plain", "failed"} {
		t.Run(path, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				checkConstructionOverlap(t, level, policy, path)
			})
		})
	}
}

func checkConstructionOverlap(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, path string) {
	t.Helper()

	const query = `LET events = (FOR row IN @rows LIMIT 1
        RETURN WAITFOR EVENT 'tick' IN @obs WHEN acceptx(reverse(@src)))
        RETURN events[0] + keepx() + keepx()`

	// The cursor and destination deliberately fail with the same error.
	var work, shared, subscription error
	if path == "failed" {
		work, shared, subscription = errors.New("append"), errors.New("release"), errors.New("unsubscribe")
	}

	var trace strings.Builder
	rows := &traversalSource{Value: runtime.String("C"), trace: &trace, onRelease: func(int) error { return shared }}
	obs := &traversalObservable{newStrictObservable(runtime.NewValueMessage(runtime.Int(5))), func() error {
		trace.WriteString("S")

		return subscription
	}}
	limit := 3
	if path == "refused" || path == "plain" {
		limit = 2
	}

	var src runtime.List = runtime.NewArrayWith(runtime.Int(1))
	if path != "plain" {
		src = &constructionList{src, runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
			trace.WriteString("N")
			dst := &hookedDestination{runtime.NewArray(1), func(context.Context) error { return work }}

			return &builtList{dst, func() error {
				trace.WriteString("D")

				return shared
			}}, nil
		})}
	}

	var denied slotProbe
	full := func(ctx context.Context) {
		t.Helper()
		if err := denied.acquire(ctx); !errors.Is(err, sdk.ErrResourceLimit) {
			t.Fatalf("account was not full: %v", err)
		}
	}
	starts := 0
	env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("rows", rows), WithParam("obs", obs), WithParam("src", src),
		WithFunction("acceptx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
			trace.WriteString("P")
			full(ctx)

			return runtime.True, nil
		}),
		WithFunction("keepx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
			return sdk.Acquire(ctx, func(context.Context) (runtime.Value, func() error, error) {
				starts++
				id := strconv.Itoa(starts)
				trace.WriteString("+" + id)

				return runtime.Int(7), func() error {
					trace.WriteString("-" + id)

					return nil
				}, nil
			})
		}))
	m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(limit), WithPanicPolicy(policy),
		WithCleanupReporter(func(err error) { t.Errorf("assigned error reported: %v", err) }))
	out, err := m.Run(t.Context(), env)
	requireManaged(t, m.Close())

	switch path {
	case "failed":
		if out != nil || trace.String() != "+CNDS-C" || !slices.Equal(traversalCauses(err), []error{work, shared, subscription, shared}) {
			t.Fatalf("out=%v trace=%s causes=%v", out, trace.String(), traversalCauses(err))
		}
	case "refused":
		if out != nil || trace.String() != "+CS-C" || !errors.Is(err, sdk.ErrResourceLimit) {
			t.Fatalf("out=%v trace=%s error=%v", out, trace.String(), err)
		}
	default:
		requireManaged(t, err)
		result, err := MaterializeContext(t.Context(), out, func(ctx context.Context, root runtime.Value) (runtime.Value, error) {
			full(ctx)

			return root, nil
		})
		requireManaged(t, err)
		requireManaged(t, out.Close())
		want := "+CNPS-C+1+2-2-1D"
		if path == "plain" {
			want = "+CPS-C+1+2-2-1"
		}

		if result != runtime.Int(19) || trace.String() != want || denied.starts != 0 {
			t.Fatalf("value=%v trace=%s starts=%d", result, trace.String(), denied.starts)
		}
	}
}
