package exec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	"github.com/MontFerret/ferret/v2/test/spec/native"
)

type controlResource struct {
	runtime.Value
	encodeErr error
	closeErr  error
	data      string
	closes    int
	marshals  int
}

type opaqueNativeControl struct {
	*runtime.Array
	closes int
	hooks  int
}

// A host can expose the same name and all the object interfaces without being
// the VM's native object. Invoking one of its hooks is a failing control.
type FastObject struct {
	*runtime.Object
	hooks int
}

func (r *FastObject) ForEach(context.Context, runtime.KeyReadablePredicate) error {
	r.hooks++
	panic("host FastObject.ForEach called")
}

func (r *FastObject) MarshalJSON() ([]byte, error) {
	r.hooks++
	panic("host FastObject.MarshalJSON called")
}

func (r *opaqueNativeControl) Close() error {
	r.closes++
	return nil
}

func (r *opaqueNativeControl) Length(context.Context) (runtime.Int, error) {
	r.hooks++
	panic("opaque Length called")
}

func (r *opaqueNativeControl) Snapshot(context.Context) (*runtime.Array, error) {
	r.hooks++
	panic("opaque Snapshot called")
}

func (r *opaqueNativeControl) MarshalJSON() ([]byte, error) {
	r.hooks++
	panic("opaque MarshalJSON called")
}

func (r *controlResource) MarshalJSON() ([]byte, error) {
	r.marshals++
	return []byte(r.data), r.encodeErr
}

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
	host := vm.WithFunction("FAULT", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
		hostCalls++
		return nil, fmt.Errorf("wrapped: %w", sentinel)
	})

	var returnedResource *controlResource
	var resources []*controlResource
	resource := func(data string, encodeErr, closeErr error) vm.EnvironmentOption {
		return vm.WithFunction("RESOURCE", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
			hostCalls++
			returnedResource = &controlResource{Value: runtime.String("resource"), data: data, encodeErr: encodeErr, closeErr: closeErr}
			resources = append(resources, returnedResource)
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
	panicResource := vm.WithFunction("RESOURCE", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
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
	ownedScalar := spec.NewSpec("LET h = RESOURCE() RETURN 7").Env(resource("opaque", nil, nil))
	ownedScalarCloseErr := spec.NewSpec("LET h = RESOURCE() RETURN 7").Env(resource("opaque", nil, closeErr))
	assertNativeCloses := func(t *testing.T) {
		t.Helper()
		if len(resources) == 0 || len(resources) != hostCalls {
			t.Fatalf("tracked resources = %d, host calls = %d", len(resources), hostCalls)
		}

		for i, r := range resources {
			if r.closes != 1 || r.marshals != 0 {
				t.Fatalf("resource %d: closes = %d, marshals = %d, want 1 and 0", i, r.closes, r.marshals)
			}
		}
		t.Log("owned resources closed once without encoding")
	}
	var snapshots []native.Observation
	observeOpenResult := func(t *testing.T, out *vm.Result) {
		t.Helper()
		if returnedResource == nil || returnedResource.closes != 0 || out.Root() != runtime.Int(7) {
			t.Fatal("expected Int(7) and an open resource during the assertion")
		}

		observed, err := native.Capture(t.Context(), out.Root())
		if err != nil {
			t.Fatal(err)
		}
		snapshots = append(snapshots, observed)
		t.Log("native assertion observed open result")
	}
	checkSnapshots := func(t *testing.T) {
		t.Helper()
		assertNativeCloses(t)
		if len(snapshots) != 2 {
			t.Fatalf("captured %d snapshots, want 2", len(snapshots))
		}

		for _, observed := range snapshots {
			if err := observed.Match(int64(7)); err != nil {
				t.Fatal(err)
			}
		}
		t.Log("detached snapshots usable after result and VM closure")
	}
	inspectStep := spec.InspectResultStep("inspect", observeOpenResult)
	mismatchStep := spec.NativeStep("mismatch", float64(7))
	checkPreviousStep := spec.InspectResultStep("check_previous_close", func(t *testing.T, out *vm.Result) {
		if len(resources) < 2 || resources[len(resources)-2].closes != 1 || returnedResource.closes != 0 || out.Root() != runtime.Int(7) {
			t.Fatal("expected the preceding result closed and the current result open")
		}
		t.Log("previous step closed before VM reuse")
	})
	checkPreviousStep.EnvFactory = func() (*vm.Environment, error) {
		return vm.NewEnvironment([]vm.EnvironmentOption{resource("opaque", nil, nil)})
	}
	panicAssertion := func(t *testing.T, out *vm.Result) {
		if returnedResource == nil || returnedResource.closes != 0 || out.Root() != runtime.Int(7) {
			t.Fatal("expected the result to be open before the assertion panic")
		}
		panic("native assertion panic")
	}
	panicNativeStep := spec.InspectResultStep("assertion_panic", panicAssertion)
	nilNativeStep := spec.InspectResultStep("nil_assertion", nil)
	conflictingStep := spec.NativeStep("conflicting_panic", int64(7))
	conflictingStep.Panic = panicStep.Panic
	opaque := &opaqueNativeControl{Array: runtime.NewArrayWith(runtime.Int(7))}
	lookalike := &FastObject{Object: runtime.NewObjectWith(map[string]runtime.Value{"n": runtime.Int(7)})}
	assertBorrowed := func(t *testing.T) {
		if opaque.closes != 0 || opaque.hooks != 0 || lookalike.hooks != 0 {
			t.Fatalf("borrowed host closes = %d, Array hooks = %d, Object hooks = %d, want zero", opaque.closes, opaque.hooks, lookalike.hooks)
		}
		t.Log("borrowed host left open without traversal or encoding")
	}
	nativePrebuilt := spec.NewSpecWith(spec.NewProgramSourceInput(spec.ProgramSource{
		Name: "prebuilt native result",
		Build: func(string, *compiler.Compiler) (*bytecode.Program, error) {
			return spec.Compile("RETURN 1.0", compiler.None)
		},
	})).Expect().ExecNative(float64(1))
	nativeOverride := spec.NewSpec("RETURN 2")
	nativeOverride.Exec.Result.Value = int64(2)
	nativeOverrideMismatch := spec.NewSpec("RETURN 1")
	nativeOverrideMismatch.Exec.Result.Value = int64(2)
	valueOnly := func(query string, want ...any) spec.Spec {
		s := spec.NewSpec(query)
		s.Exec.Result = spec.NewExpectation(nil, want...)
		return s
	}
	chainedNone := spec.Compose(spec.NewSpec(""), spec.NewSpec("RETURN NONE").Expect().Exec(nil, nil))
	for _, tc := range []struct {
		step         *spec.SequenceStep
		laterStep    *spec.SequenceStep
		verify       func(*testing.T)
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
		{name: "native_equal_integer", s: Native("RETURN 9007199254740993", large)},
		{name: "native_adjacent_integer", s: Native("RETURN 9007199254740992", large), failure: "expected Int(9007199254740993), got Int(9007199254740992)"},
		{name: "native_wrong_float", s: Native("RETURN 1.0", int64(1)), failure: "expected Int(1), got Float(1,"},
		{name: "native_wrong_integer", s: Native("RETURN 1", float64(1)), failure: "got Int(1)"},
		{name: "native_numeric_string", s: Native(`RETURN "1"`, int64(1)), failure: `expected Int(1), got String("1")`},
		{name: "native_none", s: Native("RETURN NONE", nil)},
		{name: "native_none_vs_array", s: Native("RETURN []", nil), failure: "expected None, got Array"},
		{name: "native_none_vs_object", s: Native("RETURN {}", nil), failure: "expected None, got Object"},
		{name: "native_none_vs_string", s: Native(`RETURN ""`, nil), failure: "expected None, got String"},
		{name: "native_nested_type", s: Native(`RETURN {items: [true, {v: 1.0}]}`, map[string]any{"items": []any{true, map[string]any{"v": int64(1)}}}), failure: `$["items"][1]["v"]: expected Int(1), got Float(1,`},
		{name: "native_array_order", s: Native(`RETURN [2,1]`, []any{int64(1), int64(2)}), failure: `$[0]: expected Int(1), got Int(2)`},
		{name: "native_object_order", s: Native(`RETURN {b: 2, a: NONE}`, map[string]any{"a": nil, "b": int64(2)})},
		{name: "native_dictionary_object", s: Native(`RETURN {b: 2, a: NONE}`, map[string]any{"a": nil, "b": int64(2)}).VM(vm.WithFastObjectDictThreshold(1))},
		{name: "native_sparse_object_bound", s: Native(`
LET obj = {answer: 42}
FOR i IN 1..130 {
  LET key = TO_STRING(i)
  obj[key] = i
  DELETE obj[key]
}
RETURN obj`, map[string]any{"answer": int64(42)}), failure: "Object backing exceeds native inspection bounds"},
		{name: "native_loop_list", s: Native(`RETURN FOR i IN 1..2 RETURN i`, native.List{int64(1), int64(2)})},
		{name: "native_list_vs_array", s: Native(`RETURN FOR i IN 1..2 RETURN i`, []any{int64(1), int64(2)}), failure: "expected Array(2 elements), got List(2 elements)"},
		{name: "native_missing_property", s: Native(`RETURN {b: 2}`, map[string]any{"a": nil, "b": int64(2)}), failure: `$["a"]: missing Object property`},
		{name: "native_extra_none_property", s: Native(`RETURN {b: 2, a: NONE}`, map[string]any{"b": int64(2)}), failure: `$["a"]: unexpected Object property`},
		{name: "native_host_is_opaque", s: Native("RETURN {items: [@host]}", nil).Env(vm.WithParam("host", opaque)), failure: `$["items"][0]: unsupported native value *exec.opaqueNativeControl`, verify: assertBorrowed},
		{name: "native_object_lookalike_is_opaque", s: Native("RETURN @host", nil).Env(vm.WithParam("host", lookalike)), failure: `$: unsupported native value *exec.FastObject`, verify: assertBorrowed},
		{name: "native_open_result", s: ownedScalar.Expect().ExecResult(observeOpenResult), alsoContains: "native assertion observed open result", calls: 2, verify: checkSnapshots},
		{name: "native_success_cleanup", s: ownedScalar.Expect().ExecNative(int64(7)), calls: 2, verify: assertNativeCloses},
		{name: "native_unsupported_cleanup", s: Native("RETURN RESOURCE()", int64(7)).Env(resource("7", nil, closeErr)), failure: "unsupported native value", alsoContains: "result close: close refused", calls: 2, verify: assertNativeCloses},
		{name: "native_mismatch_cleanup", s: ownedScalarCloseErr.Expect().ExecNative(float64(7)), failure: "got Int(7)", alsoContains: "result close: close refused", calls: 2, verify: assertNativeCloses},
		{name: "native_panic_cleanup", s: ownedScalarCloseErr.Expect().ExecResult(panicAssertion), failure: "panic: native assertion panic", alsoContains: "result close: close refused", calls: 2, verify: assertNativeCloses},
		{name: "native_sequence_open_result", s: ownedScalar, step: &inspectStep, alsoContains: "native assertion observed open result", calls: 2, verify: checkSnapshots},
		{name: "native_sequence_mismatch_cleanup", s: ownedScalarCloseErr, step: &mismatchStep, laterStep: &checkPreviousStep, failure: "got Int(7)", alsoContains: "result close: close refused", calls: 4, verify: assertNativeCloses},
		{name: "native_sequence_panic_cleanup", s: ownedScalarCloseErr, step: &panicNativeStep, failure: "panic: native assertion panic", alsoContains: "result close: close refused", calls: 2, verify: assertNativeCloses},
		{name: "native_raw_conflict", s: Native("RETURN 7", int64(7)).Raw(), failure: "cannot use raw output"},
		{name: "native_nil_callback", s: spec.NewSpec("RETURN 7").Expect().ExecResult(nil), failure: "requires a callback"},
		{name: "native_compile_error_conflict", s: Native("RETURN +", nil).Expect().CompileError(assert.ShouldBeError), failure: "fixture expects both compilation failure and successful compilation"},
		{name: "native_result_error_conflict", s: spec.Compose(Native("RETURN 7", int64(7)), Error("")), failure: "fixture expects both an execution result and an execution error"},
		{name: "native_sequence_nil_callback", s: ownedScalar, step: &nilNativeStep, failure: "requires a callback"},
		{name: "native_sequence_conflict", s: ownedScalar, step: &conflictingStep, failure: "sequence step must define exactly one"},
		{name: "native_overrides_encoded", s: spec.Compose(S("", "wrong"), Native("RETURN 1.0", float64(1)))},
		{name: "encoded_overrides_native", s: spec.Compose(Native("", "wrong"), S("RETURN 1.0", 1))},
		{name: "encoded_builder_replaces_native", s: Native("RETURN NONE", int64(1)).Expect().Exec(func(t *testing.T, actual any, want ...any) {
			if actual != nil || len(want) != 1 || want[0] != nil {
				t.Fatalf("decoded result = %v, expected argument = %v, want nil in both", actual, want)
			}
		})},
		{name: "native_none_overrides_typed_value", s: spec.Compose(Native("", int64(7)), Native("RETURN NONE", nil))},
		{name: "native_value_only_override", s: spec.Compose(Native("", int64(1)), nativeOverride)},
		{name: "native_value_only_override_mismatch", s: spec.Compose(Native("", int64(1)), nativeOverrideMismatch), failure: "expected Int(2), got Int(1)"},
		{name: "native_value_only_none", s: spec.Compose(Native("", int64(1)), valueOnly("RETURN NONE", nil))},
		{name: "native_value_only_none_mismatch", s: spec.Compose(Native("", int64(1)), valueOnly("RETURN 1", nil)), failure: "expected None, got Int(1)"},
		{name: "native_value_only_omitted", s: spec.Compose(Native("", int64(1)), valueOnly("RETURN 1"))},
		{name: "native_value_only_chained_none", s: spec.Compose(Native("", int64(1)), chainedNone)},
		{name: "execution_error_replaces_native", s: Native("RETURN 1 / 0", nil).Expect().ExecError(assert.ShouldMatchError, vm.ErrDivisionByZero)},
		{name: "native_replaces_execution_error", s: Error("RETURN 1").Expect().ExecNative(int64(1))},
		{name: "native_compile_only", s: spec.NewSpec("RETURN FAULT()").Env(host).Expect().Compile(assert.ShouldNotBeNil)},
		{name: "native_prebuilt_result", s: nativePrebuilt},
		{name: "runtime_kind_and_message", s: spec.NewSpec("RETURN 1 / 0").Expect().ExecError(ShouldBeRuntimeError, &ExpectedRuntimeError{Kind: vm.DivideByZero, Message: "division by zero"})},
		{name: "wrong_runtime_kind", s: spec.NewSpec("RETURN 1 / 0").Expect().ExecError(ShouldBeRuntimeError, &ExpectedRuntimeError{Kind: vm.ModuloByZero, Message: "division by zero"}), failure: "expected runtime error kind"},
	} {
		if selected := os.Getenv(selector); selected != "" {
			if selected == tc.name {
				fmt.Printf("child GOMAXPROCS=%d\n", goruntime.GOMAXPROCS(0))
				switch {
				case tc.step != nil:
					steps := []spec.SequenceStep{*tc.step}
					if tc.laterStep != nil {
						steps = append(steps, *tc.laterStep)
					}
					RunSequences(t, []spec.Sequence{{Base: tc.s.Base, Env: tc.s.Exec.Env, Steps: steps}})
				case tc.roundTrip:
					RunRoundTrips(t, []RoundTrip{{Input: tc.s.Base.Input, Expected: tc.s.Exec.Result.Value}})
				default:
					RunSpecs(t, []spec.Spec{tc.s})
				}
				if tc.verify != nil {
					tc.verify(t)
					t.Log("verified lifecycle counts")
				}
				t.Logf("host entries = %d", hostCalls)
				return
			}
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			cpus := goruntime.GOMAXPROCS(0)
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestExecutionAssertionControls$", "-test.v", fmt.Sprintf("-test.cpu=%d", cpus))
			cmd.Env = append(os.Environ(), selector+"="+tc.name)
			output, err := cmd.CombinedOutput()
			log := string(output)
			cpuReport := fmt.Sprintf("child GOMAXPROCS=%d", cpus)
			if !strings.Contains(log, "\n"+cpuReport+"\n") {
				t.Fatalf("missing child report %q\n%s", cpuReport, log)
			}
			t.Log(cpuReport)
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
				suite := "VM/" + level.String()
				if tc.name == "native_compile_only" || tc.name == "fixture_as_compile_error" {
					suite = "CompileOnly/" + suite
				}
				leaf := strings.ReplaceAll(tc.s.SuiteName(suite), " ", "_")
				if tc.step != nil {
					leaf += "/" + tc.step.Name
				}
				if !strings.Contains(log, "--- "+status+": TestExecutionAssertionControls/"+leaf+" (") {
					t.Fatalf("missing %s for %s\n%s", status, leaf, log)
				}
				_, body, found := strings.Cut(log, "=== RUN   TestExecutionAssertionControls/"+leaf+"\n")
				if tc.roundTrip {
					_, body, found = strings.Cut(log, "=== RUN   TestExecutionAssertionControls/"+leaf+"/original\n")
				}
				body, _, _ = strings.Cut(body, "\n===")
				if !found || !strings.Contains(body, tc.failure) {
					t.Fatalf("missing diagnostic %q for %s\n%s", tc.failure, leaf, log)
				}
				if !strings.Contains(body, tc.alsoContains) {
					t.Fatalf("missing output %q for %s\n%s", tc.alsoContains, leaf, log)
				}
				if tc.laterStep != nil {
					later := strings.TrimSuffix(leaf, tc.step.Name) + tc.laterStep.Name
					if !strings.Contains(log, "--- PASS: TestExecutionAssertionControls/"+later+" (") {
						t.Fatalf("missing PASS for subsequent step %s\n%s", later, log)
					}
				}
			}
			if !strings.Contains(log, fmt.Sprintf("host entries = %d\n", tc.calls)) {
				t.Fatalf("unexpected host entry count\n%s", log)
			}
			if tc.verify != nil && !strings.Contains(log, "verified lifecycle counts") {
				t.Fatalf("lifecycle verification did not finish\n%s", log)
			}
		})
	}
	if os.Getenv(selector) != "" {
		t.Fatalf("unknown control %q", os.Getenv(selector))
	}
}
