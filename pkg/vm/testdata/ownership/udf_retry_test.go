package vm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/test/spec/native"
)

// This caller-side catch needs main's #1206. Run the identical overlay on
// either input so a missing prerequisite cannot turn into a passing retry.
func TestManagedUDFRetry(t *testing.T) {
	const query = `FUNC scanx(src, row) => (FOR x IN src RETURN failx(row, x))
RETURN (FOR y IN @outer
    LET v = scanx(@inner, y) ON ERROR RETRY 1 OR RETURN 7
    RETURN checkx(y, v))`

	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		trace := &retryTrace{live: make(map[*retryCursor]bool)}
		outer := &retrySource{Value: runtime.String("O"), trace: trace}
		inner := &retrySource{Value: runtime.String("I"), trace: trace}
		var denied slotProbe
		var failures, checks, full int
		var depths []int
		m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(2), WithPanicPolicy(policy),
			WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))

		env := mustNewEnvironment(t, WithParam("outer", outer), WithParam("inner", inner),
			WithFunction("failx", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
				failures++
				depths = append(depths, m.state.frames.Len())
				if len(outer.opened) != 1 || len(inner.opened) != failures || len(trace.live) != 2 ||
					!trace.live[outer.opened[0]] || !trace.live[inner.opened[failures-1]] {
					t.Errorf("work outside original outer and current inner: %v", trace.events)
				}

				if err := denied.acquire(ctx); !errors.Is(err, sdk.ErrResourceLimit) {
					t.Errorf("two occupied slots, admission returned %v", err)
				} else {
					full++
				}

				work := fmt.Errorf("fail(%d,%d)", args[0].(runtime.Int), args[1].(runtime.Int))
				trace.events = append(trace.events, work.Error())

				return nil, work
			}),
			WithFunction("checkx", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
				checks++
				trace.events = append(trace.events, fmt.Sprintf("check(%d,%d)", args[0], args[1]))
				if m.state.frames.Len() != 0 || len(outer.opened) != 1 || len(trace.live) != 1 || !trace.live[outer.opened[0]] {
					t.Errorf("expected only the original outer cursor at fallback, trace=%v", trace.events)
				}

				return runtime.NewArrayWith(args[0], args[1]), nil
			}))
		out, err := m.Run(t.Context(), env)
		if err != nil || out == nil {
			t.Errorf("run=%v result=%v", err, out)
		}

		before := len(trace.events)
		matched := false
		if out != nil {
			rows, captureErr := native.Capture(t.Context(), out.Root())
			if captureErr == nil {
				captureErr = rows.Match(native.List{[]any{int64(10), int64(7)}, []any{int64(20), int64(7)}})
			}

			if captureErr != nil {
				t.Error(captureErr)
			} else {
				matched = true
			}

			if err := out.Close(); err != nil {
				t.Error(err)
			}
		}

		if err := m.Close(); err != nil {
			t.Error(err)
		}

		if before != len(trace.events) || trace.peak != 2 || len(trace.live) != 0 || denied.starts != 0 {
			t.Errorf("events before disposal=%d peak=%d live=%d denied starts=%d", before, trace.peak, len(trace.live), denied.starts)
		}

		want := strings.Fields(`grant:O +O1 O1:10
            grant:I +I1 I1:101 fail(10,101) -I1
            grant:I +I2 I2:102 fail(10,102) -I2 check(10,7)
            O1:20
            grant:I +I3 I3:103 fail(20,103) -I3
            grant:I +I4 I4:104 fail(20,104) -I4 check(20,7)
            O1:eof -O1`)
		route := "unknown"
		if trace.peak == 2 && full > 0 && denied.starts == 0 {
			route = "managed"
		}

		t.Logf("OWN.X3 %s private opens=%d/%d failures=%d checks=%d rows-match=%t peak=%d live=%d full=%d denied-starts=%d disposal=%d work-depths=%v events=%s",
			route, len(outer.opened), len(inner.opened), failures, checks, matched, trace.peak, len(trace.live), full, denied.starts, len(trace.events)-before, depths, strings.Join(trace.events, " "))
		if full != 4 || checks != 2 || !slices.Equal(depths, []int{1, 1, 1, 1}) || !slices.Equal(trace.events, want) {
			t.Errorf("full=%d events=%v want four denials and %v", full, trace.events, want)
		}
	})
}
