package vm_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode/artifact"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

type (
	triggerCleanupTarget struct {
		*mock.TriggerObservable
		closeErr   error
		closeCalls int
	}

	triggerCleanupStream struct {
		runtime.Stream
		target *triggerCleanupTarget
	}
)

func (o *triggerCleanupTarget) Subscribe(ctx context.Context, sub runtime.Subscription) (runtime.Stream, error) {
	stream, err := o.TriggerObservable.Subscribe(ctx, sub)
	if err != nil {
		return nil, err
	}

	return &triggerCleanupStream{Stream: stream, target: o}, nil
}

func (s *triggerCleanupStream) Close() error {
	// Count attempts before the underlying mock coalesces repeated closes.
	s.target.closeCalls++

	return errors.Join(s.Stream.Close(), s.target.closeErr)
}

func TestWaitforEventTriggerCleanupPreservesUDFFailure(t *testing.T) {
	const query = `FUNC boom() => FAIL()
LET target = @target
RETURN WAITFOR EVENT "test" IN target
	TRIGGER boom()`

	for _, level := range spec.AllOptimizationLevels() {
		for _, tc := range []struct {
			closeErr error
			name     string
		}{
			{name: "successful-close"},
			{name: "failed-close", closeErr: errors.New("stream cleanup failed")},
		} {
			t.Run(level.String()+"/"+tc.name, func(t *testing.T) {
				program, err := spec.Compile(query, level)
				if err != nil {
					t.Fatal(err)
				}

				target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: tc.closeErr}
				triggerErr := errors.New("trigger failed")
				_, err = spec.Run(program,
					vm.WithParam("target", target),
					vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						return runtime.None, triggerErr
					}),
				)

				assertTriggerObservableCounts(t, target.TriggerObservable, 1, 0, 1)
				if target.closeCalls != 1 {
					t.Errorf("got %d stream close attempts, want 1", target.closeCalls)
				}
				if tc.closeErr != nil && !errors.Is(err, tc.closeErr) {
					t.Errorf("lost the cleanup error, got %v", err)
				}

				if !errors.Is(err, triggerErr) {
					t.Errorf("lost the original trigger error, got %v", err)
				}

				assertTriggerRuntimeError(t, err, "called from boom (#1)")
			})
		}
	}
}

func TestWaitforTriggerCleanupDiagnostic(t *testing.T) {
	triggerErr := errors.New("trigger failed")
	closeErr := errors.New("cleanup failed")

	for _, level := range spec.AllOptimizationLevels() {
		for _, tc := range []struct {
			trigger error
			cleanup error
			name    string
			body    string
			wait    string
			message string
		}{
			{triggerErr, runtime.ErrTimeout, "timeout-during-close", "FAIL()", `"test" IN target`, "trigger failed"},
			{runtime.ErrDivisionByZero, closeErr, "division", "1 / 0", `"test" IN target`, "division by zero"},
			{triggerErr, runtime.ErrTimeout, "group", "FAIL()", `ANY { "test" IN target }`, "trigger failed"},
		} {
			t.Run(level.String()+"/"+tc.name, func(t *testing.T) {
				query := "FUNC boom() => " + tc.body + "\nLET target = @target\nRETURN WAITFOR EVENT " + tc.wait + " TRIGGER boom()"
				program, err := spec.Compile(query, level)
				if err != nil {
					t.Fatal(err)
				}

				target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: tc.cleanup}
				_, err = spec.Run(program, vm.WithParam("target", target),
					vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						return runtime.None, triggerErr
					}),
				)

				if !errors.Is(err, tc.trigger) || !errors.Is(err, tc.cleanup) {
					t.Errorf("want both %v and %v, got %v", tc.trigger, tc.cleanup, err)
				}

				var diagnostic *vm.RuntimeError
				if !errors.As(err, &diagnostic) || diagnostic.Message != tc.message {
					t.Errorf("want primary diagnostic %q, got %v", tc.message, err)
				}

				assertTriggerRuntimeError(t, err, "called from boom (#1)")
				assertTriggerRuntimeError(t, err, "1:16")
				if target.closeCalls != 1 {
					t.Errorf("got %d close attempts, want 1", target.closeCalls)
				}
			})
		}
	}
}

func TestWaitforNestedRethrowArtifacts(t *testing.T) {
	const query = `FUNC boom() => FAIL()
FUNC mid(t) => WAITFOR EVENT ANY { "test" IN t } TRIGGER boom() TIMEOUT 1ms ON TIMEOUT RETURN 1
LET target = @target
LET outer = @outer
RETURN WAITFOR EVENT "test" IN outer TRIGGER mid(target) TIMEOUT 1ms ON TIMEOUT RETURN 2`

	for _, level := range spec.AllOptimizationLevels() {
		t.Run(level.String(), func(t *testing.T) {
			program, err := spec.Compile(query, level)
			if err != nil {
				t.Fatal(err)
			}

			handlers := program.Metadata.RethrowHandlers
			if len(handlers) != 2 {
				t.Fatalf("want two nested cleanup handlers, got %v", handlers)
			}

			for _, format := range []artifact.FormatID{artifact.FormatJSON, artifact.FormatMsgPack} {
				data, err := artifact.Marshal(program, artifact.WithFormat(format))
				if err != nil {
					t.Fatal(err)
				}

				decoded, err := artifact.Unmarshal(data)
				if err != nil {
					t.Fatal(err)
				}

				if !slices.Equal(decoded.Metadata.RethrowHandlers, handlers) {
					t.Fatalf("format %d changed handler positions to %v", format, decoded.Metadata.RethrowHandlers)
				}

				inner := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: errors.New("inner close")}
				outer := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: runtime.ErrTimeout}
				trigger := errors.New("trigger")
				_, err = spec.Run(decoded, vm.WithParam("target", inner), vm.WithParam("outer", outer),
					vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
						return runtime.None, trigger
					}),
				)

				if !errors.Is(err, trigger) || !errors.Is(err, inner.closeErr) || !errors.Is(err, outer.closeErr) {
					t.Fatalf("format %d lost a cause: %v", format, err)
				}

				assertTriggerRuntimeError(t, err, "VM stack: mid -> boom")
				if inner.closeCalls != 1 || outer.closeCalls != 1 {
					t.Fatalf("format %d closed subscriptions %d and %d times", format, inner.closeCalls, outer.closeCalls)
				}
			}
		})
	}
}
