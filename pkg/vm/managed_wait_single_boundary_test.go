package vm

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// Check the reader while the VM is still running. Cleanup at the end of Run
// alone would leave a stale receiver during fallback or the next wait.
func TestManagedWaitSingleReaderBoundaries(t *testing.T) {
	const wait = "RETURN WAITFOR EVENT 'a' IN @a"

	for _, tc := range []struct {
		want   runtime.Value
		name   string
		suffix string
	}{
		{runtime.Int(9), "before read", " TRIGGER (failx()) ON ERROR RETURN checkx()"},
		{runtime.Int(9), "error handler", " ON ERROR RETURN checkx()"},
		{runtime.Int(9), "filtered timeout", " WHEN . == 5 TIMEOUT 10ms ON TIMEOUT RETURN checkx()"},
		{runtime.Int(5), "nested catch", " TRIGGER (WAITFOR EVENT 'b' IN @b ON ERROR RETURN checkx())"},
		{nil, "predicate panic", " WHEN crashx(.)"},
		{nil, "deadline", " TIMEOUT 1m ON ERROR RETURN 9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				program := mustCompileAt(t, level, wait+tc.suffix)
				synctest.Test(t, func(t *testing.T) {
					m := mustNewVM(t, program, WithPanicPolicy(policy), WithResourceLimit(1),
						WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))
					checkSingleReaderBoundary(t, m, policy, tc.name, tc.want)
				})
			})
		})
	}
}

func checkSingleReaderBoundary(t *testing.T, m *VM, policy PanicPolicy, path string, want runtime.Value) {
	t.Helper()

	work := errors.New("reader boundary")
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := parent
	if path == "deadline" {
		timed, stop := context.WithTimeoutCause(parent, 20*time.Millisecond, work)
		defer stop()
		ctx = timed
	}

	var outer, inner context.Context
	a := newOpenStrictObservable(func(c context.Context) {
		outer = c
		if path == "nested catch" && (inner == nil || inner.Err() != context.Canceled) {
			t.Error("inner reader still live when outer read began")
		}
	})
	b := newStrictObservable(runtime.NewErrorMessage(work))
	b.stream.onRead = func(c context.Context) { inner = c }

	a.stream.events = make(chan runtime.Message, 1)
	switch path {
	case "deadline":
		// Keep the stream silent through the caller's deadline.
	case "error handler":
		a.stream.events <- runtime.NewErrorMessage(work)
	case "filtered timeout":
		a.stream.events <- runtime.NewValueMessage(runtime.Int(4))
	default:
		a.stream.events <- runtime.NewValueMessage(runtime.Int(5))
	}

	checks := 0
	env := mustNewEnvironment(t, WithParam("a", &waitLoan{a}), WithParam("b", &waitLoan{b}),
		WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			return nil, work
		}),
		WithFunction("crashx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			if outer == nil || outer.Err() != nil {
				t.Error("no live reader during predicate")
			}

			panic(work)
		}),
		WithFunction("checkx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			checks++
			switch path {
			case "before read":
				if outer != nil {
					t.Error("failed trigger started a read")
				}
			case "nested catch":
				if inner == nil || inner.Err() != context.Canceled || outer != nil {
					t.Error("inner recovery crossed the outer read boundary")
				}
			default:
				if outer == nil || outer.Err() != context.Canceled {
					t.Error("reader still live during fallback")
				}
			}

			return runtime.Int(9), nil
		}))

	out, payload, err := runWithin(t, ctx, m, env)
	if parent.Err() != nil || (outer != nil && outer.Err() == nil) || (inner != nil && inner.Err() == nil) {
		t.Errorf("after Run: parent=%v outer=%v inner=%v", parent.Err(), outer, inner)
	}

	switch {
	case path == "deadline":
		if out != nil || payload != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, work) ||
			outer == nil || context.Cause(outer) != work {
			t.Errorf("deadline: out=%v panic=%v err=%v read=%v", out, payload, err, outer)
		}
	case path == "predicate panic" && policy == PanicPropagate:
		if out != nil || payload != work || err != nil {
			t.Errorf("propagated panic: out=%v panic=%v err=%v", out, payload, err)
		}
	case path == "predicate panic":
		if out != nil || payload != nil || !errors.Is(err, work) {
			t.Errorf("recovered panic: out=%v panic=%v err=%v", out, payload, err)
		}
	default:
		if checks != 1 || payload != nil || err != nil || out == nil || out.Root() != want {
			t.Errorf("checks=%d out=%v panic=%v err=%v, want %v", checks, out, payload, err, want)
		}
	}

	if out != nil {
		requireManaged(t, out.Close())
	}

	requireManaged(t, m.Close())
	wantOuter, wantInner := int32(1), int32(0)
	switch path {
	case "before read":
		wantOuter = 0
	case "nested catch":
		wantInner = 1
	}

	if a.stream.reads.Load() != wantOuter || b.stream.reads.Load() != wantInner {
		t.Errorf("outer and inner reads = %d/%d, want %d/%d", a.stream.reads.Load(), b.stream.reads.Load(), wantOuter, wantInner)
	}

	if a.subscriptions != 0 || b.subscriptions != 0 || a.stream.closeCount() != 0 || b.stream.closeCount() != 0 {
		t.Error("subscribed to or closed a lender stream")
	}
}
