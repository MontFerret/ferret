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
)

// Caller recovery must assign each secondary close fault before the
// next attempt or fallback. TIMEOUT binds ON ERROR to the entire wait.
func TestManagedUDFWaitCleanup(t *testing.T) {
	for _, call := range []struct {
		name, prefix, expr string
		depth              int
	}{
		{"host", "", "failx()", 0},
		{"udf", "FUNC boom() => failx() ", "boom()", 1},
	} {
		for _, clause := range []string{"WHEN", "TRIGGER"} {
			t.Run(call.name+"/"+clause, func(t *testing.T) {
				query := call.prefix + "LET v = WAITFOR EVENT 'a' IN @src " + clause + " " + call.expr +
					" TIMEOUT 1s ON ERROR RETRY 1 DELAY 0s OR RETURN 7 RETURN checkx(v)"
				traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
					checkUDFWaitCleanup(t, level, policy, query, call.depth, clause == "WHEN")
				})
			})
		}
	}
}

func checkUDFWaitCleanup(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy, query string, depth int, predicate bool) {
	t.Helper()

	var events []string
	var reads []int32
	var faults []error
	src := &waitDeclaration{Value: runtime.String("wait"), resolve: func(context.Context) (runtime.StreamGrant, error) {
		events = append(events, "grant")

		return runtime.FreshStream(func(context.Context) (runtime.Stream, error) {
			fault := fmt.Errorf("S%d", len(faults)+1)
			faults = append(faults, fault)
			events = append(events, "+"+fault.Error())
			obs := newStrictObservable(runtime.NewValueMessage(runtime.Int(42)))

			return &traversalSubscription{obs.stream, func() error {
				reads = append(reads, obs.stream.reads.Load())
				events = append(events, "-"+fault.Error())

				return fault
			}}, nil
		}), nil
	}}
	m := mustNewVM(t, mustCompileAt(t, level, query), WithResourceLimit(1), WithPanicPolicy(policy), WithCleanupReporter(func(err error) {
		// Compare identity, including when the fault text is unchanged.
		events = append(events, fmt.Sprintf("!S%d", slices.Index(faults, err)+1))
	}))
	var denied slotProbe
	full := 0
	env := mustNewEnvironment(t, WithParam("src", src),
		WithFunction("failx", func(ctx context.Context, _ ...runtime.Value) (runtime.Value, error) {
			if got := m.state.frames.Len(); got != depth {
				t.Errorf("work frame depth=%d want=%d", got, depth)
			}

			if err := denied.acquire(ctx); errors.Is(err, sdk.ErrResourceLimit) {
				full++
			} else {
				t.Errorf("expected subscription to hold the slot, got %v", err)
			}

			events = append(events, fmt.Sprintf("work(%d)", m.state.frames.Len()))

			return nil, errors.New("work")
		}),
		WithFunction("checkx", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
			events = append(events, fmt.Sprintf("check(%d)", args[0]))

			return args[0], nil
		}))
	out, err := m.Run(t.Context(), env)
	if err != nil || out == nil || out.Root() != runtime.Int(7) {
		t.Errorf("expected fallback 7, got result=%v error=%v", out, err)
	}

	if out != nil {
		requireManaged(t, out.Close())
	}

	requireManaged(t, m.Close())

	route := "unknown"
	if full > 0 && denied.starts == 0 {
		route = "managed"
	}

	t.Logf("OWN.X3 %s private full=%d reads=%v events=%s", route, full, reads, strings.Join(events, " "))
	// TRIGGER precedes the first receive. WHEN runs on the queued event.
	var wantReads int32
	if predicate {
		wantReads = 1
	}

	if !slices.Equal(reads, []int32{wantReads, wantReads}) {
		t.Errorf("reads per subscription=%v want %d each", reads, wantReads)
	}

	want := strings.Fields(fmt.Sprintf("grant +S1 work(%d) -S1 !S1 grant +S2 work(%d) -S2 !S2 check(7)", depth, depth))
	if full != 2 || denied.starts != 0 || !slices.Equal(events, want) {
		t.Errorf("wait recovery events=%v want=%v", events, want)
	}
}
