package vm_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// forEachCleanupCase runs fn for every host surface at every optimization
// level under both panic policies.
func forEachCleanupCase(t *testing.T, fn func(t *testing.T, run cleanupRunner, policy vm.PanicPolicy)) {
	t.Helper()

	for _, surface := range cleanupSurfaces() {
		for levelName, level := range cleanupLevels() {
			for policyName, policy := range cleanupPolicies() {
				t.Run(surface.name+"/"+levelName+"/"+policyName, func(t *testing.T) {
					fn(t, func(ctx context.Context, fault *cleanupFault) cleanupRun {
						return runCleanupSurface(t, ctx, surface, level, policy, surface.subject(newFaultList(fault)))
					}, policy)
				})
			}
		}
	}
}

// A private traversal inside host code panics and its release then fails. The
// release failure has no return path of its own, so it follows the panic to
// the VM boundary: the recovering policy returns it joined after the fault,
// and the propagating policy reports it once and rethrows the same payload.
// The cursor is released exactly once either way.
func TestRawVMPrivateCleanupFailureFollowsAPanicToTheBoundary(t *testing.T) {
	forEachCleanupCase(t, func(t *testing.T, run cleanupRunner, policy vm.PanicPolicy) {
		payload, releaseErr := errors.New("read panicked"), errors.New("release failed")
		fault := &cleanupFault{readPanic: payload, releaseErr: releaseErr}
		got := run(context.Background(), fault)

		if fault.opens != 1 || fault.closes != 1 {
			t.Fatalf("opens=%d closes=%d, want one open and one release attempt", fault.opens, fault.closes)
		}

		if got.log != "" {
			t.Fatalf("fallback logger received %q with a reporter configured", got.log)
		}

		if policy == vm.PanicRecover {
			if got.recovered != nil {
				t.Fatalf("recovering policy propagated %v", got.recovered)
			}

			if got.err == nil || !strings.Contains(got.err.Error(), "unexpected runtime panic") {
				t.Fatalf("run error = %v, want the recovered panic as the outcome", got.err)
			}

			if !errors.Is(got.err, releaseErr) {
				t.Fatalf("run error = %v, want the release failure joined", got.err)
			}

			if len(got.reported) != 0 {
				t.Fatalf("returned failure was also reported: %v", got.reported)
			}

			return
		}

		if got.recovered != payload {
			t.Fatalf("recovered %v, want the original payload", got.recovered)
		}

		if len(got.reported) != 1 || leafIndex(got.reported[0], releaseErr) < 0 {
			t.Fatalf("reported %v, want the release failure once", got.reported)
		}
	})
}

// A private traversal that returns an error and then fails its release
// returns both, the traversal error first. Nothing is reported, because the
// run's error result carries the failure.
func TestRawVMReturnedCleanupFailureIsNotReported(t *testing.T) {
	forEachCleanupCase(t, func(t *testing.T, run cleanupRunner, _ vm.PanicPolicy) {
		readErr, releaseErr := errors.New("read failed"), errors.New("release failed")
		fault := &cleanupFault{readErr: readErr, releaseErr: releaseErr}
		got := run(context.Background(), fault)

		if got.recovered != nil {
			t.Fatalf("returned errors propagated a panic: %v", got.recovered)
		}

		primary, secondary := leafIndex(got.err, readErr), leafIndex(got.err, releaseErr)
		if primary < 0 || secondary <= primary {
			t.Fatalf("run error = %v, want the read error followed by the release error", got.err)
		}

		if len(got.reported) != 0 || got.log != "" {
			t.Fatalf("returned failure was also reported: %v %q", got.reported, got.log)
		}

		if fault.closes != 1 {
			t.Fatalf("closes=%d, want one release attempt", fault.closes)
		}
	})
}

// A release that panics after a clean traversal is a cleanup-only panic. It
// reaches an error-returning boundary, so both panic policies return it as a
// structured cleanup error with its payload instead of an execution panic.
func TestRawVMCleanupOnlyPanicIsReturnedUnderBothPolicies(t *testing.T) {
	forEachCleanupCase(t, func(t *testing.T, run cleanupRunner, _ vm.PanicPolicy) {
		payload := errors.New("release panicked")
		fault := &cleanupFault{releasePanic: payload}
		got := run(context.Background(), fault)

		if got.recovered != nil {
			t.Fatalf("cleanup-only panic propagated: %v", got.recovered)
		}

		var cleanupPanic *runtime.CleanupPanic
		if !errors.As(got.err, &cleanupPanic) || cleanupPanic.Payload != payload || len(cleanupPanic.Stack) == 0 {
			t.Fatalf("run error = %v, want the structured cleanup panic with its payload and stack", got.err)
		}

		if strings.Contains(got.err.Error(), "unexpected runtime panic") {
			t.Fatalf("cleanup panic was presented as an execution panic: %v", got.err)
		}

		if len(got.reported) != 0 || got.log != "" || fault.closes != 1 {
			t.Fatalf("reported=%v log=%q closes=%d", got.reported, got.log, fault.closes)
		}
	})
}

// Cancellation with a caller-supplied cause stays the primary outcome when
// the canceled traversal's release fails. The release failure follows it and
// the cause is still the caller's.
func TestRawVMCancellationStaysAheadOfCleanupFailure(t *testing.T) {
	forEachCleanupCase(t, func(t *testing.T, run cleanupRunner, _ vm.PanicPolicy) {
		cause, releaseErr := errors.New("caller stopped"), errors.New("release failed")
		ctx, cancel := context.WithCancelCause(context.Background())
		defer cancel(nil)

		fault := &cleanupFault{cancel: func() { cancel(cause) }, releaseErr: releaseErr}
		got := run(ctx, fault)

		if got.recovered != nil {
			t.Fatalf("cancellation propagated a panic: %v", got.recovered)
		}

		if !errors.Is(got.err, context.Canceled) || !errors.Is(got.err, cause) || !errors.Is(got.err, releaseErr) {
			t.Fatalf("run error = %v, want cancellation and the release failure", got.err)
		}

		if canceled, release := leafIndex(got.err, context.Canceled), leafIndex(got.err, releaseErr); canceled < 0 || release <= canceled {
			t.Fatalf("run error = %v, want cancellation ahead of the release failure", got.err)
		}

		if context.Cause(ctx) != cause {
			t.Fatalf("cause = %v, want the caller's", context.Cause(ctx))
		}

		if len(got.reported) != 0 || got.log != "" || fault.closes != 1 {
			t.Fatalf("reported=%v log=%q closes=%d", got.reported, got.log, fault.closes)
		}
	})
}

// functionSurface is the host-function surface, used where one surface is
// enough to show a routing rule.
func functionSurface() cleanupSurface { return cleanupSurfaces()[0] }

// Without a reporter the diagnostic of a propagating panic goes to the
// standard Go logger, and the panic keeps its payload.
func TestRawVMCleanupFailureFallsBackToTheStandardLogger(t *testing.T) {
	for levelName, level := range cleanupLevels() {
		t.Run(levelName, func(t *testing.T) {
			payload, releaseErr := errors.New("read panicked"), errors.New("release failed for fallback")
			fault := &cleanupFault{readPanic: payload, releaseErr: releaseErr}
			surface := functionSurface()
			output := captureStandardLog(t)
			instance := newCleanupVM(t, surface.query, level, vm.WithPanicPolicy(vm.PanicPropagate))

			recovered, err := runGuarded(context.Background(), instance, cleanupEnv(t, surface.subject(newFaultList(fault))))
			if recovered != payload || err != nil {
				t.Fatalf("recovered %v, err %v; want the original payload", recovered, err)
			}

			if got := output.String(); strings.Count(got, releaseErr.Error()) != 1 || !strings.Contains(got, "cleanup failure") {
				t.Fatalf("fallback logger received %q, want the release failure once", got)
			}
		})
	}
}

// A reporter that panics cannot replace the run's outcome. The propagating
// panic keeps its payload and the diagnostic the reporter lost goes to the
// standard logger once.
func TestRawVMPanickingReporterKeepsTheOutcome(t *testing.T) {
	payload, releaseErr := errors.New("read panicked"), errors.New("release failed for panicking reporter")
	fault := &cleanupFault{readPanic: payload, releaseErr: releaseErr}
	surface := functionSurface()
	output := captureStandardLog(t)
	calls := 0
	instance := newCleanupVM(t, surface.query, compilerFull(),
		vm.WithPanicPolicy(vm.PanicPropagate),
		vm.WithCleanupErrorReporter(func(error) {
			calls++

			panic("reporter panicked")
		}),
	)

	recovered, err := runGuarded(context.Background(), instance, cleanupEnv(t, surface.subject(newFaultList(fault))))
	if recovered != payload || err != nil {
		t.Fatalf("recovered %v, err %v; want the original payload", recovered, err)
	}

	if got := output.String(); calls != 1 || strings.Count(got, releaseErr.Error()) != 1 {
		t.Fatalf("reporter calls = %d, fallback = %q; want one call and the diagnostic once", calls, got)
	}
}

// Two releases that fail with the same error are two cleanup events. Both
// reach the reporter in one joined error, in attempt order, and are not
// collapsed because they compare equal.
func TestRawVMReportsEveryOccurrenceOfOneCleanupError(t *testing.T) {
	for policyName, policy := range cleanupPolicies() {
		t.Run(policyName, func(t *testing.T) {
			payload, releaseErr := errors.New("read panicked"), errors.New("release failed")
			outer := &cleanupFault{releaseErr: releaseErr}
			inner := &cleanupFault{readPanic: payload, releaseErr: releaseErr}

			// The outer traversal yields one item and reads the inner list
			// for it; the inner read panics through both.
			outerList := newFaultList(outer)
			outerList.yield = true

			surface := functionSurface()
			subject := &surfaceProbe{source: outerList, inner: newFaultList(inner)}
			got := runCleanupSurface(t, context.Background(), surface, compilerFull(), policy, subject)

			if outer.closes != 1 || inner.closes != 1 {
				t.Fatalf("outer closes=%d inner closes=%d, want one each", outer.closes, inner.closes)
			}

			carrier := got.err
			if policy == vm.PanicPropagate {
				if got.recovered != payload || len(got.reported) != 1 {
					t.Fatalf("recovered %v, reported %v", got.recovered, got.reported)
				}

				carrier = got.reported[0]
			} else if len(got.reported) != 0 {
				t.Fatalf("returned failures were also reported: %v", got.reported)
			}

			occurrences := 0

			for _, leaf := range errorLeaves(carrier) {
				if leaf == releaseErr {
					occurrences++
				}
			}

			if occurrences != 2 {
				t.Fatalf("%v carries the release error %d times, want both occurrences", carrier, occurrences)
			}
		})
	}
}

// A run that has no cleanup failure reports nothing, whether it succeeds,
// returns an error or panics, and a failure reported by one run does not
// reach the next run of the same VM.
func TestRawVMReportsNothingWithoutACleanupFailure(t *testing.T) {
	for levelName, level := range cleanupLevels() {
		for policyName, policy := range cleanupPolicies() {
			t.Run(levelName+"/"+policyName, func(t *testing.T) {
				var reported []error

				payload, readErr, releaseErr := errors.New("read panicked"), errors.New("read failed"), errors.New("release failed")
				surface := functionSurface()
				output := captureStandardLog(t)
				instance := newCleanupVM(t, surface.query, level,
					vm.WithPanicPolicy(policy),
					vm.WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }),
				)

				run := func(fault *cleanupFault) (any, error) {
					return runGuarded(context.Background(), instance, cleanupEnv(t, surface.subject(newFaultList(fault))))
				}

				if recovered, err := run(&cleanupFault{}); recovered != nil || err != nil {
					t.Fatalf("clean run: recovered %v, err %v", recovered, err)
				}

				if _, err := run(&cleanupFault{readErr: readErr}); !errors.Is(err, readErr) {
					t.Fatalf("failing run = %v, want the read error", err)
				}

				if recovered, err := run(&cleanupFault{readPanic: payload}); policy == vm.PanicPropagate && recovered != payload ||
					policy == vm.PanicRecover && err == nil {
					t.Fatalf("panicking run: recovered %v, err %v", recovered, err)
				}

				if len(reported) != 0 || output.Len() != 0 {
					t.Fatalf("reported %v, logged %q without a cleanup failure", reported, output.String())
				}

				// One failing run, then a clean one on the same VM.
				_, failed := run(&cleanupFault{readPanic: payload, releaseErr: releaseErr})
				before := len(reported)

				if policy == vm.PanicRecover && !errors.Is(failed, releaseErr) || policy == vm.PanicPropagate && before != 1 {
					t.Fatalf("failing run: err %v, reported %v", failed, reported)
				}

				if recovered, err := run(&cleanupFault{}); recovered != nil || err != nil {
					t.Fatalf("run after a cleanup failure: recovered %v, err %v", recovered, err)
				}

				if len(reported) != before || output.Len() != 0 {
					t.Fatalf("a later run received an earlier failure: %v %q", reported, output.String())
				}
			})
		}
	}
}

// The VM closes a stream it is done with. A stream whose close panics is a
// cleanup-only panic at that instruction: both panic policies return it as a
// structured cleanup error, and the stream is closed exactly once.
func TestRawVMStreamClosePanicIsACleanupError(t *testing.T) {
	const query = "LET obs = @src\nRETURN WAITFOR EVENT \"test\" IN obs"

	for levelName, level := range cleanupLevels() {
		for policyName, policy := range cleanupPolicies() {
			t.Run(levelName+"/"+policyName, func(t *testing.T) {
				payload := errors.New("close panicked")
				observable := &exhaustedObservable{closePanic: payload}
				got := runCleanupSurface(t, context.Background(), cleanupSurface{query: query}, level, policy, observable)

				if got.recovered != nil {
					t.Fatalf("cleanup-only panic propagated: %v", got.recovered)
				}

				var cleanupPanic *runtime.CleanupPanic
				if !errors.As(got.err, &cleanupPanic) || cleanupPanic.Payload != payload {
					t.Fatalf("run error = %v, want the structured cleanup panic", got.err)
				}

				if strings.Contains(got.err.Error(), "unexpected runtime panic") {
					t.Fatalf("cleanup panic was presented as an execution panic: %v", got.err)
				}

				if closes := observable.closes.Load(); closes != 1 || len(got.reported) != 0 || got.log != "" {
					t.Fatalf("closes=%d reported=%v log=%q", closes, got.reported, got.log)
				}
			})
		}
	}
}

// A grouped wait whose worker panicked while reading keeps that panic as the
// execution fault even though it surfaces while the group is being closed. A
// close that panics as well is secondary: joined after the recovered fault,
// or reported when the original read payload propagates.
func TestRawVMWorkerReadPanicStaysPrimaryOverClosePanic(t *testing.T) {
	const query = "LET source = @src\nRETURN WAITFOR EVENT ANY { \"panic\" IN source }"

	for levelName, level := range cleanupLevels() {
		for policyName, policy := range cleanupPolicies() {
			t.Run(levelName+"/"+policyName, func(t *testing.T) {
				observable := &panicPolicyObservable{readPanic: "read panic", closePanic: "close panic"}
				got := runCleanupSurface(t, context.Background(), cleanupSurface{query: query}, level, policy, observable)

				if closes := observable.closeCount.Load(); closes != 1 || got.log != "" {
					t.Fatalf("closes=%d log=%q, want one close and no fallback", closes, got.log)
				}

				var cleanupPanic *runtime.CleanupPanic

				if policy == vm.PanicRecover {
					if got.recovered != nil || got.err == nil {
						t.Fatalf("recovered %v, err %v", got.recovered, got.err)
					}

					if !strings.Contains(got.err.Error(), "unexpected runtime panic") {
						t.Fatalf("run error = %v, want the read panic as the outcome", got.err)
					}

					// One close attempt is one cleanup event: the fault, then
					// the close panic once.
					leaves := errorLeaves(got.err)
					if len(leaves) != 2 || !strings.Contains(leaves[0].Error(), "read panic") {
						t.Fatalf("run error leaves = %v, want the read panic then one close failure", leaves)
					}

					if !errors.As(leaves[1], &cleanupPanic) || cleanupPanic.Payload != "close panic" || len(got.reported) != 0 {
						t.Fatalf("run error = %v, reported %v; want the close panic joined", got.err, got.reported)
					}

					return
				}

				if got.recovered != "read panic" {
					t.Fatalf("recovered %v, want the read payload", got.recovered)
				}

				if len(got.reported) != 1 || len(errorLeaves(got.reported[0])) != 1 ||
					!errors.As(got.reported[0], &cleanupPanic) || cleanupPanic.Payload != "close panic" {
					t.Fatalf("reported %v, want the close panic once", got.reported)
				}
			})
		}
	}
}

// A worker's read panic that exists only once teardown closed its stream
// cannot become the outcome: the run already failed with its own error. Under
// both policies that error stays first and the fault follows it as a recovered
// runtime panic, not as a cleanup panic and not as a panic out of Run.
func TestRawVMWorkerFaultFoundAtTeardownFollowsThePrimaryError(t *testing.T) {
	const query = "LET source = @src\nRETURN WAITFOR EVENT ANY { \"late\" IN source }"

	for levelName, level := range cleanupLevels() {
		for policyName, policy := range cleanupPolicies() {
			t.Run(levelName+"/"+policyName, func(t *testing.T) {
				cause := errors.New("stopped by the caller")
				observable := newLateFaultObservable()

				ctx, cancel := context.WithCancelCause(context.Background())
				defer cancel(nil)

				// Cancel once the worker is inside its read, so the run fails
				// first and the read panic happens during its teardown.
				canceled := make(chan struct{})

				go func() {
					defer close(canceled)

					select {
					case <-observable.stream.reading:
					case <-observable.stream.closed:
					}

					cancel(cause)
				}()

				got := runCleanupSurface(t, ctx, cleanupSurface{query: query}, level, policy, observable)

				if closes := observable.stream.closes.Load(); closes != 1 {
					t.Errorf("the run closed the stream %d times, want once", closes)
				}

				// Release the canceling goroutine whatever the run did.
				_ = observable.stream.Close()
				<-canceled

				if got.recovered != nil {
					t.Fatalf("the late fault left Run as a panic: %v", got.recovered)
				}

				if !errors.Is(got.err, context.Canceled) {
					t.Fatalf("run error = %v, want the cancellation first", got.err)
				}

				leaves := errorLeaves(got.err)
				if len(leaves) != 3 || !errors.Is(leaves[0], context.Canceled) || leaves[1] != cause ||
					!strings.Contains(leaves[2].Error(), "unexpected runtime panic: late read panic") {
					t.Fatalf("run error leaves = %v, want cancellation, caller cause, then recovered read panic", leaves)
				}

				var cleanupPanic *runtime.CleanupPanic
				if errors.As(got.err, &cleanupPanic) {
					t.Fatalf("the read panic was presented as a cleanup panic: %v", got.err)
				}

				if len(got.reported) != 0 || got.log != "" {
					t.Fatalf("reported %v, fallback %q; want the fault returned only", got.reported, got.log)
				}
			})
		}
	}
}

// A failed run tears down resources whose identity accessor panics by then.
// Teardown moves each closer under the key the run tracked it with, so the
// accessor is not consulted again: the run keeps its own error, every
// resource gets its one close attempt, and the VM stays usable.
func TestRawVMTeardownSurvivesAFaultingIdentityAccessor(t *testing.T) {
	const query = "LET a = OPEN_A()\nLET b = OPEN_B()\nRETURN FAIL(a, b)"

	for levelName, level := range cleanupLevels() {
		for policyName, policy := range cleanupPolicies() {
			t.Run(levelName+"/"+policyName, func(t *testing.T) {
				var (
					fault    atomic.Bool
					reported []error
				)

				runErr := errors.New("run failed")
				healthy := &ownedResource{id: 1}
				faulty := &ownedResource{id: 2, identityFault: &fault}
				output := captureStandardLog(t)

				instance := newCleanupVM(t, query, level, vm.WithPanicPolicy(policy),
					vm.WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }))

				env, err := vm.NewEnvironment([]vm.EnvironmentOption{
					vm.WithFunction("OPEN_A", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						return healthy, nil
					}),
					vm.WithFunction("OPEN_B", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						return faulty, nil
					}),
					vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						fault.Store(true)

						return runtime.None, runErr
					}),
				})
				if err != nil {
					t.Fatal(err)
				}

				recovered, gotErr := runGuarded(context.Background(), instance, env)
				if recovered != nil {
					t.Fatalf("teardown panicked out of Run: %v", recovered)
				}

				if !errors.Is(gotErr, runErr) {
					t.Fatalf("run error = %v, want the function's error", gotErr)
				}

				if healthy.closes.Load() != 1 || faulty.closes.Load() != 1 {
					t.Fatalf("closes: healthy %d, faulty %d; want one attempt each", healthy.closes.Load(), faulty.closes.Load())
				}

				if len(reported) != 0 || output.Len() != 0 {
					t.Fatalf("reported %v, fallback %q; want nothing beyond the returned error", reported, output.String())
				}

				fault.Store(false)

				if recovered, gotErr := runGuarded(context.Background(), instance, env); recovered != nil || !errors.Is(gotErr, runErr) {
					t.Fatalf("second run: panic %v, error %v", recovered, gotErr)
				}

				if healthy.closes.Load() != 2 || faulty.closes.Load() != 2 {
					t.Fatalf("closes after reuse: healthy %d, faulty %d; want two each", healthy.closes.Load(), faulty.closes.Load())
				}

				if err := instance.Close(); err != nil {
					t.Fatalf("VM close = %v", err)
				}
			})
		}
	}
}

// Each run's result owns what that run returned. Reusing the VM, closing it
// and closing the results in either order leaves every resource with exactly
// one close attempt, made by its own result. A result's close failure is
// returned once by that result and by nothing else.
func TestRawVMResultsStayIndependentAcrossReuseAndShutdown(t *testing.T) {
	for levelName, level := range cleanupLevels() {
		for _, vmFirst := range []bool{true, false} {
			name := levelName + "/results first"
			if vmFirst {
				name = levelName + "/vm first"
			}

			t.Run(name, func(t *testing.T) {
				firstErr, secondErr := errors.New("first close failed"), errors.New("second close failed")
				resources := []*ownedResource{{id: 1, closeErr: firstErr}, {id: 2, closeErr: secondErr}}
				opened := 0

				var reported []error

				program := newCleanupVM(t, `RETURN OPEN()`, level,
					vm.WithCleanupErrorReporter(func(err error) { reported = append(reported, err) }))
				output := captureStandardLog(t)

				env, err := vm.NewEnvironment([]vm.EnvironmentOption{
					vm.WithFunction("OPEN", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						opened++

						return resources[opened-1], nil
					}),
				})
				if err != nil {
					t.Fatal(err)
				}

				first, err := program.Run(context.Background(), env)
				if err != nil {
					t.Fatal(err)
				}

				second, err := program.Run(context.Background(), env)
				if err != nil {
					t.Fatal(err)
				}

				closeVM := func() {
					if err := program.Close(); err != nil {
						t.Fatalf("VM close = %v, want nil: the results own the resources", err)
					}

					if err := program.Close(); err != nil {
						t.Fatalf("repeated VM close = %v", err)
					}
				}

				if vmFirst {
					closeVM()

					if resources[0].closes.Load() != 0 || resources[1].closes.Load() != 0 {
						t.Fatal("closing the VM closed a detached result's resource")
					}
				}

				if err := second.Close(); !errors.Is(err, secondErr) || errors.Is(err, firstErr) {
					t.Fatalf("second result close = %v, want its own failure only", err)
				}

				if resources[0].closes.Load() != 0 {
					t.Fatal("closing one result closed the other result's resource")
				}

				if !vmFirst {
					closeVM()
				}

				if err := first.Close(); !errors.Is(err, firstErr) || errors.Is(err, secondErr) {
					t.Fatalf("first result close = %v, want its own failure only", err)
				}

				for _, result := range []*vm.Result{first, second} {
					if err := result.Close(); err != nil {
						t.Fatalf("repeated result close = %v, want nil", err)
					}
				}

				closeVM()

				if resources[0].closes.Load() != 1 || resources[1].closes.Load() != 1 {
					t.Fatalf("closes = %d and %d, want one each", resources[0].closes.Load(), resources[1].closes.Load())
				}

				if len(reported) != 0 || output.Len() != 0 {
					t.Fatalf("returned close failures were also reported: %v %q", reported, output.String())
				}
			})
		}
	}
}

// One panic unwinds through one hundred fresh cursors. The boundary must make
// its routing decision after every callback has had its attempt.
func TestRawVMDeepPrivateUnwind(t *testing.T) {
	for name, policy := range cleanupPolicies() {
		for mode, level := range cleanupLevels() {
			t.Run(name+"/"+mode, func(t *testing.T) {
				payload, sentinel := errors.New("read panic"), errors.New("release")
				var reports []error
				instance := newCleanupVM(t, "RETURN NEST()", level, vm.WithPanicPolicy(policy), vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
				fault := &cleanupFault{releaseErr: sentinel}
				source := newFaultList(fault)
				source.yield = true
				var visit func(context.Context, runtime.Value, runtime.Value) (runtime.Boolean, error)
				visit = func(ctx context.Context, _, _ runtime.Value) (runtime.Boolean, error) {
					if fault.opens == 100 {
						panic(payload)
					}
					return runtime.True, runtime.ForEach(ctx, source, visit)
				}
				env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("NEST", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
					return runtime.None, runtime.ForEach(ctx, source, visit)
				})})
				if err != nil {
					t.Fatal(err)
				}
				got, outcome := runGuarded(t.Context(), instance, env)
				if policy == vm.PanicPropagate {
					if got != payload || len(reports) != 1 {
						t.Fatalf("panic %v, reports %d", got, len(reports))
					}
					outcome = reports[0]
				} else if got != nil || len(reports) != 0 || outcome == nil || !strings.Contains(outcome.Error(), "unexpected runtime panic") {
					t.Fatalf("panic %v, reports %d, outcome %v", got, len(reports), outcome)
				}
				count := 0
				for _, e := range errorLeaves(outcome) {
					if e == sentinel {
						count++
					}
				}
				if count != 100 || fault.closes != 100 {
					t.Fatalf("occurrences %d, physical closes %d", count, fault.closes)
				}
			})
		}
	}
}

func TestProtectedRetryConsumesPrivateCleanupAtAttempt(t *testing.T) {
	for mode, level := range cleanupLevels() {
		for name, release := range map[string]error{"regular cleanup": errors.New("release"), "cleanup-only cancellation": context.Canceled} {
			t.Run(mode+"/"+name, func(t *testing.T) {
				var reports []error
				instance := newCleanupVM(t, "RETURN STEP() ON ERROR RETRY 1 OR RETURN NONE", level, vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
				payload := errors.New("read panic")
				fault := &cleanupFault{readPanic: payload, releaseErr: release}
				calls := 0
				env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (v runtime.Value, err error) {
					calls++
					if calls == 1 {
						defer func() {
							if r := recover(); r == payload {
								v, err = runtime.None, payload
							} else if r != nil {
								panic(r)
							}
						}()
						return runtime.None, (&surfaceProbe{source: newFaultList(fault)}).traverse(ctx)
					}
					return runtime.Int(42), nil
				})})
				if err != nil {
					t.Fatal(err)
				}
				result, err := instance.Run(t.Context(), env)
				if err != nil {
					t.Fatal(err)
				}
				defer result.Close()
				if result.Root() != runtime.Int(42) || calls != 2 || fault.closes != 1 || len(reports) != 0 {
					t.Fatalf("result=%v calls=%d closes=%d reports=%v", result.Root(), calls, fault.closes, reports)
				}
			})
		}
	}
}
