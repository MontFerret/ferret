package engine

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/logging"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	// reporterResource is a closable value a query returns, which makes the
	// run's result its owner.
	reporterResource struct {
		runtime.Value
		closeErr error
		closes   *int
	}

	// reporterSource is a list whose cursor is fresh: traversing it is a
	// private operation that owes one release.
	reporterSource struct {
		*runtime.Array
		readPanic  any
		releaseErr error
		closes     int
	}

	reporterCursor struct{ source *reporterSource }
)

func (r *reporterResource) ResourceID() uint64 { return 1 }

func (r *reporterResource) Close() error {
	*r.closes++

	return r.closeErr
}

func (s *reporterSource) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(func(context.Context) (runtime.Iterator, error) {
		return &reporterCursor{source: s}, nil
	}), nil
}

func (c *reporterCursor) Next(context.Context) (runtime.Value, runtime.Value, error) {
	if c.source.readPanic != nil {
		panic(c.source.readPanic)
	}

	return runtime.None, runtime.None, io.EOF
}

func (c *reporterCursor) Close() error {
	c.source.closes++

	return c.source.releaseErr
}

func recoverFromRun(fn func()) (recovered any) {
	defer func() { recovered = recover() }()

	fn()

	return nil
}

// An after-run hook is work, so its panic leaves Run with its payload. The
// result the run produced is still released by the guard, and because the
// panic leaves no error result its release failure goes to the cleanup
// reporter once: the configured one, the fallback when none is configured
// even with engine logging disabled, and the fallback again when the
// configured reporter panics. The session stays closable and its permit is
// returned.
func TestSessionWorkPanicReportsResultCleanupFailure(t *testing.T) {
	for _, route := range []string{"reporter", "fallback with logging disabled", "panicking reporter"} {
		t.Run(route, func(t *testing.T) {
			payload, releaseErr := errors.New("after-run hook panicked"), errors.New("release failed")
			fallback := captureCleanupFallback(t)

			var (
				reported []error
				closes   int
				calls    int
			)

			opts := []Option{
				WithMaxActiveSessions(1),
				WithMaxVMsPerPlan(1),
				WithFunctionsRegistrar(func(ns runtime.Namespace) {
					ns.Function().A0().Add("OPEN", func(runtime.CallContext) (runtime.Value, error) {
						return &reporterResource{Value: runtime.String("open"), closeErr: releaseErr, closes: &closes}, nil
					})
				}),
				WithAfterRunHook(func(context.Context, error) error {
					calls++

					if calls == 1 {
						panic(payload)
					}

					return nil
				}),
			}

			switch route {
			case "reporter":
				opts = append(opts, WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }))
			case "fallback with logging disabled":
				opts = append(opts, WithLogLevel(logging.Disabled))
			case "panicking reporter":
				opts = append(opts, WithCleanupErrorReporter(func(err error) {
					reported = append(reported, err)

					panic("reporter panicked")
				}))
			}

			engine := mustNewEngine(t, opts...)
			t.Cleanup(func() { _ = engine.Close() })

			plan := mustCompilePlan(t, engine, "RETURN OPEN()")
			t.Cleanup(func() { _ = plan.Close() })

			session := mustNewSession(t, plan)

			if recovered := recoverFromRun(func() { _, _ = session.Run(t.Context()) }); recovered != payload {
				t.Fatalf("recovered %v, want the hook's payload", recovered)
			}

			if closes != 1 {
				t.Fatalf("result resource closed %d times, want one", closes)
			}

			delivered := reported
			if route != "reporter" {
				delivered = *fallback
			}

			if len(delivered) != 1 || !errors.Is(delivered[0], releaseErr) {
				t.Fatalf("%s received %v, want the release failure once", route, delivered)
			}

			if route == "reporter" && len(*fallback) != 0 || route == "panicking reporter" && len(reported) != 1 {
				t.Fatalf("reporter calls %v, fallback %v", reported, *fallback)
			}

			// The reported failure is not stored for the session's close.
			if err := session.Close(); err != nil {
				t.Fatalf("session close = %v, want nil: the failure was reported", err)
			}

			retryCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			next, err := plan.NewSession(retryCtx)
			if err != nil {
				t.Fatalf("capacity was not recovered after a work panic: %v", err)
			}

			// The readmitted run has an error result for its own release
			// failure, so that one is returned and not reported.
			if _, err := collectSession(next, t.Context()); !errors.Is(err, releaseErr) {
				t.Fatalf("readmitted run = %v, want its release failure returned", err)
			}

			_ = next.Close()

			if len(delivered) != 1 || closes != 2 {
				t.Fatalf("after readmission: delivered %v, closes %d", delivered, closes)
			}
		})
	}
}

// A debug run that completes closes its result before the after-run hooks.
// When a hook then panics, the result's release failure has no return value
// left: it goes to the reporter once, the hook's payload leaves the command
// unchanged, and a later Close neither repeats the release nor returns it.
func TestDebugCompletionHookPanicReportsResultCleanupFailure(t *testing.T) {
	payload, releaseErr := errors.New("after-run hook panicked"), errors.New("release failed")
	fallback := captureCleanupFallback(t)

	var (
		reported []error
		closes   int
	)

	engine := mustNewEngine(t,
		WithMaxActiveSessions(1),
		WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
		WithFunctionsRegistrar(func(ns runtime.Namespace) {
			ns.Function().A0().Add("OPEN", func(runtime.CallContext) (runtime.Value, error) {
				return &reporterResource{Value: runtime.String("open"), closeErr: releaseErr, closes: &closes}, nil
			})
		}),
		WithAfterRunHook(func(context.Context, error) error {
			panic(payload)
		}),
	)
	t.Cleanup(func() { _ = engine.Close() })

	plan, err := engine.CompileDebug(t.Context(), source.NewAnonymous("RETURN OPEN()"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = plan.Close() })

	session, err := plan.NewDebugSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if event, err := session.Start(t.Context()); err != nil || event.Reason != debugger.ReasonEntry {
		t.Fatalf("entry: event %v, error %v", event, err)
	}

	if recovered := recoverFromRun(func() { _, _ = session.Continue(t.Context()) }); recovered != payload {
		t.Fatalf("recovered %v, want the hook's own payload", recovered)
	}

	if closes != 1 {
		t.Fatalf("resource released %d times, want once", closes)
	}

	if len(reported) != 1 || !errors.Is(reported[0], releaseErr) || len(*fallback) != 0 {
		t.Fatalf("reported %v, fallback %v; want the release failure once at the reporter", reported, *fallback)
	}

	// The hooks ran for the completed run and do not run again at Close.
	if recovered := recoverFromRun(func() { err = session.Close() }); recovered != nil || errors.Is(err, releaseErr) {
		t.Fatalf("close: panic %v, error %v; want no repeated delivery", recovered, err)
	}

	if closes != 1 || len(reported) != 1 {
		t.Fatalf("after close: %d releases, reported %v", closes, reported)
	}

	next, err := plan.NewDebugSession(t.Context())
	if err != nil {
		t.Fatalf("the permit was not returned: %v", err)
	}

	_ = recoverFromRun(func() { _ = next.Close() })
}

// A debug session's close runs its after-run hooks, which are work. A hook
// that panics leaves Close with its payload after the session's execution and
// services were released anyway. Their failures go to the reporter, not to a
// later Close, and the permit is free.
func TestDebugSessionCloseWorkPanicStillReleasesCapacity(t *testing.T) {
	payload, sentinel := errors.New("after-run hook panicked"), errors.New("close hook failed")
	fallback := captureCleanupFallback(t)

	var (
		reported   []error
		closeHooks int
		failing    = true
	)

	engine := mustNewEngine(t,
		WithMaxActiveSessions(1),
		WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
		WithAfterRunHook(func(context.Context, error) error {
			if failing {
				panic(payload)
			}

			return nil
		}),
		WithSessionCloseHook(func() error {
			closeHooks++

			if failing {
				return sentinel
			}

			return nil
		}),
	)
	t.Cleanup(func() { _ = engine.Close() })

	plan, err := engine.CompileDebug(t.Context(), source.NewAnonymous("RETURN 1"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = plan.Close() })

	session, err := plan.NewDebugSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if event, err := session.Start(t.Context()); err != nil || event.Reason != debugger.ReasonEntry {
		t.Fatalf("entry %v %v", event, err)
	}

	if recovered := recoverFromRun(func() { _ = session.Close() }); recovered != payload {
		t.Fatalf("recovered %v, want the hook's payload", recovered)
	}

	if closeHooks != 1 || len(reported) != 1 || !errors.Is(reported[0], sentinel) || len(*fallback) != 0 {
		t.Fatalf("close hooks=%d reported=%v fallback=%v", closeHooks, reported, *fallback)
	}

	if err := session.Close(); err != nil || closeHooks != 1 || len(reported) != 1 {
		t.Fatalf("repeated close = %v, hooks=%d reported=%v", err, closeHooks, reported)
	}

	failing = false

	retryCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	next, err := plan.NewDebugSession(retryCtx)
	if err != nil {
		t.Fatalf("capacity was not recovered after a work panic in Close: %v", err)
	}

	runNativeLifecycleSession(t, next)

	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
}

// The engine recovers execution panics, so a private operation's release
// failure that followed a panic to the session boundary is returned with the
// run's error, after the recovered fault. It has a return path and is not
// reported.
func TestSessionReturnsPrivateCleanupFailureAfterARecoveredPanic(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "debug"}[debug], func(t *testing.T) {
			payload, releaseErr := errors.New("read panicked"), errors.New("release failed")
			fallback := captureCleanupFallback(t)
			probe := &reporterSource{Array: runtime.NewArray(0), readPanic: payload, releaseErr: releaseErr}

			var reported []error

			engine := mustNewEngine(t,
				WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
				WithFunctionsRegistrar(func(ns runtime.Namespace) {
					ns.Function().A0().Add("PROBE", func(ctx runtime.CallContext) (runtime.Value, error) {
						return runtime.None, runtime.ForEach(ctx, probe, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
							return runtime.True, nil
						})
					})
				}),
			)
			t.Cleanup(func() { _ = engine.Close() })

			plan, err := engine.CompileDebug(t.Context(), source.NewAnonymous("RETURN PROBE()"))
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = plan.Close() })

			session, err := createNativeLifecycleSession(plan, t.Context(), debug)
			if err != nil {
				t.Fatal(err)
			}

			var runErr error

			recovered := recoverFromRun(func() {
				switch session := session.(type) {
				case *Session:
					_, runErr = collectSession(session, t.Context())
				case *debugger.Session:
					if _, err := session.Start(t.Context()); err != nil {
						t.Fatal(err)
					}

					event, err := session.Continue(t.Context())
					runErr = err

					if event != nil {
						runErr = errors.Join(runErr, event.Error)
					}
				}
			})
			if recovered != nil {
				t.Fatalf("the engine propagated a panic: %v", recovered)
			}

			closeErr := session.Close()

			if probe.closes != 1 {
				t.Fatalf("cursor released %d times, want one", probe.closes)
			}

			if runErr == nil || !errors.Is(errors.Join(runErr, closeErr), releaseErr) {
				t.Fatalf("run = %v, close = %v; want the release failure returned", runErr, closeErr)
			}

			occurrences := 0

			for _, leaf := range cleanupLeaves(errors.Join(runErr, closeErr)) {
				if leaf == releaseErr {
					occurrences++
				}
			}

			if occurrences != 1 || len(reported) != 0 || len(*fallback) != 0 {
				t.Fatalf("release failure returned %d times, reported %v, fallback %v", occurrences, reported, *fallback)
			}
		})
	}
}
