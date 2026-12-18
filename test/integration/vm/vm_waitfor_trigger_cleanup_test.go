package vm_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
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
	argErr := runtime.ArgError(runtime.ErrInvalidType, 0)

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
			{argErr, closeErr, "argument", "FAIL(1)", `"test" IN target`, "invalid argument type"},
			{errors.Join(triggerErr, runtime.ErrTimeout), closeErr, "joined", "FAIL()", `"test" IN target`, runtime.ErrTimeout.Error()},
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
						return runtime.None, tc.trigger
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
				if tc.trigger == argErr {
					if pos, ok, cause := runtime.InvalidArgumentDetails(err); !ok || pos != 0 || cause != runtime.ErrInvalidType {
						t.Errorf("lost argument attribution: %v", err)
					}
					assertTriggerRuntimeError(t, err, "1:21")
				} else {
					assertTriggerRuntimeError(t, err, "1:16")
				}
				if target.closeCalls != 1 {
					t.Errorf("got %d close attempts, want 1", target.closeCalls)
				}
			})
		}
	}
}

func TestWaitforTriggerDebugStopAfterUnwind(t *testing.T) {
	const query = `FUNC boom() => 1 / 0
LET target = @target
LET evt = WAITFOR EVENT "test" IN target TRIGGER boom()
LET later = 99
RETURN later`
	program, err := spec.NewDebugCompiler(t).Resolve(t, "trigger", spec.NewExpressionInput(query))
	if err != nil {
		t.Fatal(err)
	}
	target := mock.NewTriggerObservable()
	env, err := vm.NewEnvironment([]vm.EnvironmentOption{vm.WithParam("target", target)})
	if err != nil {
		t.Fatal(err)
	}
	instance, err := vm.New(program)
	if err != nil {
		t.Fatal(err)
	}
	debug, err := vm.NewDebugExecution(instance, env)
	if err != nil {
		_ = instance.Close()
		t.Fatal(err)
	}
	defer func() {
		if err := debug.Close(); err != nil {
			t.Error(err)
		}
	}()
	if event, err := debug.Start(t.Context()); err != nil || event.Reason != vm.DebugStopEntry {
		t.Fatalf("start = %v, %v", event, err)
	}
	event, err := debug.Resume(t.Context(), vm.DebugResumeContinue, nil, nil)
	if err != nil || event.Reason != vm.DebugStopRuntimeError {
		t.Fatalf("resume = %v, %v", event, err)
	}
	assertTriggerRuntimeError(t, event.Error, "called from boom (#1)")
	assertTriggerRuntimeError(t, event.Error, "1:16")
	if event.Point == nil || event.Point.Span.Start != strings.Index(query, "LET evt") {
		t.Errorf("expected the waiting caller's statement, got %+v", event.Point)
	}
	locals, err := debug.Locals()
	if err != nil || len(locals) != 1 || locals[0].Name != "target" {
		t.Errorf("expected only target in scope, got %v, %v", locals, err)
	}
	assertTriggerObservableCounts(t, target, 1, 0, 1)
}

func TestWaitforSuppressedTimeoutFailure(t *testing.T) {
	for _, level := range spec.AllOptimizationLevels() {
		for _, tc := range []struct {
			wait          string
			subscriptions int32
		}{
			{`"test" IN @target TRIGGER boom()`, 1},
			{`ANY { "test" IN @target } TRIGGER boom()`, 1},
			{`"test" IN boom()`, 0},
			{`ANY { "test" IN boom() }`, 0},
		} {
			t.Run(level.String()+"/"+tc.wait, func(t *testing.T) {
				query := "FUNC boom() => 1 / 0\nRETURN (WAITFOR EVENT " + tc.wait + " TIMEOUT 1ms ON TIMEOUT FAIL)?"
				program, err := spec.Compile(query, level)
				if err != nil {
					t.Fatal(err)
				}
				// Check first so a regression cannot loop forever in FAILTIMEOUT.
				for _, region := range program.CatchTable {
					if region[2] == region[1] && program.Bytecode[region[2]].Opcode == bytecode.OpFailTimeout {
						t.Fatalf("timeout failure catches itself: %v", region)
					}
				}
				target := mock.NewTriggerObservable()
				out, err := spec.Run(program, vm.WithParam("target", target))
				if err != nil || string(out) != "null" {
					t.Fatalf("expected suppressed failure, got %s, %v", out, err)
				}
				assertTriggerObservableCounts(t, target, tc.subscriptions, 0, tc.subscriptions)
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
