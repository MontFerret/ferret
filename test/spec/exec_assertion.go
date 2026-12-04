package spec

import (
	"context"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec/native"
)

type (
	// ResultAssertion inspects an open result synchronously. Use native.Capture
	// to retain detached data, and leave result closure to the runner.
	ResultAssertion func(*testing.T, *vm.Result)

	executionVM interface {
		Run(context.Context, *vm.Environment) (*vm.Result, error)
		Close() error
	}
)

// AssertProgram runs one selected execution of an already resolved program.
func AssertProgram(t *testing.T, program *bytecode.Program, execution ExecInfo, std runtime.Namespace, opts []vm.EnvironmentOption) {
	t.Helper()

	var fixture Fixture
	if execution.Fixture != nil {
		var err error
		fixture, err = execution.Fixture(t)
		if err != nil {
			t.Fatalf("execution fixture construction: %v", err)
		}
	}

	instance, err := vm.NewWith(program, slices.Concat(execution.VM, fixture.VM)...)
	if err != nil {
		t.Fatalf("VM construction: %v", err)
	}

	options := slices.Concat([]vm.EnvironmentOption{vm.WithNamespace(std)}, opts, execution.Env, fixture.Env)
	assertProgram(t, instance, execution, options, fixture.After)
}

func assertProgram(t *testing.T, instance executionVM, execution ExecInfo, opts []vm.EnvironmentOption, after func(*testing.T)) {
	t.Helper()
	started := false
	defer func() {
		if started && after != nil {
			after(t)
		}
	}()
	defer reportClose(t, "VM", instance.Close)
	env, err := vm.NewEnvironment(opts)
	if err != nil {
		t.Fatalf("environment construction: %v", err)
	}
	started = true
	assertExecution(t, instance, env, execution.RawOutput, execution.Outcomes)
}

// Only errors returned by Run are candidates for the FQL error expectation.
func assertExecution(t *testing.T, instance executionVM, env *vm.Environment, raw bool, outcomes Outcomes) {
	t.Helper()
	ctx := newTestContext()
	out, err := instance.Run(ctx, env)
	if err != nil {
		if outcomes.Error.Defined() {
			outcomes.Error.Assert(t, err)
			return
		}
		t.Fatalf("unexpected runtime error: %v", err)
	}

	if outcomes.Error.Defined() {
		t.Error("expected runtime error, got none")
	}

	if out == nil {
		t.Fatal("execution returned no result")
	}

	if outcomes.Result.openResult {
		defer reportClose(t, "result", out.Close)
		outcomes.Result.Assert(t, out)
		return
	}

	data, err := encodeAssertionResult(t, ctx, out)
	if err != nil {
		t.Fatalf("result materialization: %v", err)
	}
	actual, err := decodeOutput(data, raw)
	if err != nil {
		t.Fatal(err)
	}
	if outcomes.Result.Defined() {
		outcomes.Result.Assert(t, actual)
	}
}

// NewNativeExpectation matches a detached observation of the open result.
func NewNativeExpectation(want any) Expectation {
	return Expectation{Value: want, Assertion: assertNativeResult, openResult: true, valueSet: true}
}

func assertNativeResult(t *testing.T, actual any, want ...any) {
	t.Helper()
	out := actual.(*vm.Result)
	observed, err := native.Capture(t.Context(), out.Root())
	if err != nil {
		t.Fatalf("native observation: %v", err)
	}

	if err := observed.Match(want[0]); err != nil {
		t.Fatalf("native result: %v", err)
	}
}

func openResultExpectation(fn ResultAssertion) Expectation {
	exp := Expectation{openResult: true}
	if fn == nil {
		return exp
	}

	exp.Assertion = func(t *testing.T, actual any, _ ...any) {
		t.Helper()
		fn(t, actual.(*vm.Result))
	}

	return exp
}

func encodeAssertionResult(t *testing.T, ctx context.Context, out *vm.Result) ([]byte, error) {
	t.Helper()
	defer reportClose(t, "result", out.Close)
	return encodeResult(ctx, out)
}

func reportClose(t *testing.T, owner string, closeResource func() error) {
	t.Helper()
	if err := closeResource(); err != nil {
		t.Errorf("%s close: %v", owner, err)
	}
}
