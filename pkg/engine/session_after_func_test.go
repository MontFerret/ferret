package engine

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/debugger"
	"github.com/MontFerret/ferret/v2/pkg/encoding"
	encodingjson "github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

type (
	observedAfterFuncContext struct {
		context.Context
		registered atomic.Int32
	}

	afterFuncProbeCodec struct {
		encoding.Codec
		observe func(context.Context)
	}
)

func (c *observedAfterFuncContext) AfterFunc(f func()) func() bool {
	c.registered.Add(1)

	return context.AfterFunc(c.Context, f)
}

func (c afterFuncProbeCodec) EncodeWith() encoding.EncoderConfigurer {
	return c.Codec.EncodeWith().PreHook(func(ctx context.Context, _ runtime.Value) error {
		c.observe(ctx)

		return nil
	})
}

func TestRunAfterFuncSurvivesExecutionAndMaterialization(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "debug"}[debug], func(t *testing.T) {
			type key struct{}
			deadline := time.Now().Add(time.Hour)
			bounded, stopDeadline := context.WithDeadline(t.Context(), deadline)
			defer stopDeadline()
			callerContext, cancelCaller := context.WithCancelCause(context.WithValue(bounded, key{}, "caller"))
			defer cancelCaller(nil)
			caller := &observedAfterFuncContext{Context: callerContext}
			replacementContext, cancelReplacement := context.WithCancelCause(context.WithValue(bounded, key{}, "replacement"))
			defer cancelReplacement(nil)
			replacement := &observedAfterFuncContext{Context: replacementContext}

			type pendingCallback struct {
				want  error
				cause <-chan error
				stage string
			}
			var pending []pendingCallback
			var observed []string
			callerCause, replacementCause := errors.New("caller cancellation"), errors.New("replacement cancellation")
			observe := func(stage string, ctx context.Context, value string, cause error) {
				t.Helper()
				observed = append(observed, stage)
				gotDeadline, hasDeadline := ctx.Deadline()
				if ctx.Value(key{}) != value || !hasDeadline || !gotDeadline.Equal(deadline) || ctx.Done() == nil || ctx.Err() != nil {
					t.Errorf("%s: unexpected value, deadline or cancellation from %T", stage, ctx)
				}
				hook, ok := ctx.(interface{ AfterFunc(func()) func() bool })
				if !ok {
					t.Errorf("%s: %T lost optional AfterFunc", stage, ctx)
					return
				}
				stop := hook.AfterFunc(func() { t.Errorf("%s: stopped callback fired", stage) })
				if !stop() || stop() {
					t.Errorf("%s: expected exactly one successful stop", stage)
				}
				fired := make(chan error, 1)
				hook.AfterFunc(func() { fired <- context.Cause(ctx) })
				pending = append(pending, pendingCallback{stage: stage, cause: fired, want: cause})
			}

			runCause := error(replacementCause)
			if debug {
				// Completion ends the resume command's cancellation lifetime.
				runCause = context.Canceled
			}

			codec := afterFuncProbeCodec{Codec: encodingjson.Default, observe: func(ctx context.Context) {
				if debug {
					observe("codec", ctx, "replacement", runCause)
				} else {
					observe("codec", ctx, "caller", callerCause)
				}
			}}
			eng := mustNewEngine(t, WithEncodingCodec(codec.ContentType(), codec),
				WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
					observe("caller hook", ctx, "caller", callerCause)
					return replacement, nil
				}),
				WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
					observe("replacement hook", ctx, "replacement", replacementCause)
					return ctx, nil
				}),
				WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
					observe("chained hook", ctx, "replacement", replacementCause)
					return ctx, nil
				}),
				WithAfterRunHook(func(ctx context.Context, err error) error {
					if err != nil {
						t.Errorf("after-run error: %v", err)
					}
					observe("after hook", ctx, "replacement", replacementCause)
					return nil
				}),
				WithFunctionsRegistrar(func(ns runtime.Namespace) {
					ns.Function().A0().Add("READ_CTX", func(ctx runtime.CallContext) (runtime.Value, error) {
						observe("host execution", ctx, "replacement", runCause)
						return runtime.Int(42), nil
					})
				}))
			defer eng.Close()

			if debug {
				plan, err := eng.CompileDebug(t.Context(), source.NewAnonymous("RETURN READ_CTX()"))
				if err != nil {
					t.Fatal(err)
				}
				defer plan.Close()
				session, err := plan.NewDebugSession(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				defer session.Close()
				if _, err = session.Start(caller); err != nil {
					t.Fatal(err)
				}
				event, err := session.Continue(t.Context())
				if err != nil || event == nil || event.Reason != debugger.ReasonCompleted || event.Output == nil || string(event.Output.Data) != "42" {
					t.Fatalf("event=%+v error=%v", event, err)
				}
			} else {
				output, err := eng.Run(caller, source.NewAnonymous("RETURN READ_CTX()"))
				if err != nil {
					t.Fatal(err)
				}
				content, err := output.Collect(caller)
				if err != nil || content == nil || string(content.Data) != "42" {
					t.Fatalf("content=%+v error=%v", content, err)
				}
			}

			cancelCaller(callerCause)
			cancelReplacement(replacementCause)
			for _, callback := range pending {
				select {
				case got := <-callback.cause:
					if got != callback.want {
						t.Errorf("%s: cause=%v, want %v", callback.stage, got, callback.want)
					}
				case <-time.After(3 * time.Second):
					t.Errorf("%s: cancellation callback did not run", callback.stage)
				}
			}
			if len(observed) != 6 || caller.registered.Load() < 2 || replacement.registered.Load() < 4 {
				t.Fatalf("stages=%v parent registrations=(%d,%d)", observed, caller.registered.Load(), replacement.registered.Load())
			}
		})
	}
}
