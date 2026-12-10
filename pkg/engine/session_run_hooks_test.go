package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type runHookAfterFuncContext struct {
	context.Context
	registrations int
}

func (c *runHookAfterFuncContext) AfterFunc(fn func()) func() bool {
	c.registrations++
	return context.AfterFunc(c.Context, fn)
}

func TestRunHookReplacementPreservesCapabilitiesAndDiagnosticOwner(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "debug"}[debug], func(t *testing.T) {
			type key struct{}
			caller := context.WithValue(t.Context(), key{}, "caller")
			deadline := time.Now().Add(time.Hour)
			base, stopDeadline := context.WithDeadline(context.WithValue(t.Context(), key{}, "replacement"), deadline)
			defer stopDeadline()
			cancellable, cancel := context.WithCancelCause(base)
			defer cancel(nil)
			parent := &runHookAfterFuncContext{Context: cancellable}
			foreign := cleanup.NewScope(func(error) { t.Error("diagnostic routed to unrelated owner") })
			replacement := invocation.WithCleanupScope(runtime.NewDirectCallContext(parent), foreign)
			cause, read, release := errors.New("replacement canceled"), errors.New("read panic"), errors.New("cursor release")
			probe := &reporterSource{Array: runtime.NewArray(0), readPanic: read, releaseErr: release}
			var reports []error
			var afterCalls int

			checkReplacement := func(ctx context.Context) {
				t.Helper()
				gotDeadline, ok := ctx.Deadline()
				call, hasCall := ctx.(runtime.CallContext)
				if ctx.Value(key{}) != "replacement" || !ok || !gotDeadline.Equal(deadline) ||
					ctx.Done() != cancellable.Done() || !hasCall || !errors.Is(call.Adopt(nil), runtime.ErrOwnershipUnavailable) {
					t.Fatalf("replacement behavior lost through %T", ctx)
				}
			}

			engine := mustNewEngine(t,
				WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }),
				WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
					if ctx.Value(key{}) != "caller" || ctx.Done() != caller.Done() {
						t.Fatal("caller context behavior lost")
					}
					return replacement, nil
				}),
				WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
					checkReplacement(ctx)
					hook, ok := ctx.(interface{ AfterFunc(func()) func() bool })
					if !ok {
						t.Fatal("missing optional AfterFunc")
					}
					stop := hook.AfterFunc(func() { t.Error("stopped callback ran") })
					if !stop() || stop() {
						t.Fatal("expected exactly one successful stop")
					}
					fired := make(chan struct{})
					hook.AfterFunc(func() { close(fired) })
					cancel(cause)
					<-fired
					if context.Cause(ctx) != cause || parent.registrations != 2 {
						t.Fatalf("cause=%v registrations=%d", context.Cause(ctx), parent.registrations)
					}
					return ctx, nil
				}),
				WithAfterRunHook(func(ctx context.Context, err error) error {
					afterCalls++
					checkReplacement(ctx)
					if context.Cause(ctx) != cause || !errors.Is(err, context.Canceled) {
						t.Fatalf("cause=%v admission err=%v", context.Cause(ctx), err)
					}
					return runtime.ForEach(context.WithoutCancel(ctx), probe, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
						return true, nil
					})
				}))
			defer engine.Close()
			src := source.NewAnonymous("RETURN 42")
			var run func()
			if debug {
				plan, err := engine.CompileDebug(t.Context(), src)
				if err != nil {
					t.Fatal(err)
				}
				defer plan.Close()
				session, err := plan.NewDebugSession(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				defer session.Close()
				run = func() { _, _ = session.Start(caller) }
			} else {
				run = func() { _, _ = engine.Run(caller, src) }
			}
			got := recoverFromRun(run)
			if got != read || afterCalls != 1 || probe.closes != 1 || foreign.Seal() != nil ||
				len(reports) != 1 || !errors.Is(reports[0], release) {
				t.Fatalf("panic=%v hooks=%d closes=%d reports=%v", got, afterCalls, probe.closes, reports)
			}
		})
	}
}

func TestRunHooksSettleAbortedAdmission(t *testing.T) {
	for _, debug := range []bool{false, true} {
		for _, mode := range []string{"caller", "derived", "deadline", "nil", "before_failure", "pre_canceled"} {
			t.Run(map[bool]string{false: "normal/", true: "debug/"}[debug]+mode, func(t *testing.T) {
				type contextKey struct{}
				caller := context.WithValue(t.Context(), contextKey{}, "caller")
				ctx, cancel := context.WithCancel(caller)
				t.Cleanup(cancel)
				beforeErr, afterErr := errors.New("before failed"), errors.New("after failed")
				wantErr := error(context.Canceled)
				if mode == "deadline" {
					wantErr = context.DeadlineExceeded
				} else if mode == "nil" {
					wantErr = runtime.ErrInvalidArgument
				} else if mode == "before_failure" {
					wantErr = beforeErr
				}

				var calls []string
				var afterContexts []any
				var afterErrors []error
				var executions int
				abort := true
				engine := mustNewEngine(t,
					WithFunctionsRegistrar(func(ns runtime.Namespace) {
						ns.Function().A0().Add("RUN_PROBE", func(runtime.CallContext) (runtime.Value, error) {
							executions++

							return runtime.NewInt(42), nil
						})
					}),
					WithBeforeRunHook(func(c context.Context) (context.Context, error) {
						calls = append(calls, "before")
						derived := context.WithValue(c, contextKey{}, "hook")
						if !abort {
							return derived, nil
						}

						switch mode {
						case "caller":
							cancel()
						case "derived":
							canceled, stop := context.WithCancel(derived)
							stop()

							return canceled, nil
						case "deadline":
							expired, stop := context.WithDeadline(derived, time.Unix(1, 0))
							defer stop()

							return expired, nil
						case "nil":
							return nil, nil
						case "before_failure":
							return derived, beforeErr
						}

						return derived, nil
					}),
					WithAfterRunHook(func(c context.Context, err error) error {
						calls = append(calls, "after-first")
						afterContexts = append(afterContexts, c.Value(contextKey{}))
						afterErrors = append(afterErrors, err)

						return nil
					}),
					WithAfterRunHook(func(c context.Context, err error) error {
						calls = append(calls, "after-second")
						afterContexts = append(afterContexts, c.Value(contextKey{}))
						afterErrors = append(afterErrors, err)
						if abort {
							return afterErr
						}

						return nil
					}),
				)
				t.Cleanup(func() { _ = engine.Close() })
				plan, err := engine.CompileDebug(t.Context(), source.NewAnonymous("RETURN RUN_PROBE()"))
				if err != nil {
					t.Fatal(err)
				}

				t.Cleanup(func() { _ = plan.Close() })
				var run func(context.Context) error
				var closeSession func() error
				if debug {
					session, createErr := plan.NewDebugSession(t.Context())
					if createErr != nil {
						t.Fatal(createErr)
					}

					closeSession = session.Close
					run = func(c context.Context) error {
						event, runErr := session.Start(c)
						if runErr != nil {
							if event != nil {
								t.Errorf("aborted start returned event: %+v", event)
							}

							return runErr
						}

						event, runErr = session.Continue(c)
						if runErr == nil && (event.Reason != debugger.ReasonCompleted || string(event.Output.Data) != "42") {
							t.Fatalf("retry did not complete: %+v", event)
						}

						return runErr
					}
				} else {
					session, createErr := plan.NewSession(t.Context())
					if createErr != nil {
						t.Fatal(createErr)
					}

					closeSession = session.Close
					run = func(c context.Context) error {
						_, runErr := collectSession(session, c)

						return runErr
					}
				}

				t.Cleanup(func() { _ = closeSession() })
				if mode == "pre_canceled" {
					cancel()
				}

				err = run(ctx)
				if !errors.Is(err, wantErr) || executions != 0 {
					t.Fatalf("abort error=%v executions=%d", err, executions)
				}

				wantCalls := []string{"before", "after-second", "after-first"}
				if mode == "before_failure" {
					wantCalls = []string{"before"}
				} else if mode == "pre_canceled" {
					wantCalls = nil
				}

				if !reflect.DeepEqual(calls, wantCalls) {
					t.Fatalf("hook calls=%v, want %v", calls, wantCalls)
				}

				if len(afterErrors) > 0 {
					wantValue := "hook"
					if mode == "nil" {
						wantValue = "caller"
					}

					for i, seen := range afterErrors {
						if !errors.Is(seen, wantErr) || errors.Is(seen, afterErr) || afterContexts[i] != wantValue {
							t.Fatalf("after hook %d: error=%v context=%v", i, seen, afterContexts[i])
						}
					}

					if !errors.Is(err, afterErr) {
						t.Fatalf("lost after-hook failure: %v", err)
					}
				} else if errors.Is(err, afterErr) {
					t.Fatalf("unexpected after-hook error: %v", err)
				}

				abort = false
				calls = nil
				if err := run(caller); err != nil {
					t.Fatalf("retry failed: %v", err)
				}

				if executions != 1 || !reflect.DeepEqual(calls, []string{"before", "after-second", "after-first"}) {
					t.Fatalf("retry executions=%d hooks=%v", executions, calls)
				}

				if err := closeSession(); err != nil {
					t.Fatal(err)
				}

				if len(calls) != 3 {
					t.Fatalf("close repeated hooks: %v", calls)
				}
			})
		}
	}
}
