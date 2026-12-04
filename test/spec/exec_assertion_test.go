package spec

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

// The raw VM drains failed runs internally. Inject a separate failure at the
// harness-owned Close boundary while leaving compilation and VM.Run real.
type failingCloseVM struct {
	*vm.VM
	closeErr error
	closes   int
}

func (v *failingCloseVM) Close() error {
	v.closes++
	return errors.Join(v.VM.Close(), v.closeErr)
}

func TestExpectedExecutionErrorAndVMClose(t *testing.T) {
	const selector = "FERRET_TEST_VM_CLOSE_CONTROL"
	mode := os.Getenv(selector)
	if mode == "" {
		for _, name := range []string{"clean", "failed"} {
			t.Run(name, func(t *testing.T) {
				cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestExpectedExecutionErrorAndVMClose$", "-test.v")
				cmd.Env = append(os.Environ(), selector+"="+name)
				output, err := cmd.CombinedOutput()
				log := string(output)
				if !strings.Contains(log, "division by zero matched; VM closed once") {
					t.Fatalf("child did not complete the control: %s", log)
				}
				if name == "clean" {
					if err != nil {
						t.Fatalf("expected child success, got %v\n%s", err, log)
					}
					return
				}
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(log, "VM close: injected VM close failure") {
					t.Fatalf("expected failure from VM close, got %v\n%s", err, log)
				}
			})
		}
		return
	}

	program, err := Compile("RETURN 1 / 0")
	if err != nil {
		t.Fatal(err)
	}
	instance, err := vm.New(program)
	if err != nil {
		t.Fatal(err)
	}
	v := &failingCloseVM{VM: instance}
	switch mode {
	case "failed":
		v.closeErr = errors.New("injected VM close failure")
	case "clean":
	default:
		t.Fatalf("unknown control %q", mode)
	}
	matched := false
	exp := NewExpectation(func(t *testing.T, actual any, _ ...any) {
		matched = errors.Is(actual.(error), runtime.ErrDivisionByZero)
		if !matched {
			t.Fatalf("unexpected execution error: %v", actual)
		}
	})
	assertProgram(t, v, ExecInfo{Outcomes: Outcomes{Error: exp}}, nil, nil)
	if !matched || v.closes != 1 {
		t.Fatalf("matched %t, closes %d", matched, v.closes)
	}
	t.Log("division by zero matched; VM closed once")
}

func TestNativeNumericResultTypes(t *testing.T) {
	for _, tc := range []struct {
		want  runtime.Value
		query string
	}{{runtime.Int(1), "RETURN 1"}, {runtime.Float(1), "RETURN 1.0"}} {
		t.Run(tc.query, func(t *testing.T) {
			program, err := Compile(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			instance, err := vm.New(program)
			if err != nil {
				t.Fatal(err)
			}
			defer reportClose(t, "VM", instance.Close)
			ctx := newTestContext()
			out, err := instance.Run(ctx, vm.NewDefaultEnvironment())
			if err != nil {
				t.Fatal(err)
			}
			defer reportClose(t, "result", out.Close)
			if got := out.Root(); got != tc.want {
				t.Fatalf("root = %T(%v), want %T(%v)", got, got, tc.want, tc.want)
			}
			data, err := encodeResult(ctx, out)
			if err != nil || string(data) != "1" {
				t.Fatalf("encoded value = %q, %v; want 1", data, err)
			}
		})
	}
}
