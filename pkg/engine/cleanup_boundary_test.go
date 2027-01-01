package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	closeFaultObservable struct {
		runtime.Value
		stream *closeFaultStream
	}

	closeFaultStream struct {
		panicValue error
		closes     int
	}
)

func (o closeFaultObservable) Subscribe(context.Context, runtime.Subscription) (runtime.Stream, error) {
	return o.stream, nil
}

func (s *closeFaultStream) Read(context.Context) <-chan runtime.Message {
	messages := make(chan runtime.Message)
	close(messages)
	return messages
}

func (s *closeFaultStream) Close() error {
	s.closes++
	panic(s.panicValue)
}

func TestExplicitCloseFailureSurvivesAfterRunPanic(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "debug"}[debug], func(t *testing.T) {
			release := errors.New("stream release panic")
			hook := errors.New("after-run panic")
			stream := &closeFaultStream{panicValue: release}
			var observed error
			var reports []error
			engine := mustNewEngine(t,
				WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }),
				WithFunctionsRegistrar(func(ns runtime.Namespace) {
					ns.Function().A0().Add("OBS", func(runtime.CallContext) (runtime.Value, error) {
						return closeFaultObservable{Value: runtime.String("observable"), stream: stream}, nil
					})
				}),
				WithAfterRunHook(func(_ context.Context, err error) error {
					observed = err
					panic(hook)
				}))
			defer engine.Close()
			src := source.NewAnonymous("LET obs = OBS()\nRETURN WAITFOR EVENT \"test\" IN obs")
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
				if _, err = session.Start(t.Context()); err != nil {
					t.Fatal(err)
				}
				run = func() { _, _ = session.Continue(t.Context()) }
			} else {
				run = func() { _, _ = engine.Run(t.Context(), src) }
			}
			got := recoverFromRun(run)
			var fault *runtime.CleanupPanic
			if got != hook || stream.closes != 1 || !errors.Is(observed, release) ||
				len(reports) != 1 || !errors.As(reports[0], &fault) || fault.Payload != release {
				t.Fatalf("panic=%v observed=%v reports=%v closes=%d", got, observed, reports, stream.closes)
			}
		})
	}
}

func TestSuccessfulHostCleanupSurvivesDebuggerPause(t *testing.T) {
	for _, finish := range []string{"complete", "close", "error", "panic", "cancel"} {
		t.Run(finish, func(t *testing.T) {
			read, release := errors.New("read panic"), errors.New("release failure")
			later, cause := errors.New("later work fault"), errors.New("command canceled")
			probe := &reporterSource{Array: runtime.NewArray(0), readPanic: read, releaseErr: release}
			commandCtx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)

			var reports []error
			var calls int
			engine := mustNewEngine(t, WithMaxActiveSessions(1),
				WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }),
				WithFunctionsRegistrar(func(ns runtime.Namespace) {
					ns.Function().A0().Add("STEP", func(ctx runtime.CallContext) (runtime.Value, error) {
						calls++
						if calls == 1 {
							if got := recoverFromRun(func() {
								_ = runtime.ForEach(ctx, probe, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil })
							}); got != read {
								t.Fatalf("read panic=%v, want %v", got, read)
							}
						}

						return runtime.Int(42), nil
					})
					ns.Function().A1().Add("FINISH", func(ctx runtime.CallContext, val runtime.Value) (runtime.Value, error) {
						if calls == 1 {
							switch finish {
							case "error":
								return runtime.None, later
							case "panic":
								panic(later)
							case "cancel":
								cancel(cause)
								<-ctx.Done()
							}
						}

						return val, nil
					})
				}))
			defer engine.Close()
			plan, err := engine.CompileDebug(t.Context(), source.NewAnonymous("LET value = STEP()\nRETURN FINISH(value)"))
			if err != nil {
				t.Fatal(err)
			}
			defer plan.Close()
			session, err := plan.NewDebugSession(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if _, err = session.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			stop, err := session.StepOver(t.Context())
			if err != nil || stop == nil || stop.Reason != debugger.ReasonStep || calls != 1 || len(reports) != 0 {
				t.Fatalf("stop=%+v err=%v calls=%d reports=%v", stop, err, calls, reports)
			}

			rejected, reject := context.WithCancel(t.Context())
			reject()
			if event, err := session.Continue(rejected); event != nil || !errors.Is(err, context.Canceled) || errors.Is(err, release) {
				t.Fatalf("rejected resume returned event=%+v error=%v", event, err)
			}

			switch finish {
			case "complete":
				event, err := session.Continue(commandCtx)
				if !errors.Is(err, release) || event == nil || event.Reason != debugger.ReasonCompleted ||
					event.Output == nil || string(event.Output.Data) != "42" {
					t.Fatalf("completion=%+v error=%v", event, err)
				}
			case "error", "panic":
				event, err := session.Continue(commandCtx)
				if err != nil || event == nil || event.Reason != debugger.ReasonRuntimeError ||
					!errors.Is(event.Error, later) || !errors.Is(event.Error, release) || errors.Is(event.Error, read) {
					t.Fatalf("runtime error stop=%+v error=%v", event, err)
				}
				event, err = session.Continue(commandCtx)
				if err != nil || event == nil || event.Reason != debugger.ReasonTerminated ||
					!errors.Is(event.Error, later) || errors.Is(event.Error, release) {
					t.Fatalf("termination after error stop=%+v error=%v", event, err)
				}
			case "cancel":
				event, err := session.Continue(commandCtx)
				if err != nil || event == nil || event.Reason != debugger.ReasonTerminated ||
					!errors.Is(event.Error, cause) || !errors.Is(event.Error, release) {
					t.Fatalf("termination=%+v error=%v", event, err)
				}
			}

			first, second := session.Close(), session.Close()
			if finish == "close" {
				if !errors.Is(first, release) || first != second {
					t.Fatalf("paused close=%v repeated close=%v", first, second)
				}
			} else if first != nil || second != nil {
				t.Fatalf("post-terminal close=%v repeated close=%v", first, second)
			}
			if probe.closes != 1 || len(reports) != 0 {
				t.Fatalf("closes=%d reports=%v", probe.closes, reports)
			}

			admit, stopAdmission := context.WithTimeout(t.Context(), time.Second)
			defer stopAdmission()
			clean, err := plan.NewDebugSession(admit)
			if err != nil {
				t.Fatal(err)
			}
			defer clean.Close()
			if _, err := clean.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			event, err := clean.Continue(t.Context())
			if err != nil || event == nil || event.Reason != debugger.ReasonCompleted ||
				event.Output == nil || string(event.Output.Data) != "42" || probe.closes != 1 || len(reports) != 0 {
				t.Fatalf("independent completion=%+v error=%v closes=%d reports=%v", event, err, probe.closes, reports)
			}
		})
	}
}

func TestDebugTerminationHookPanicKeepsOneChannelPerCleanup(t *testing.T) {
	read, release := errors.New("read panic"), errors.New("shared cleanup sentinel")
	hook := errors.New("after-run panic")
	probe := &reporterSource{Array: runtime.NewArray(0), readPanic: read, releaseErr: release}
	owned := newTrackingJSONCloser("debug retained value", "42")
	owned.closeErr = release
	commandCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var reports []error
	eng := mustNewEngine(t, WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }),
		WithAfterRunHook(func(context.Context, error) error { panic(hook) }),
		WithFunctionsRegistrar(func(ns runtime.Namespace) {
			ns.Function().A0().Add("OPEN", func(ctx runtime.CallContext) (runtime.Value, error) {
				if got := recoverFromRun(func() {
					_ = runtime.ForEach(ctx, probe, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) {
						return true, nil
					})
				}); got != read {
					t.Fatalf("read panic=%v, want %v", got, read)
				}

				return owned, nil
			})
			ns.Function().A1().Add("STOP", func(ctx runtime.CallContext, val runtime.Value) (runtime.Value, error) {
				cancel()
				<-ctx.Done()

				return val, nil
			})
		}))
	defer eng.Close()
	plan, err := eng.CompileDebug(t.Context(), source.NewAnonymous("LET value = OPEN()\nRETURN STOP(value)"))
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()

	session, err := plan.NewDebugSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	got := recoverFromRun(func() { _, _ = session.Continue(commandCtx) })
	if got != hook || len(reports) != 1 || !errors.Is(reports[0], release) || reports[0].Error() != release.Error() ||
		probe.closes != 1 || owned.closed != 1 {
		t.Fatalf("panic=%v reports=%v cursor closes=%d owned closes=%d", got, reports, probe.closes, owned.closed)
	}

	if first, second := session.Close(), session.Close(); !errors.Is(first, release) || first != second ||
		len(reports) != 1 || owned.closed != 1 {
		t.Fatalf("first=%v second=%v reports=%v owned closes=%d", first, second, reports, owned.closed)
	}
}

func TestEngineRunAggregatesItsDisposals(t *testing.T) {
	var reports []error
	a, b := errors.New("session"), errors.New("plan")
	p := errors.New("after")
	engine := mustNewEngine(t,
		WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }),
		WithAfterRunHook(func(context.Context, error) error { panic(p) }),
		WithSessionCloseHook(func() error { return a }),
		WithPlanCloseHook(func() error { return b }),
	)
	defer engine.Close()
	if got := recoverFromRun(func() { _, _ = engine.Run(t.Context(), source.NewAnonymous("RETURN 1")) }); got != p {
		t.Fatalf("panic %v", got)
	}
	if len(reports) != 1 || !errors.Is(reports[0], a) || !errors.Is(reports[0], b) {
		t.Fatalf("reports=%v; count=%d", reports, len(reports))
	}
}

func TestOptionPanicUsesAppliedReporter(t *testing.T) {
	var reports []error
	e := errors.New("retirement")
	p := errors.New("option panic")
	f := captureCleanupFallback(t)
	got := recoverFromRun(func() {
		_, _ = New(
			WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }),
			func(c *config) error { return c.resources.Own(resource.Network, func() error { return e }) },
			func(*config) error { panic(p) },
		)
	})
	if got != p || len(*f) != 0 || len(reports) != 1 || !errors.Is(reports[0], e) {
		t.Fatalf("panic=%v reports=%v fallback=%v", got, reports, *f)
	}
}

func TestOutputConsumerPanic(t *testing.T) {
	var reports []error
	a, p := errors.New("session close"), errors.New("consumer")
	e := mustNewEngine(t, WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }), WithSessionCloseHook(func() error { return a }))
	defer e.Close()
	out, err := e.Run(t.Context(), source.NewAnonymous("RETURN 1"))
	if err != nil {
		t.Fatal(err)
	}
	got := recoverFromRun(func() { _ = out.Consume(t.Context(), func(context.Context, []byte) error { panic(p) }) })
	if got != p || len(reports) != 1 || !errors.Is(reports[0], a) || !errors.Is(out.Close(), a) {
		t.Fatalf("panic=%v reports=%v; replay=%v", got, reports, out.Close())
	}
}

func TestReturnedPrivateCleanupThenHookPanic(t *testing.T) {
	var reports []error
	fault := errors.New("release")
	p := errors.New("hook")
	src := &reporterSource{Array: runtime.NewArray(0), releaseErr: fault}
	e := mustNewEngine(t, WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }), WithAfterRunHook(func(context.Context, error) error { panic(p) }), WithFunctionsRegistrar(func(ns runtime.Namespace) {
		ns.Function().A0().Add("PROBE", func(ctx runtime.CallContext) (runtime.Value, error) {
			return runtime.None, runtime.ForEach(ctx, src, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil })
		})
	}))
	defer e.Close()
	got := recoverFromRun(func() { _, _ = e.Run(t.Context(), source.NewAnonymous("RETURN PROBE()")) })
	if got != p || src.closes != 1 || len(reports) != 1 || !errors.Is(reports[0], fault) {
		t.Fatalf("panic=%v closes=%d reports=%v", got, src.closes, reports)
	}
}

func TestBeforeRunPrivateFailureUsesAdmissionError(t *testing.T) {
	for _, configured := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "configured"}[configured], func(t *testing.T) {
			fallback := captureCleanupFallback(t)
			fault := errors.New("private close")
			payload := errors.New("read")
			probe := &reporterSource{Array: runtime.NewArray(0), readPanic: payload, releaseErr: fault}
			opts := []Option{WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
				if r := recoverFromRun(func() {
					_ = runtime.ForEach(ctx, probe, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil })
				}); r != payload {
					t.Fatalf("panic = %v", r)
				}
				return ctx, nil
			})}
			var reports []error
			if configured {
				opts = append(opts, WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
			}
			engine := mustNewEngine(t, opts...)
			defer engine.Close()
			out, err := engine.Run(t.Context(), source.NewAnonymous("RETURN 1"))
			if out != nil || !errors.Is(err, fault) || probe.closes != 1 || len(*fallback) != 0 || len(reports) != 0 {
				t.Fatalf("output %v, error %v, attempts %d, reports %v / %v", out, err, probe.closes, *fallback, reports)
			}
		})
	}
}

func TestAfterHookCleanupSurvivesFollowingHookPanic(t *testing.T) {
	p, a := errors.New("after-work panic"), errors.New("release")
	src := &reporterSource{Array: runtime.NewArray(0), releaseErr: a}
	var reports []error
	e := mustNewEngine(t, WithCleanupErrorReporter(func(e error) { reports = append(reports, e) }), WithAfterRunHook(func(context.Context, error) error { panic(p) }),
		WithAfterRunHook(func(ctx context.Context, _ error) error {
			return runtime.ForEach(ctx, src, func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error) { return true, nil })
		}))
	defer e.Close()
	got := recoverFromRun(func() { _, _ = e.Run(t.Context(), source.NewAnonymous("RETURN 1")) })
	if got != p || src.closes != 1 || len(reports) != 1 || !errors.Is(reports[0], a) {
		t.Fatalf("panic=%v physical=%d reports=%v", got, src.closes, reports)
	}
}
