package engine

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ferretfs "github.com/MontFerret/ferret/v2/pkg/fs"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// captureCleanupFallback records what reaches the fallback diagnostic sink
// instead of the standard logger.
func captureCleanupFallback(t *testing.T) *[]error {
	t.Helper()

	var reported []error

	t.Cleanup(cleanup.SetFallback(func(err error) { reported = append(reported, err) }))

	return &reported
}

func closeWithoutPanic(t *testing.T, closer io.Closer) error {
	t.Helper()

	var err error

	recovered := func() (recovered any) {
		defer func() { recovered = recover() }()

		err = closer.Close()

		return nil
	}()
	if recovered != nil {
		t.Fatalf("cleanup panic escaped Close: %v", recovered)
	}

	return err
}

// cleanupLeaves flattens err into its failures in order. A cleanup panic is
// one failure, whatever its payload wraps.
func cleanupLeaves(err error) []error {
	switch cause := err.(type) {
	case nil:
		return nil
	case *runtime.CleanupPanic:
		return []error{err}
	case interface{ Unwrap() []error }:
		var leaves []error
		for _, child := range cause.Unwrap() {
			leaves = append(leaves, cleanupLeaves(child)...)
		}

		return leaves
	case interface{ Unwrap() error }:
		if inner := cause.Unwrap(); inner != nil {
			return cleanupLeaves(inner)
		}
	}

	return []error{err}
}

// A session whose first close hook panics still runs every later hook, closes
// the service it owns after the hooks, returns its VM and gives back its
// permit. With one permit and one VM, the next session can only be admitted
// and run if all of that happened. The panic is returned as a structured
// cleanup error ahead of the later hook's error, and closing again runs
// nothing.
func TestSessionCloseHookPanicDoesNotStrandCapacity(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "debug"}[debug], func(t *testing.T) {
			payload, sentinel := errors.New("close hook panicked"), errors.New("close hook failed")
			fallback := captureCleanupFallback(t)

			var (
				capturedFS ferretfs.FileSystem
				reported   []error
				order      []int
				liveInHook []bool
				failing    = true
			)

			hook := func(id int, fail func() error) Option {
				return WithSessionCloseHook(func() error {
					order = append(order, id)

					if capturedFS != nil {
						_, err := capturedFS.Stat(".")
						liveInHook = append(liveInHook, err == nil)
					}

					if failing && fail != nil {
						return fail()
					}

					return nil
				})
			}

			// Close hooks run in reverse registration order, so the panic is
			// the first attempt and the error the third.
			engine := mustNewEngine(t,
				withCapturedSessionFileSystem(&capturedFS),
				WithFSRoot(t.TempDir()),
				WithMaxActiveSessions(1),
				WithMaxIdleVMsPerPlan(1),
				WithMaxVMsPerPlan(1),
				WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
				hook(4, nil),
				hook(3, func() error { return sentinel }),
				hook(2, nil),
				hook(1, func() error { panic(payload) }),
			)
			t.Cleanup(func() { _ = engine.Close() })

			plan, err := engine.CompileDebug(t.Context(), source.NewAnonymous("RETURN CAPTURE_FS()"))
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = plan.Close() })

			session, err := createNativeLifecycleSession(plan, t.Context(), debug, WithSessionFSRoot(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}

			runNativeLifecycleSession(t, session)

			owned := capturedFS
			closeErr := closeWithoutPanic(t, session)

			if len(order) != 4 || order[0] != 1 || order[1] != 2 || order[2] != 3 || order[3] != 4 {
				t.Fatalf("close hooks ran %v, want every hook once in order", order)
			}

			for i, live := range liveInHook {
				if !live {
					t.Fatalf("the session's filesystem was closed before close hook %d ran", order[i])
				}
			}

			if _, err := owned.Stat("."); err == nil {
				t.Fatal("the session's filesystem was left open after a close hook panicked")
			}

			failures := cleanupLeaves(closeErr)

			var cleanupPanic *runtime.CleanupPanic
			if len(failures) != 2 || !errors.As(failures[0], &cleanupPanic) || cleanupPanic.Payload != payload ||
				len(cleanupPanic.Stack) == 0 || failures[1] != sentinel {
				t.Fatalf("close = %v, want the hook panic then the hook error", closeErr)
			}

			// Closing again replays the stored outcome and runs nothing.
			if again := closeWithoutPanic(t, session); !errors.Is(again, sentinel) || !errors.Is(again, payload) || len(order) != 4 {
				t.Fatalf("repeated close = %v after %d hook calls", again, len(order))
			}

			if len(reported) != 0 || len(*fallback) != 0 {
				t.Fatalf("returned close failures were also reported: %v %v", reported, *fallback)
			}

			// A stranded permit would block here; the deadline bounds that.
			failing = false

			retryCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			next, err := createNativeLifecycleSession(plan, retryCtx, debug)
			if err != nil {
				t.Fatalf("capacity was not recovered after a close-hook panic: %v", err)
			}

			runNativeLifecycleSession(t, next)

			if err := closeWithoutPanic(t, next); err != nil {
				t.Fatalf("close of the readmitted session = %v", err)
			}
		})
	}
}

// A session canceled while it is being set up is closed through its normal
// cleanup path before creation returns. A close hook that panics there is
// joined after the cancellation as a structured cleanup error, and the permit
// is free for the next session.
func TestSessionCanceledDuringSetupWithPanickingCloseHookReleasesCapacity(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "debug"}[debug], func(t *testing.T) {
			payload := errors.New("close hook panicked")
			fallback := captureCleanupFallback(t)
			calls, failing := 0, true

			var reported []error

			_, plan := newNativeLifecyclePlan(t,
				WithMaxActiveSessions(1),
				WithMaxVMsPerPlan(1),
				WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
				WithSessionCloseHook(func() error {
					calls++

					if failing {
						panic(payload)
					}

					return nil
				}),
			)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			var (
				session io.Closer
				err     error
			)

			recovered := func() (recovered any) {
				defer func() { recovered = recover() }()

				session, err = createNativeLifecycleSession(plan, ctx, debug,
					WithSessionFSRoot(t.TempDir()),
					WithEnvironmentOptions(vm.WithFunctionsRegistrar(func(runtime.FunctionDefs) { cancel() })),
				)

				return nil
			}()
			if recovered != nil {
				t.Fatalf("close hook panic escaped session creation: %v", recovered)
			}

			var cleanupPanic *runtime.CleanupPanic
			if session != nil || !errors.Is(err, context.Canceled) || !errors.As(err, &cleanupPanic) || cleanupPanic.Payload != payload || calls != 1 {
				t.Fatalf("canceled creation: session=%v err=%v calls=%d", session, err, calls)
			}

			if len(reported) != 0 || len(*fallback) != 0 {
				t.Fatalf("returned close failure was also reported: %v %v", reported, *fallback)
			}

			failing = false

			retryCtx, deadline := context.WithTimeout(t.Context(), 5*time.Second)
			defer deadline()

			retry, err := createNativeLifecycleSession(plan, retryCtx, debug)
			if err != nil {
				t.Fatalf("capacity was not recovered after a close-hook panic: %v", err)
			}

			runNativeLifecycleSession(t, retry)

			if err := retry.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Plan and Engine close hooks are cleanup. One that panics is returned as a
// structured cleanup error, the hooks after it run, and the phase behind the
// hooks still happens: the plan's VM pool is closed and the engine's owned
// resources are released. Closing again replays the outcome and runs nothing.
func TestPlanAndEngineCloseHookPanicStillReleasesEverything(t *testing.T) {
	payload, sentinel := errors.New("close hook panicked"), errors.New("close hook failed")
	fallback := captureCleanupFallback(t)
	client := &recordingHTTPClient{}

	var (
		reported               []error
		planHooks, engineHooks []int
	)

	planHook := func(id int, fail func() error) Option {
		return WithPlanCloseHook(func() error {
			planHooks = append(planHooks, id)

			if fail != nil {
				return fail()
			}

			return nil
		})
	}
	engineHook := func(id int, fail func() error) Option {
		return WithEngineCloseHook(func() error {
			engineHooks = append(engineHooks, id)

			if got := client.idleCloseCount(); got != 0 {
				t.Errorf("engine network released before close hook %d", id)
			}

			if fail != nil {
				return fail()
			}

			return nil
		})
	}

	// Close hooks run in reverse registration order.
	engine := mustNewEngine(t,
		WithNetworkOptions(ferretnet.WithHTTPClient(client)),
		WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
		planHook(3, nil), planHook(2, func() error { return sentinel }), planHook(1, func() error { panic(payload) }),
		engineHook(3, nil), engineHook(2, func() error { return sentinel }), engineHook(1, func() error { panic(payload) }),
	)

	plan := mustCompilePlan(t, engine, "RETURN 1")

	// One run leaves an idle VM for the plan's close to dispose of.
	session := mustNewSession(t, plan)
	if _, err := collectSession(session, t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := session.Close(); err != nil {
		t.Fatal(err)
	}

	assertOutcome := func(name string, closer io.Closer, calls *[]int) {
		t.Helper()

		err := closeWithoutPanic(t, closer)
		failures := cleanupLeaves(err)

		var cleanupPanic *runtime.CleanupPanic
		if len(failures) != 2 || !errors.As(failures[0], &cleanupPanic) || cleanupPanic.Payload != payload || failures[1] != sentinel {
			t.Fatalf("%s close = %v, want the hook panic then the hook error", name, err)
		}

		if len(*calls) != 3 || (*calls)[0] != 1 || (*calls)[1] != 2 || (*calls)[2] != 3 {
			t.Fatalf("%s close hooks ran %v, want every hook once in order", name, *calls)
		}

		if again := closeWithoutPanic(t, closer); !errors.Is(again, sentinel) || !errors.Is(again, payload) || len(*calls) != 3 {
			t.Fatalf("repeated %s close = %v after %d hook calls", name, again, len(*calls))
		}
	}

	assertOutcome("plan", plan, &planHooks)

	if _, err := plan.pool.Acquire(); !errors.Is(err, vm.ErrPoolClosed) {
		t.Fatalf("pool acquire after plan close = %v, want the pool closed", err)
	}

	assertOutcome("engine", engine, &engineHooks)

	if got := client.idleCloseCount(); got != 1 {
		t.Fatalf("network closes = %d, want the owned network released once", got)
	}

	if len(reported) != 0 || len(*fallback) != 0 {
		t.Fatalf("returned close failures were also reported: %v %v", reported, *fallback)
	}
}

// Concurrent closes of one session run its cleanup once. Every caller gets
// the same outcome, including the structured panic of a close hook, and the
// permit is returned exactly once.
func TestSessionConcurrentCloseAfterHookPanicRunsCleanupOnce(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "debug"}[debug], func(t *testing.T) {
			const callers = 8

			payload := errors.New("close hook panicked")

			var hookCalls atomic.Int32

			_, plan := newNativeLifecyclePlan(t, WithMaxActiveSessions(1), WithSessionCloseHook(func() error {
				if hookCalls.Add(1) == 1 {
					panic(payload)
				}

				return nil
			}))

			session, err := createNativeLifecycleSession(plan, t.Context(), debug)
			if err != nil {
				t.Fatal(err)
			}

			start := make(chan struct{})
			results := make([]error, callers)
			panics := make([]any, callers)

			var wait sync.WaitGroup

			for i := range callers {
				wait.Go(func() {
					defer func() { panics[i] = recover() }()

					<-start

					results[i] = session.Close()
				})
			}

			close(start)
			wait.Wait()

			for i := range callers {
				var cleanupPanic *runtime.CleanupPanic
				if panics[i] != nil || !errors.As(results[i], &cleanupPanic) || cleanupPanic.Payload != payload {
					t.Fatalf("caller %d: panic %v, close %v", i, panics[i], results[i])
				}
			}

			if got := hookCalls.Load(); got != 1 {
				t.Fatalf("close hook ran %d times, want one", got)
			}

			retryCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			next, err := createNativeLifecycleSession(plan, retryCtx, debug)
			if err != nil {
				t.Fatalf("capacity was not recovered: %v", err)
			}

			if err := next.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
