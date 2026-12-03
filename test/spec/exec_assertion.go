package spec

import (
	"context"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type executionVM interface {
	Run(context.Context, *vm.Environment) (*vm.Result, error)
	Close() error
}

func assertProgram(t *testing.T, instance executionVM, execution ExecInfo, opts []vm.EnvironmentOption) {
	t.Helper()
	defer reportClose(t, "VM", instance.Close)
	env, err := vm.NewEnvironment(opts)
	if err != nil {
		t.Fatalf("environment construction: %v", err)
	}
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
