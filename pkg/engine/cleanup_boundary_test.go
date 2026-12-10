package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/engine/internal/resource"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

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
