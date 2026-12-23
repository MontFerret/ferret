package vm_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/mock"
)

const joinedHostWait = `FUNC boom() => FAIL(1)
RETURN WAITFOR EVENT "test" IN @target TRIGGER boom()`

func TestJoinedHostWaitDiagnostic(t *testing.T) {
	program, err := spec.Compile(joinedHostWait, compiler.Full)
	if err != nil {
		t.Fatal(err)
	}

	work := errors.New("trigger failed")
	joined := errors.Join(work, runtime.ErrTimeout)
	for _, tc := range []struct {
		host     error
		closeErr error
		name     string
		ordinary string
	}{
		{joined, nil, "successful close", "operation timed out"},
		{joined, errors.New("release"), "failed close", "operation timed out"},
		{work, runtime.ErrTimeout, "timeout only from close", "trigger failed"},
	} {
		for _, mode := range []struct {
			name string
			want string
			opts []vm.Option
		}{
			{"ordinary", tc.ordinary, nil},
			{"managed", "trigger failed", []vm.Option{vm.WithResourceLimit(1)}},
		} {
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: tc.closeErr}
				_, err := spec.RunWith(program, mode.opts, vm.WithParam("target", target),
					vm.WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
						return runtime.None, tc.host
					}))

				var d *vm.RuntimeError
				if !errors.As(err, &d) || d.Kind != vm.UncaughtError || d.Message != mode.want || d.Note != "VM stack: boom" {
					t.Fatalf("want %q from boom, got %v", mode.want, err)
				}

				assertRuntimeErrorMainSpan(t, d, joinedHostWait, "FAIL")

				if !errors.Is(err, tc.host) || !errors.Is(err, work) || !errors.Is(err, runtime.ErrTimeout) ||
					(tc.closeErr != nil && !errors.Is(err, tc.closeErr)) || target.closeCalls != 1 {
					t.Errorf("lost trigger or release: closes=%d error=%v", target.closeCalls, err)
				}
			})
		}
	}
}

func TestJoinedHostDebugDiagnostic(t *testing.T) {
	program, err := spec.NewDebugCompiler(t).Resolve(t, "trigger", spec.NewExpressionInput(joinedHostWait))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		opts []vm.Option
	}{
		{"ordinary", nil},
		{"configured limit", []vm.Option{vm.WithResourceLimit(1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := &triggerCleanupTarget{TriggerObservable: mock.NewTriggerObservable(), closeErr: runtime.ErrTimeout}
			arg := runtime.ArgError(runtime.ErrInvalidType, 0)
			host := errors.Join(errors.New("trigger failed"), arg)
			env, err := vm.NewEnvironment([]vm.EnvironmentOption{
				vm.WithParam("target", target),
				vm.WithFunction("FAIL", func(context.Context, ...runtime.Value) (runtime.Value, error) {
					return runtime.None, host
				}),
			})
			if err != nil {
				t.Fatal(err)
			}

			m, err := vm.NewWith(program, tc.opts...)
			if err != nil {
				t.Fatal(err)
			}

			debug, err := vm.NewDebugExecution(m, env)
			if err != nil {
				_ = m.Close()
				t.Fatal(err)
			}

			defer func() {
				if err := debug.Close(); err != nil {
					t.Error(err)
				}
			}()

			if event, err := debug.Start(t.Context()); err != nil || event == nil || event.Reason != vm.DebugStopEntry {
				t.Fatalf("start = %v, %v", event, err)
			}

			event, err := debug.Resume(t.Context(), vm.DebugResumeContinue, nil, nil)
			if err != nil || event == nil || event.Reason != vm.DebugStopRuntimeError || event.Point == nil ||
				event.Point.Span.Start != strings.Index(joinedHostWait, "RETURN WAITFOR") {
				t.Fatalf("expected stop in caller, got %v, %v", event, err)
			}

			var d *vm.RuntimeError
			if !errors.As(event.Error, &d) || d.Kind != diagnostics.TypeError || d.Message != "invalid argument type" ||
				d.Note != "VM stack: boom" {
				t.Fatalf("expected argument diagnostic in callee, got %v", event.Error)
			}

			assertRuntimeErrorMainSpan(t, d, joinedHostWait, "1")

			if d.Cause != host || !errors.Is(event.Error, arg) || !errors.Is(event.Error, target.closeErr) || target.closeCalls != 1 {
				t.Errorf("lost trigger or release: closes=%d error=%v", target.closeCalls, event.Error)
			}
		})
	}
}
