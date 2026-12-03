package exec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

type controlResource struct {
	runtime.Value
	encodeErr error
	closeErr  error
	data      string
	closes    int
}

func (r *controlResource) MarshalJSON() ([]byte, error) { return []byte(r.data), r.encodeErr }

func (r *controlResource) Close() error {
	r.closes++
	return r.closeErr
}

type panickingMarshaler struct{ runtime.Value }

func (*panickingMarshaler) MarshalJSON() ([]byte, error) { panic("encoding panic") }

type panickingResource struct{ *controlResource }

func (*panickingResource) MarshalJSON() ([]byte, error) { panic("resource encoding panic") }

func TestExecutionAssertionControls(t *testing.T) {
	const selector = "FERRET_TEST_EXEC_CONTROL"
	const large = int64(9007199254740993)
	sentinel := errors.New("control host fault")
	hostCalls := 0
	host := vm.WithFunction("FAULT", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		hostCalls++
		return nil, fmt.Errorf("wrapped: %w", sentinel)
	})

	var returnedResource *controlResource
	resource := func(data string, encodeErr, closeErr error) vm.EnvironmentOption {
		return vm.WithFunction("RESOURCE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
			hostCalls++
			returnedResource = &controlResource{Value: runtime.String("resource"), data: data, encodeErr: encodeErr, closeErr: closeErr}
			return returnedResource, nil
		})
	}
	assertResourceClosed := func(actual any) error {
		if returnedResource == nil {
			return errors.New("assertion ran before the resource was returned")
		}
		if returnedResource.closes != 1 {
			return fmt.Errorf("resource closes in result assertion = %d, want 1", returnedResource.closes)
		}
		return assert.Equal(actual, 7)
	}
	closeErr := errors.New("close refused")
	panicResource := vm.WithFunction("RESOURCE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		hostCalls++
		return &panickingResource{&controlResource{Value: runtime.String("resource"), closeErr: closeErr}}, nil
	})
	fixture := spec.NewProgramSourceInput(spec.ProgramSource{Name: "broken fixture", Build: func(string, *compiler.Compiler) (*bytecode.Program, error) {
		return nil, errors.New("fixture refused")
	}})

	errorStep := spec.ErrorStep("fault", assert.ShouldBeError)
	panicStep := spec.PanicStep("panic", assert.ShouldEqual, "encoding panic")
	resourceStep := spec.ResultStep("result", assert.NewUnaryAssertion(assertResourceClosed))
	closedResource := Fn("RETURN RESOURCE()", assertResourceClosed).Env(resource("7", nil, nil))
	closeFailure := spec.NewSpec("RETURN RESOURCE()").Env(resource("7", nil, closeErr)).Expect().Exec(func(t *testing.T, actual any, _ ...any) {
		if err := assertResourceClosed(actual); err != nil {
			t.Fatal(err)
		}
		t.Log("result assertion ran after failed close")
	})
	for _, tc := range []struct {
		step         *spec.SequenceStep
		name         string
		failure      string
		alsoContains string
		s            spec.Spec
		calls        int
		roundTrip    bool
	}{
		{name: "equal_integer", s: S("RETURN 9007199254740993", large)},
		{name: "adjacent_integer", s: S("RETURN 9007199254740992", large), failure: "9007199254740993"},
		{name: "wrong_nested_integer", s: Object("RETURN {a: [9007199254740992]}", map[string]any{"a": []any{large}}), failure: "9007199254740993"},
		{name: "exact_message", s: ErrorStr("RETURN 1 / 0", "division by zero")},
		{name: "wrong_message", s: ErrorStr("RETURN 1 % 0", "division by zero"), failure: "modulo by zero"},
		{name: "wrapped_identity", s: ErrorAs("RETURN FAULT()", sentinel).Env(host), calls: 2},
		{name: "unrelated_identity", s: ErrorAs("RETURN FAULT()", errors.New("control host fault")).Env(host), failure: "control host fault", calls: 2},
		{name: "execution_error", s: Error("RETURN FAULT()").Env(host), calls: 2},
		{name: "invalid_environment", s: Error("RETURN FAULT()").Env(host, vm.WithParam("", runtime.None)), failure: "param name cannot be empty"},
		{name: "unexpected_presence_target", s: spec.NewSpec("RETURN 1 % 0").Expect().ExecError(assert.ShouldBeError, "division by zero"), failure: "error presence assertion takes no expected value"},
		{name: "invalid_encoded_document", s: JSON("RETURN RESOURCE()", "bogus").Env(resource("bogus", nil, nil)), failure: "actual value is not JSON-comparable", calls: 2},
		{name: "result_closed_before_assertion", s: closedResource, calls: 2},
		{name: "sequence_result_closed_before_assertion", s: closedResource, step: &resourceStep, calls: 2},
		{name: "result_close", s: closeFailure, failure: "result close: close refused", alsoContains: "result assertion ran after failed close", calls: 2},
		{name: "close_as_execution_error", s: Error("RETURN RESOURCE()").Env(resource("7", nil, closeErr)), failure: "result close: close refused", calls: 2},
		{name: "materialization", s: Error("RETURN RESOURCE()").Env(resource("", errors.New("encode refused"), closeErr)), failure: "result materialization: encode refused", alsoContains: "result close: close refused", calls: 2},
		{name: "materialization_panic", s: S("RETURN RESOURCE()", 7).Env(panicResource), failure: "panic: resource encoding panic", alsoContains: "result close: close refused", calls: 2},
		{name: "decoding", s: Error("RETURN RESOURCE()").Env(resource("1 2", nil, nil)), failure: "result decoding: invalid JSON document", calls: 2},
		{name: "compile_as_execution_error", s: Error("RETURN +"), failure: "unexpected compilation error"},
		{name: "compile_failure_with_unreachable_execution", s: Error("RETURN +").Expect().CompileError(assert.ShouldBeError), failure: "fixture expects both compilation failure and successful compilation"},
		{name: "fixture_as_compile_error", s: spec.NewSpecWith(fixture).Expect().CompileError(assert.ShouldBeError), failure: "program fixture construction: fixture refused"},
		{name: "constructor_as_execution_error", s: Error("RETURN FAULT()").Env(host).VM(vm.WithShapeCacheLimit(0)), failure: "VM construction:"},
		{name: "ordered_items", s: Items("RETURN [9007199254740993, 2]", large, 2)},
		{name: "wrong_ordered_item", s: Items("RETURN [9007199254740992, 2]", large, 2), failure: "9007199254740993"},
		{name: "array", s: Array("RETURN [9007199254740993]", []any{large})},
		{name: "equivalent_decimal_document", s: JSON("RETURN [9007199254740993]", "[9007199254740993.0]")},
		{name: "wrong_round_trip_result", s: S("RETURN 9007199254740992", large), roundTrip: true, failure: "9007199254740993"},
		{name: "round_trip_result", s: S("RETURN 9007199254740993", large), roundTrip: true},
		{name: "sequence_materialization_as_fault", s: Error("RETURN RESOURCE()").Env(resource("", errors.New("encode refused"), nil)), step: &errorStep, failure: "result materialization: encode refused", calls: 2},
		{name: "sequence_close_as_fault", s: Error("RETURN RESOURCE()").Env(resource("7", nil, closeErr)), step: &errorStep, failure: "result close: close refused", calls: 2},
		{name: "sequence_materialization_as_panic", s: spec.NewSpec("RETURN @value").Env(vm.WithParam("value", &panickingMarshaler{runtime.String("value")})), step: &panicStep, failure: "expected execution panic, got none"},
	} {
		if selected := os.Getenv(selector); selected != "" {
			if selected == tc.name {
				switch {
				case tc.step != nil:
					RunSequences(t, []spec.Sequence{{Base: tc.s.Base, Env: tc.s.Exec.Env, Steps: []spec.SequenceStep{*tc.step}}})
				case tc.roundTrip:
					RunRoundTrips(t, []RoundTrip{{Input: tc.s.Base.Input, Expected: tc.s.Exec.Result.Value}})
				default:
					RunSpecs(t, []spec.Spec{tc.s})
				}
				t.Logf("host entries = %d", hostCalls)
				return
			}
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestExecutionAssertionControls$", "-test.v")
			cmd.Env = append(os.Environ(), selector+"="+tc.name)
			output, err := cmd.CombinedOutput()
			log := string(output)
			status := "PASS"
			if tc.failure != "" {
				status = "FAIL"
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 {
					t.Fatalf("expected child failure containing %q, got %v\n%s", tc.failure, err, log)
				}
			} else if err != nil {
				t.Fatalf("child failed: %v\n%s", err, log)
			}
			for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Full} {
				leaf := strings.ReplaceAll(tc.s.SuiteName("VM/"+level.String()), " ", "_")
				if tc.step != nil {
					leaf += "/" + tc.step.Name
				}
				if !strings.Contains(log, "--- "+status+": TestExecutionAssertionControls/"+leaf+" (") {
					t.Fatalf("missing %s for %s\n%s", status, leaf, log)
				}
				_, body, found := strings.Cut(log, "=== RUN   TestExecutionAssertionControls/"+leaf+"\n")
				body, _, _ = strings.Cut(body, "\n===")
				if !found || !strings.Contains(body, tc.failure) {
					t.Fatalf("missing diagnostic %q for %s\n%s", tc.failure, leaf, log)
				}
				if !strings.Contains(body, tc.alsoContains) {
					t.Fatalf("missing output %q for %s\n%s", tc.alsoContains, leaf, log)
				}
			}
			if !strings.Contains(log, fmt.Sprintf("host entries = %d\n", tc.calls)) {
				t.Fatalf("unexpected host entry count\n%s", log)
			}
		})
	}
	if os.Getenv(selector) != "" {
		t.Fatalf("unknown control %q", os.Getenv(selector))
	}
}
