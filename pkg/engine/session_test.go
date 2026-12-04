package engine

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goccy/go-json"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

func TestSessionRunReturnsBeforeHookError(t *testing.T) {
	t.Parallel()

	beforeErr := errors.New("before run failed")
	afterCalled := false

	eng := mustNewEngine(t,
		WithBeforeRunHook(func(ctx context.Context) (context.Context, error) {
			return ctx, beforeErr
		}),
		WithAfterRunHook(func(context.Context, error) error {
			afterCalled = true
			return nil
		}),
	)
	plan := mustCompilePlan(t, eng, coverageValidQuery)
	session := mustNewSession(t, plan)

	result, err := collectSession(session, context.Background())
	if err == nil {
		t.Fatal("expected session run to fail on before run hook error")
	}

	if result != nil {
		t.Fatal("expected nil result when before run hook fails")
	}

	if !errors.Is(err, beforeErr) {
		t.Fatalf("expected before run hook error to be preserved, got: %v", err)
	}

	if !strings.Contains(err.Error(), "before run hooks") {
		t.Fatalf("expected before run hooks label, got: %v", err)
	}

	if afterCalled {
		t.Fatal("after run hooks must not run when before run hook fails")
	}
}

func TestSessionRunReturnsAfterHookErrorOnSuccess(t *testing.T) {
	t.Parallel()

	afterErr := errors.New("after run failed")
	var seenRunErr error

	eng := mustNewEngine(t, WithAfterRunHook(func(_ context.Context, err error) error {
		seenRunErr = err
		return afterErr
	}))
	plan := mustCompilePlan(t, eng, coverageValidQuery)
	session := mustNewSession(t, plan)

	result, err := collectSession(session, context.Background())
	if err == nil {
		t.Fatal("expected session run to fail when after run hook fails")
	}

	if result == nil || result.Metadata.ContentType != "application/json" || string(result.Data) != "1" {
		t.Fatalf("expected successful encoded output with after run failure, got %+v", result)
	}

	if seenRunErr != nil {
		t.Fatalf("expected after hook to receive nil run error, got: %v", seenRunErr)
	}

	if !errors.Is(err, afterErr) {
		t.Fatalf("expected returned error to include after hook error, got: %v", err)
	}

	if !strings.Contains(err.Error(), "after run hooks") {
		t.Fatalf("expected after run hooks label, got: %v", err)
	}
}

func TestSessionRunReturnsVMError(t *testing.T) {
	t.Parallel()

	vmErr := errors.New("vm run failed")
	eng := mustNewEngine(t, WithFunctionsRegistrar(func(ns runtime.Namespace) {
		ns.Function().A0().Add("SESSION_FAIL_FN", func(runtime.CallContext) (runtime.Value, error) {
			return runtime.None, vmErr
		})
	}))
	plan := mustCompilePlan(t, eng, "RETURN SESSION_FAIL_FN()")
	session := mustNewSession(t, plan)

	result, err := collectSession(session, context.Background())
	if err == nil {
		t.Fatal("expected session run to fail when VM returns error")
	}

	if result != nil {
		t.Fatal("expected nil result when VM returns error")
	}

	if !errors.Is(err, vmErr) {
		t.Fatalf("expected VM error to be preserved, got: %v", err)
	}

	if strings.Contains(err.Error(), "after run hooks") {
		t.Fatalf("did not expect after run hooks label when no after hooks fail, got: %v", err)
	}
}

func TestSessionRunJoinsVMAndAfterHookErrors(t *testing.T) {
	t.Parallel()

	vmErr := errors.New("vm run failed")
	afterErr := errors.New("after run failed")
	var seenRunErr error

	eng := mustNewEngine(t,
		WithFunctionsRegistrar(func(ns runtime.Namespace) {
			ns.Function().A0().Add("SESSION_FAIL_FN_JOIN", func(runtime.CallContext) (runtime.Value, error) {
				return runtime.None, vmErr
			})
		}),
		WithAfterRunHook(func(_ context.Context, err error) error {
			seenRunErr = err
			return afterErr
		}),
	)
	plan := mustCompilePlan(t, eng, "RETURN SESSION_FAIL_FN_JOIN()")
	session := mustNewSession(t, plan)

	result, err := collectSession(session, context.Background())
	if err == nil {
		t.Fatal("expected session run to fail when VM and after hook fail")
	}

	if result != nil {
		t.Fatal("expected nil result when VM and after hook fail")
	}

	if seenRunErr == nil {
		t.Fatal("expected after hook to receive VM run error")
	}

	if !errors.Is(err, afterErr) {
		t.Fatalf("expected returned error to include after hook error, got: %v", err)
	}

	if !errors.Is(err, vmErr) {
		t.Fatalf("expected returned error to include VM error, got: %v", err)
	}

	if !strings.Contains(err.Error(), "after run hooks") {
		t.Fatalf("expected joined error to include after run hooks label, got: %v", err)
	}
}

func TestSessionClose(t *testing.T) {
	t.Parallel()

	eng := mustNewEngine(t)
	plan := mustCompilePlan(t, eng, coverageValidQuery)
	session := mustNewSession(t, plan)

	if err := session.Close(); err != nil {
		t.Fatalf("expected session close without hooks to succeed, got: %v", err)
	}

	closeErr := errors.New("session close failed")
	eng = mustNewEngine(t, WithSessionCloseHook(func() error {
		return closeErr
	}))
	plan = mustCompilePlan(t, eng, coverageValidQuery)
	session = mustNewSession(t, plan)

	err := session.Close()
	if err == nil {
		t.Fatal("expected session close to fail when close hook fails")
	}

	if !errors.Is(err, closeErr) {
		t.Fatalf("expected close error to include session close hook error, got: %v", err)
	}

	if !strings.Contains(err.Error(), "close hooks") {
		t.Fatalf("expected close hooks label, got: %v", err)
	}
}

func TestSessionCloseIsIdempotentAndReturnsSameError(t *testing.T) {
	t.Parallel()

	var closeCalls atomic.Int32
	closeErr := errors.New("session close failed")

	eng := mustNewEngine(t, WithSessionCloseHook(func() error {
		closeCalls.Add(1)
		return closeErr
	}))
	plan := mustCompilePlan(t, eng, coverageValidQuery)
	session := mustNewSession(t, plan)

	firstErr := session.Close()
	secondErr := session.Close()

	if firstErr == nil {
		t.Fatal("expected first close to fail when close hook fails")
	}

	if secondErr == nil {
		t.Fatal("expected repeated close to return the stored close error")
	}

	if !errors.Is(firstErr, closeErr) {
		t.Fatalf("expected first close error to include hook error, got: %v", firstErr)
	}

	if !errors.Is(secondErr, closeErr) {
		t.Fatalf("expected repeated close error to include hook error, got: %v", secondErr)
	}

	if firstErr != secondErr {
		t.Fatalf("expected repeated close to return the same error instance, got %v and %v", firstErr, secondErr)
	}

	if got := closeCalls.Load(); got != 1 {
		t.Fatalf("expected close hook to run once, got %d", got)
	}
}

func TestSessionCloseRejectsRunsBeforeCloseHooks(t *testing.T) {
	var session *Session
	hooks := 0
	engine := mustNewEngine(t, WithSessionCloseHook(func() error {
		hooks++
		output, err := collectSession(session, t.Context())
		if output != nil || !errors.Is(err, runtime.ErrInvalidOperation) {
			t.Errorf("close hook observed an open session: output=%v error=%v", output, err)
		}

		return nil
	}))
	plan := mustCompilePlan(t, engine, coverageValidQuery)
	session = mustNewSession(t, plan)

	if err := session.Close(); err != nil || hooks != 1 {
		t.Fatalf("close=%v hooks=%d", err, hooks)
	}
}

func TestSessionCloseIsConcurrentSafe(t *testing.T) {
	t.Parallel()

	var closeCalls atomic.Int32
	closeErr := errors.New("session close failed")

	eng := mustNewEngine(t,
		WithMaxActiveSessions(1),
		WithMaxIdleVMsPerPlan(1),
		WithSessionCloseHook(func() error {
			closeCalls.Add(1)
			return closeErr
		}),
	)
	plan := mustCompilePlan(t, eng, coverageValidQuery)
	defer func() {
		_ = plan.Close()
	}()

	session := mustNewSession(t, plan)

	const callers = 8

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, callers)

	for i := 0; i < callers; i++ {
		wg.Add(1)

		go func(idx int) {
			defer wg.Done()
			<-start
			errs[idx] = session.Close()
		}(i)
	}

	close(start)
	wg.Wait()

	for i, err := range errs {
		if err == nil {
			t.Fatalf("expected close caller %d to receive stored close error", i)
		}

		if !errors.Is(err, closeErr) {
			t.Fatalf("expected close caller %d to receive hook error, got: %v", i, err)
		}

		if err != errs[0] {
			t.Fatalf("expected all concurrent close calls to return the same error instance")
		}
	}

	if got := closeCalls.Load(); got != 1 {
		t.Fatalf("expected close hook to run once, got %d", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	nextSession, err := plan.NewSession(ctx)
	if err != nil {
		t.Fatalf("expected limiter permit to be released after concurrent close, got: %v", err)
	}
	defer func() {
		_ = nextSession.Close()
	}()
}

func TestSessionCloseAfterPlanCloseReleasesLimiter(t *testing.T) {
	t.Parallel()

	eng := mustNewEngine(t, WithMaxActiveSessions(1), WithMaxIdleVMsPerPlan(1))
	plan := mustCompilePlan(t, eng, coverageValidQuery)
	session := mustNewSession(t, plan)

	if err := plan.Close(); err != nil {
		t.Fatalf("expected plan close to succeed with active session, got: %v", err)
	}

	if err := session.Close(); err != nil {
		t.Fatalf("expected session close after plan close to succeed, got: %v", err)
	}

	nextPlan := mustCompilePlan(t, eng, coverageValidQuery)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	nextSession, err := nextPlan.NewSession(ctx)
	if err != nil {
		t.Fatalf("expected limiter permit to be released after closing the orphaned session, got: %v", err)
	}

	defer func() {
		_ = nextSession.Close()
		_ = nextPlan.Close()
	}()
}

func TestSessionParams(t *testing.T) {
	t.Parallel()

	eng, err := New(WithParams(map[string]any{
		"param1": 1,
	}))

	if err != nil {
		t.Fatalf("expected New to succeed with valid params, got: %v", err)
	}

	if eng == nil {
		t.Fatal("expected engine to be non-nil on successful construction")
	}

	out, err := collectEngine(eng,
		context.Background(),
		source.NewAnonymous("RETURN @param1 + @param2"),
		WithSessionParams(map[string]any{
			"param2": 2,
		}),
	)

	if err != nil {
		t.Fatalf("expected run to succeed, got: %v", err)
	}

	var result int

	if err := json.Unmarshal(out.Data, &result); err != nil {
		t.Fatalf("expected result to be an integer, got: %v", err)
	}

	if result != 3 {
		t.Fatalf("expected run to return 3, got: %d", result)
	}
}

func TestSessionParam(t *testing.T) {
	t.Parallel()

	eng, err := New(WithParam("param1", 1))

	if err != nil {
		t.Fatalf("expected New to succeed with valid params, got: %v", err)
	}

	if eng == nil {
		t.Fatal("expected engine to be non-nil on successful construction")
	}

	out, err := collectEngine(eng, context.Background(), source.NewAnonymous("RETURN @param1 + @param2"), WithSessionParam("param2", 2))

	if err != nil {
		t.Fatalf("expected run to succeed, got: %v", err)
	}

	var result int

	if err := json.Unmarshal(out.Data, &result); err != nil {
		t.Fatalf("expected result to be an integer, got: %v", err)
	}

	if result != 3 {
		t.Fatalf("expected run to return 3, got: %d", result)
	}
}

func TestSessionRuntimeParams(t *testing.T) {
	t.Parallel()

	rtp, err := runtime.NewParamsFrom(map[string]any{
		"param1": 1,
	})

	if err != nil {
		t.Fatalf("expected runtime.NewParamsFrom to succeed, got: %v", err)
	}

	eng, err := New(WithRuntimeParams(rtp))

	if err != nil {
		t.Fatalf("expected New to succeed with valid params, got: %v", err)
	}

	if eng == nil {
		t.Fatal("expected engine to be non-nil on successful construction")
	}

	sessionParams, err := runtime.NewParamsFrom(map[string]any{
		"param2": 2,
	})

	if err != nil {
		t.Fatalf("expected runtime.NewParamsFrom to succeed, got: %v", err)
	}

	out, err := collectEngine(eng, context.Background(), source.NewAnonymous("RETURN @param1 + @param2"), WithSessionRuntimeParams(sessionParams))

	if err != nil {
		t.Fatalf("expected run to succeed, got: %v", err)
	}

	var result int

	if err := json.Unmarshal(out.Data, &result); err != nil {
		t.Fatalf("expected result to be an integer, got: %v", err)
	}

	if result != 3 {
		t.Fatalf("expected run to return 3, got: %d", result)
	}
}

func TestSessionRuntimeParam(t *testing.T) {
	t.Parallel()

	eng, err := New(WithRuntimeParam("param1", runtime.NewInt(1)))

	if err != nil {
		t.Fatalf("expected New to succeed with valid params, got: %v", err)
	}

	if eng == nil {
		t.Fatal("expected engine to be non-nil on successful construction")
	}

	out, err := collectEngine(eng, context.Background(), source.NewAnonymous("RETURN @param1 + @param2"), WithSessionRuntimeParam("param2", runtime.NewInt(2)))

	if err != nil {
		t.Fatalf("expected run to succeed, got: %v", err)
	}

	var result int

	if err := json.Unmarshal(out.Data, &result); err != nil {
		t.Fatalf("expected result to be an integer, got: %v", err)
	}

	if result != 3 {
		t.Fatalf("expected run to return 3, got: %d", result)
	}
}

func TestAfterRunFailureReleasesProducedResource(t *testing.T) {
	resource := newTrackingJSONCloser("owned", `42`)
	cleanupErr, hookErr := errors.New("resource cleanup"), errors.New("after hook")
	resource.closeErr = cleanupErr
	engine := mustNewEngine(t,
		WithFunctionsRegistrar(func(ns runtime.Namespace) {
			ns.Function().A0().Add("OWNED_RESULT", func(runtime.CallContext) (runtime.Value, error) { return resource, nil })
		}),
		WithAfterRunHook(func(context.Context, error) error { return hookErr }),
	)
	t.Cleanup(func() { _ = engine.Close() })
	plan := mustCompilePlan(t, engine, "RETURN OWNED_RESULT()")
	t.Cleanup(func() { _ = plan.Close() })
	session := mustNewSession(t, plan)
	t.Cleanup(func() { _ = session.Close() })

	_, err := collectSession(session, t.Context())
	if !errors.Is(err, hookErr) || !errors.Is(err, cleanupErr) || resource.closed != 1 {
		t.Fatalf("err=%v resource closes=%d", err, resource.closed)
	}
}
