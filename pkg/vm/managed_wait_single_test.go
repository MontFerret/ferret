package vm

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestManagedWaitSingleReaderExit(t *testing.T) {
	work := errors.New("read")
	match := runtime.NewValueMessage(runtime.Int(5))
	failure := runtime.NewErrorMessage(work)
	const wait = "RETURN WAITFOR EVENT 'a' IN @a"

	for _, tc := range []struct {
		message runtime.Message
		want    runtime.Value
		fault   error
		name    string
		query   string
	}{
		{match, runtime.Int(5), nil, "match", wait},
		{nil, runtime.None, nil, "exhaustion", wait},
		{nil, nil, runtime.ErrTimeout, "timeout", wait + " TIMEOUT 1ms"},
		{nil, runtime.Int(8), nil, "timeout recovery", wait + " TIMEOUT 1ms ON TIMEOUT RETURN 8"},
		{failure, nil, work, "terminal", wait},
		{failure, nil, work, "rethrow", wait + " TRIGGER ()"},
		{failure, runtime.Int(9), nil, "catch", wait + " ON ERROR RETURN 9"},
		{failure, runtime.Int(9), nil, "trigger catch", wait + " TRIGGER () ON ERROR RETURN 9"},
		{match, runtime.Int(9), nil, "predicate failure", wait + " WHEN failx(.) TRIGGER () ON ERROR RETURN 9"},
		{failure, runtime.Int(5), nil, "retry", wait + " TRIGGER () ON ERROR RETRY 1 DELAY 0s OR RETURN 9"},
		{failure, runtime.None, nil, "frame unwind", "FUNC waitx(v) => (WAITFOR EVENT 'a' IN v) RETURN waitx(@a)?"},
		{nil, nil, work, "read panic", wait},
		{waitPanicMessage{work}, nil, work, "message panic", wait},
		{nil, nil, context.Canceled, "caller cancellation", wait + " ON ERROR RETURN 9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
				type key struct{}
				parent, stop := context.WithTimeout(context.WithValue(t.Context(), key{}, 17), time.Minute)
				defer stop()
				ctx, cancel := context.WithCancelCause(parent)
				defer cancel(nil)
				deadline, _ := ctx.Deadline()
				var read context.Context
				var probe slotProbe
				obs := newOpenStrictObservable(nil)
				obs.stream.events = make(chan runtime.Message, 1)
				obs.stream.onRead = func(request context.Context) {
					if read != nil && read.Err() == nil {
						t.Error("previous reader still active on retry")
					}

					read = request
					d, ok := read.Deadline()
					if !ok || !d.Equal(deadline) || read.Value(key{}) != 17 || read.Err() != nil ||
						!errors.Is(probe.acquire(read), sdk.ErrMissingAuthority) {
						t.Error("reader lost request state or inherited admission authority")
					}

					switch tc.name {
					case "read panic":
						panic(work)
					case "caller cancellation":
						cancel(work)
					case "exhaustion":
						close(obs.stream.events)
					default:
						if obs.stream.reads.Load() == 2 {
							obs.stream.events <- match
						} else if tc.message != nil {
							obs.stream.events <- tc.message
						}
					}
				}
				m := mustNewVM(t, mustCompileAt(t, level, tc.query), WithResourceLimit(1), WithPanicPolicy(policy),
					WithCleanupReporter(func(err error) { t.Errorf("unexpected cleanup: %v", err) }))
				env := mustNewEnvironment(t, WithParam("a", &waitLoan{obs}),
					WithFunction("failx", func(context.Context, ...runtime.Value) (runtime.Value, error) {
						if read == nil || read.Err() != nil {
							t.Error("reader stopped before predicate")
						}

						return nil, work
					}))
				out, payload, err := runWithin(t, ctx, m, env)
				wantReads := int32(1)
				if tc.name == "retry" {
					wantReads = 2
				}

				if read == nil || read.Err() != context.Canceled || obs.stream.reads.Load() != wantReads {
					t.Fatalf("after Run: read=%v reads=%d, want %d stopped readers", read, obs.stream.reads.Load(), wantReads)
				}

				if tc.name == "caller cancellation" {
					if context.Cause(read) != work || !errors.Is(err, work) {
						t.Fatalf("cause=%v err=%v", context.Cause(read), err)
					}
				} else if ctx.Err() != nil || context.Cause(read) != context.Canceled {
					t.Fatalf("parent=%v read cause=%v", ctx.Err(), context.Cause(read))
				}

				switch {
				case tc.fault == nil:
					if err != nil || payload != nil || out == nil || out.Root() != tc.want {
						t.Fatalf("out=%v err=%v panic=%v, want %v", out, err, payload, tc.want)
					}

					requireManaged(t, out.Close())
				case policy == PanicPropagate && (tc.name == "read panic" || tc.name == "message panic"):
					if out != nil || err != nil || payload != work {
						t.Fatalf("out=%v err=%v panic=%v", out, err, payload)
					}
				default:
					if out != nil || payload != nil || !errors.Is(err, tc.fault) {
						t.Fatalf("out=%v err=%v panic=%v, want %v", out, err, payload, tc.fault)
					}
				}

				requireManaged(t, m.Close())
				if obs.subscriptions != 0 || obs.stream.closeCount() != 0 || probe.starts != 0 {
					t.Fatalf("subscriptions=%d closes=%d starts=%d", obs.subscriptions, obs.stream.closeCount(), probe.starts)
				}
			})
		})
	}
}

// The lender can keep forwarding after the matching event until Read's
// context ends. An unbuffered send after quiescence detects a stale receiver.
func TestManagedWaitSingleLoanReuse(t *testing.T) {
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		program := mustCompileAt(t, level, "RETURN WAITFOR EVENT 'a' IN @a TRIGGER ()")
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			input := make(chan struct{})
			var exited atomic.Int32
			obs := newOpenStrictObservable(nil)
			obs.stream.onRead = func(read context.Context) {
				go func() {
					defer exited.Add(1)
					obs.stream.events <- runtime.NewValueMessage(runtime.Int(5))
					select {
					case <-read.Done():
					case <-input:
					}
				}()
			}
			m := mustNewVM(t, program, WithResourceLimit(1), WithPanicPolicy(policy))
			env := mustNewEnvironment(t, WithParam("a", &waitLoan{obs}))
			for range 3 {
				out, err := m.Run(ctx, env)
				requireManaged(t, err)
				if out.Root() != runtime.Int(5) {
					t.Fatalf("result=%v", out.Root())
				}

				requireManaged(t, out.Close())
			}

			requireManaged(t, m.Close())
			synctest.Wait()
			var consumed int
			for range 3 {
				select {
				case input <- struct{}{}:
					consumed++
				default:
				}
			}

			if consumed != 0 || exited.Load() != 3 {
				t.Errorf("after disposal: %d stale deliveries, %d reader exits", consumed, exited.Load())
			}

			if ctx.Err() != nil || obs.stream.reads.Load() != 3 || obs.stream.closeCount() != 0 {
				t.Fatalf("parent=%v reads=%d closes=%d", ctx.Err(), obs.stream.reads.Load(), obs.stream.closeCount())
			}
		})
	})
}

// Two filtered reads each fit the per-read timeout but together exceed it.
// The same request must stay live through the predicate and end before release.
func TestManagedWaitSingleReaderTimeout(t *testing.T) {
	const query = "RETURN WAITFOR EVENT 'a' IN @a WHEN . == 5 TIMEOUT 10ms"
	traversalModes(t, func(t *testing.T, level compiler.OptimizationLevel, policy PanicPolicy) {
		program := mustCompileAt(t, level, query)
		synctest.Test(t, func(t *testing.T) {
			var request context.Context
			obs := newOpenStrictObservable(nil)
			obs.stream.onRead = func(ctx context.Context) {
				request = ctx
				go func() {
					for _, v := range []runtime.Int{4, 5} {
						time.Sleep(6 * time.Millisecond)
						select {
						case obs.stream.events <- runtime.NewValueMessage(v):
						case <-ctx.Done():
							return
						}
					}
				}()
			}
			src := &traversalObservable{obs, func() error {
				if request == nil || request.Err() != context.Canceled {
					t.Error("release before reader cancellation")
				}

				return nil
			}}
			m := mustNewVM(t, program, WithResourceLimit(1), WithPanicPolicy(policy))
			out, err := m.Run(t.Context(), mustNewEnvironment(t, WithParam("a", src)))
			requireManaged(t, err)
			if out.Root() != runtime.Int(5) || obs.stream.reads.Load() != 1 || obs.stream.closeCount() != 1 {
				t.Fatalf("result=%v reads=%d closes=%d", out.Root(), obs.stream.reads.Load(), obs.stream.closeCount())
			}

			requireManaged(t, out.Close())
			requireManaged(t, m.Close())
		})
	})
}
