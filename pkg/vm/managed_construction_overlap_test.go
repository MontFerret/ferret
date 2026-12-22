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
	for _, path := range []string{"managed", "refused", "plain", "native", "failed"} {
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
	if path == "refused" || path == "plain" || path == "native" {
		limit = 2
	}

	m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(limit), WithPanicPolicy(policy),
		WithCleanupReporter(func(err error) { t.Errorf("assigned error reported: %v", err) }))
	var streamOpens int
	var streamFull bool
	obs.onSubscribe = func() {
		streamOpens++
		streamFull = accountFull(t, m)
	}

	var src runtime.List = runtime.NewArrayWith(runtime.Int(1))
	declared := &overlapList{List: src}
	var opens int
	var fullAtOpen, native bool
	var opened runtime.List
	switch path {
	case "native":
		// Keep the original native-array fast path as a control.
	case "plain":
		src = declared
		declared.grant = runtime.PlainDestination(func(context.Context) (runtime.List, error) {
			opens++
			fullAtOpen = accountFull(t, m)
			trace.WriteString("N")
			opened = runtime.NewArray(1)

			return opened, nil
		})
	default:
		src = declared
		declared.grant = runtime.ManagedDestination(func(context.Context) (runtime.List, error) {
			opens++
			fullAtOpen = accountFull(t, m)
			trace.WriteString("N")
			dst := &hookedDestination{runtime.NewArray(1), func(context.Context) error { return work }}

			opened = &builtList{dst, func() error {
				trace.WriteString("D")

				return shared
			}}

			return opened, nil
		})
	}

	var denied slotProbe
	checks := 0
	full := func(ctx context.Context) {
		t.Helper()
		if err := denied.acquire(ctx); !errors.Is(err, sdk.ErrResourceLimit) {
			t.Fatalf("account was not full: %v", err)
		}

		checks++
	}
	starts := 0
	env := mustNewEnvironment(t, WithNamespace(stdlib.New()), WithParam("rows", rows), WithParam("obs", obs), WithParam("src", src),
		WithFunction("acceptx", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
			destination := args[0].(runtime.List)
			value, err := destination.At(ctx, 0)
			if err != nil || value != runtime.Int(1) || destination == src || (path != "native" && destination != opened) {
				t.Fatalf("destination=%v first=%v err=%v", destination, value, err)
			}

			_, native = destination.(*runtime.Array)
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
	out, err := m.Run(t.Context(), env)
	requireManaged(t, m.Close())

	var result runtime.Value
	switch path {
	case "failed":
		if out != nil || trace.String() != "+CNDS-C" || !slices.Equal(traversalCauses(err), []error{work, shared, subscription, shared}) {
			t.Fatalf("out=%v trace=%s causes=%v", out, trace.String(), traversalCauses(err))
		}
	case "refused":
		var diag *RuntimeError
		start := strings.Index(query, "reverse")
		if _, attributed, _ := runtime.InvalidArgumentDetails(err); attributed || !errors.As(err, &diag) ||
			len(diag.Spans) == 0 || diag.Spans[0].Span.Start != start || diag.Spans[0].Span.End != start+len("reverse") {
			t.Fatalf("refusal should target reverse: %v", err)
		}

		if out != nil || trace.String() != "+CS-C" || !errors.Is(err, sdk.ErrResourceLimit) {
			t.Fatalf("out=%v trace=%s error=%v", out, trace.String(), err)
		}
	default:
		requireManaged(t, err)
		result, err = MaterializeContext(t.Context(), out, func(ctx context.Context, root runtime.Value) (runtime.Value, error) {
			full(ctx)

			return root, nil
		})
		requireManaged(t, err)
		requireManaged(t, out.Close())
		want := "+CNPS-C+1+2-2-1D"
		switch path {
		case "plain":
			want = "+CNPS-C+1+2-2-1"
		case "native":
			want = "+CPS-C+1+2-2-1"
		}

		if result != runtime.Int(19) || trace.String() != want || denied.starts != 0 || checks != 2 {
			t.Fatalf("value=%v trace=%s starts=%d", result, trace.String(), denied.starts)
		}
	}

	if rows.starts != 1 || rows.grants != 1 || streamOpens != 1 || obs.stream.closeCount() != 1 || streamFull != (limit == 2) {
		t.Fatalf("cursor grants=%d opens=%d stream opens=%d closes=%d full=%t", rows.grants, rows.starts, streamOpens, obs.stream.closeCount(), streamFull)
	}

	route, duty := "unknown", "unknown"
	switch {
	case declared.declarations == 1 && opens == 1 && fullAtOpen && native && checks == 2:
		route, duty = "managed", "plain"
	case declared.declarations == 1 && opens == 1 && fullAtOpen && starts == 2:
		route, duty = "managed", "published"
	case declared.declarations == 1 && opens == 1 && fullAtOpen && strings.Contains(trace.String(), "ND"):
		route, duty = "managed", "rollback"
	case declared.declarations == 1 && opens == 0 && errors.Is(err, sdk.ErrResourceLimit):
		route, duty = "managed", "refused"
	case native && streamFull && checks == 2 && src != declared:
		route, duty = "managed", "plain"
	}

	t.Logf("OWN.X3 %s %s limit=%d full-at-subscribe=%t declared=%d factory-opens=%d full-at-open=%t native-array=%t full-checks=%d result=%v trace=%s",
		route, duty, limit, streamFull, declared.declarations, opens, fullAtOpen, native, checks, result, trace.String())
	if route != "managed" {
		t.Fatal("missing destination evidence")
	}
}
