package vm_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

// A trigger failure that a rethrow handler carries past a failing subscription
// close is still one failed run: the trigger stays the work error, and the
// cleanup recorded before it is returned ahead of the close failure.
func TestEarlierHostCleanupSurvivesTriggerFailureWithFailingClose(t *testing.T) {
	const query = "FUNC boom(value) => FAIL(value)\nLET value = STEP()\nLET target = @target\n" +
		"RETURN WAITFOR EVENT \"test\" IN target TRIGGER boom(value)"

	for mode, level := range cleanupLevels() {
		t.Run(mode, func(t *testing.T) {
			trigger := errors.New("trigger failed")
			release := errors.New("earlier private release")
			closeErr := errors.New("subscription close failed")
			fault := &cleanupFault{readPanic: errors.New("handled read panic"), releaseErr: release}
			target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: closeErr}

			var reports []error
			instance := newCleanupVM(t, query, level,
				vm.WithCleanupErrorReporter(func(err error) { reports = append(reports, err) }))
			env := cleanupTestEnvironment(t,
				vm.WithParam("target", target),
				vm.WithFunction("STEP", func(ctx runtime.CallContext, _ ...runtime.Value) (runtime.Value, error) {
					recoverPrivateTraversal(t, ctx, fault)

					return runtime.Int(42), nil
				}),
				vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
					return runtime.None, trigger
				}))

			result, err := instance.Run(t.Context(), env)
			want := []error{trigger, release, closeErr}
			got := errorLeaves(err)
			if result != nil || !slices.Equal(got, want) || fault.closes != 1 || target.closeCalls != 1 || len(reports) != 0 {
				t.Fatalf("result=%v leaves=%v attempts=(%d,%d) reported=%v", result, got, fault.closes, target.closeCalls, reports)
			}

			var diagnostic *vm.RuntimeError
			if !errors.As(err, &diagnostic) || diagnostic.Message != trigger.Error() {
				t.Fatalf("want the trigger's diagnostic, got %v", err)
			}
		})
	}
}

// The close failure of a rethrow handler is cleanup of the failure it follows.
// It does not turn that failure into a cancellation of the run, so an
// enclosing fallback still recovers it.
func TestTriggerFailureStaysRecoverableWhenCloseReportsCancellation(t *testing.T) {
	const query = "FUNC boom() => FAIL()\nLET target = @target\n" +
		"RETURN WAITFOR EVENT \"test\" IN target TRIGGER boom() ON ERROR RETURN \"fallback\""

	for mode, level := range cleanupLevels() {
		for name, closeErr := range map[string]error{"canceled": context.Canceled, "deadline": context.DeadlineExceeded} {
			t.Run(mode+"/"+name, func(t *testing.T) {
				program, err := spec.Compile(query, level)
				if err != nil {
					t.Fatal(err)
				}

				target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: closeErr}
				out, err := spec.Run(program, vm.WithParam("target", target),
					vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						return runtime.None, errors.New("trigger failed")
					}))

				if err != nil || string(out) != `"fallback"` || target.closeCalls != 1 {
					t.Fatalf("out=%s err=%v close attempts=%d", out, err, target.closeCalls)
				}
			})
		}
	}
}
