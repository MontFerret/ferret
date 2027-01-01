package exec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	vmtest "github.com/MontFerret/ferret/v2/pkg/vm/test"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	"github.com/MontFerret/ferret/v2/test/spec/compile"
)

const matrixControlKey = "FERRET_TEST_MATRIX_CONTROL"

func TestOptimizationMatrixControls(t *testing.T) {
	if selected := os.Getenv(matrixControlKey); selected != "" {
		runMatrixControl(t, selected)
		return
	}

	all := []string{"VM/source/none/matrix", "VM/source/basic/matrix", "VM/source/full/matrix"}
	for _, tc := range []struct {
		name    string
		failure string
		missing string
		leaves  []string
		skip    bool
	}{
		{name: "all", leaves: all},
		{name: "legacy_artifact", leaves: []string{
			"VM/none/env_options_apply_to_original_and_decoded_programs/original",
			"VM/none/env_options_apply_to_original_and_decoded_programs/decoded",
			"VM/full/env_options_apply_to_original_and_decoded_programs/original",
			"VM/full/env_options_apply_to_original_and_decoded_programs/decoded",
		}},
		{name: "composed_source", leaves: []string{"VM/source/basic/composed"}},
		{name: "composed_replacement", leaves: []string{"VM/source/basic/composed"}},
		{name: "composed_compile_fault", leaves: []string{"Compiler/basic/RETURN_7"}, failure: "expected compilation error, got none"},
		{name: "composed_program", leaves: []string{"VM/Program/fixed_program"}},
		{name: "subset", leaves: []string{"VM/source/full/matrix", "VM/source/none/matrix"}},
		{name: "single", leaves: []string{"VM/source/basic/matrix"}},
		{name: "missing", leaves: all, missing: "VM/source/basic/matrix"},
		{name: "excluded", leaves: []string{"VM/source/basic/matrix"}, skip: true},
		{name: "duplicate", failure: "duplicate optimization level none"},
		{name: "unsupported", failure: "unsupported optimization level 99"},
		{name: "empty", failure: "select at least one optimization level"},
		{name: "empty_compile_cases", failure: "compile-only matrix requires at least one case"},
		{name: "debug", leaves: []string{"VM/Debug/matrix", "VM/Debug/implicit_return"}},
		{name: "prebuilt", leaves: []string{"VM/Program/fixed_program"}},
		{name: "late_program_factory", leaves: []string{"VM/Program/fixed_program"}},
		{name: "late_sequence_factory", leaves: []string{"VM/Program/fixed_program/first"}},
		{name: "prebuilt_in_matrix", leaves: []string{"VM/source/basic/fixed_program"}, failure: "got prebuilt bytecode"},
		{name: "compile_only", leaves: []string{"Compiler/none/RETURN_NEVER_EXECUTED()", "Compiler/basic/RETURN_NEVER_EXECUTED()", "Compiler/full/RETURN_NEVER_EXECUTED()"}},
		{name: "legacy_compile_only", leaves: []string{"CompileOnly/VM/none/RETURN_NEVER_EXECUTED()", "CompileOnly/VM/full/RETURN_NEVER_EXECUTED()"}},
		{name: "compile_only_in_matrix", leaves: []string{"VM/source/basic/compile_probe"}, failure: "requires a result or runtime error expectation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := matrixChild(t, tc.name, "", tc.failure)
			if tc.missing != "" {
				if slices.Contains(matrixLeaves(t, log, "PASS"), tc.missing) {
					t.Fatalf("omitted Basic unexpectedly ran\n%s", log)
				}
				tc.leaves = slices.DeleteFunc(slices.Clone(tc.leaves), func(name string) bool { return name == tc.missing })
				t.Logf("required leaf %s is absent from the passing process", tc.missing)
			}
			status := "PASS"
			if tc.skip {
				status = "SKIP"
				if !strings.Contains(log, "intentional mode exclusion") || len(matrixLeaves(t, log, "PASS")) != 0 {
					t.Fatalf("exclusion supplied passing coverage or lost its reason\n%s", log)
				}
			} else if tc.failure != "" {
				status = "FAIL"
				if len(matrixLeaves(t, log, "PASS")) != 0 {
					t.Fatalf("invalid matrix supplied passing coverage\n%s", log)
				}
			}
			if got := matrixLeaves(t, log, status); !slices.Equal(got, tc.leaves) {
				t.Fatalf("%s leaves = %v, want %v\n%s", status, got, tc.leaves, log)
			}
		})
	}
}

func TestFixtureIsolationControls(t *testing.T) {
	if selected := os.Getenv(matrixControlKey); selected != "" {
		runMatrixControl(t, selected)
		return
	}

	for _, tc := range []struct {
		name      string
		selection string
		failure   string
		passed    []string
		failed    []string
	}{
		{
			name: "fresh", passed: []string{"VM/source/full/fixture", "VM/source/basic/fixture", "VM/source/none/fixture"},
		},
		{
			name: "shared", failure: "host entries = 2, want 1", passed: []string{"VM/source/full/fixture"},
			failed: []string{"VM/source/basic/fixture", "VM/source/none/fixture"},
		},
		{
			name: "artifact", passed: []string{"VM/source/basic/json/fixture/original", "VM/source/basic/json/fixture/decoded"},
		},
		{
			name: "shared_artifact", failure: "host entries = 2, want 1", passed: []string{"VM/source/basic/json/fixture/original"},
			failed: []string{"VM/source/basic/json/fixture/decoded"},
		},
		{
			name: "fixture_error", failure: "execution fixture construction: effect sentinel", failed: []string{"VM/source/basic/fixture"},
		},
		{
			name: "environment_error", failure: "environment construction", failed: []string{"VM/source/basic/fixture"},
		},
		{
			name: "sequence", passed: []string{
				"VM/source/full/sequence/first", "VM/source/full/sequence/fault", "VM/source/full/sequence/final",
				"VM/source/basic/sequence/first", "VM/source/basic/sequence/fault", "VM/source/basic/sequence/final",
			},
		},
		{
			name: "sequence_effect", failure: "fault effects = 1 calls and 1 close, want 2 call and 1 close",
			passed: []string{"VM/source/basic/sequence/first", "VM/source/basic/sequence/final"},
			failed: []string{"VM/source/basic/sequence/fault"},
		},
		{
			name: "sequence_close", failure: "result close: fixture close error",
			passed: []string{"VM/source/basic/sequence/fault", "VM/source/basic/sequence/final"},
			failed: []string{"VM/source/basic/sequence/first"},
		},
		{
			name: "sequence_selection", selection: "/^VM$/^source$/^basic$/^sequence$/^fault$",
			failure: "prerequisite sequence step did not execute", failed: []string{"VM/source/basic/sequence/fault"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := matrixChild(t, tc.name, tc.selection, tc.failure)
			if got := matrixLeaves(t, log, "PASS"); !slices.Equal(got, tc.passed) {
				t.Fatalf("passing leaves = %v, want %v\n%s", got, tc.passed, log)
			}
			if got := matrixLeaves(t, log, "FAIL"); !slices.Equal(got, tc.failed) {
				t.Fatalf("failing leaves = %v, want %v\n%s", got, tc.failed, log)
			}
			if strings.Contains(log, "effects ran after setup failure") {
				t.Fatalf("constructor failure reached the effect check\n%s", log)
			}
		})
	}
}

func matrixChild(t *testing.T, control, selection, failure string) string {
	t.Helper()

	parent, _, _ := strings.Cut(t.Name(), "/")
	cpu := fmt.Sprintf("-test.cpu=%d", goruntime.GOMAXPROCS(0))
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+parent+"$"+selection, "-test.v", cpu)
	cmd.Env = append(os.Environ(), matrixControlKey+"="+control)
	data, err := cmd.CombinedOutput()
	log := string(data)
	if failure != "" {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(log, failure) {
			t.Fatalf("child result = %v, want failure %q\n%s", err, failure, log)
		}
	} else if err != nil {
		t.Fatalf("child failed: %v\n%s", err, log)
	}

	return log
}

func matrixLeaves(t *testing.T, log, status string) []string {
	t.Helper()
	parent, _, _ := strings.Cut(t.Name(), "/")
	var names []string
	results := make(map[string]string)
	parents := make(map[string]bool)
	for line := range strings.SplitSeq(log, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		name, isChild := strings.CutPrefix(fields[2], parent+"/")
		if !isChild {
			continue
		}
		switch fields[0] {
		case "===":
			if fields[1] == "RUN" {
				names = append(names, name)
				for path := name; strings.Contains(path, "/"); {
					path = path[:strings.LastIndexByte(path, '/')]
					parents[path] = true
				}
			}
		case "---":
			results[name] = strings.TrimSuffix(fields[1], ":")
		}
	}

	var leaves []string
	for _, name := range names {
		if !parents[name] && results[name] == status {
			leaves = append(leaves, name)
		}
	}

	return leaves
}

func runMatrixControl(t *testing.T, name string) {
	t.Helper()

	cases := []spec.Spec{Native("RETURN 7", int64(7), "matrix")}
	switch name {
	case "legacy_artifact":
		runRoundTripEnvironmentControl(t)
	case "composed_source", "composed_replacement":
		base := spec.NewSpec("RETURN 7", "composed")
		expectation := Native("", int64(7))
		if name == "composed_replacement" {
			expectation = Native("RETURN 8", int64(8))
		}
		RunSpecsLevels(t, []spec.Spec{spec.Compose(base, expectation)}, compiler.Basic)
	case "composed_compile_fault":
		base := spec.NewSpec("RETURN 7")
		fault := spec.NewSpec("").Expect().CompileError(assert.ShouldBeError)
		compile.RunSpecsLevels(t, []spec.Spec{spec.Compose(base, fault)}, compiler.Basic)
	case "all":
		RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
	case "missing", "subset":
		levels := []compiler.OptimizationLevel{compiler.Full, compiler.None}
		if name == "missing" {
			slices.Reverse(levels)
		}
		RunSpecsLevels(t, cases, levels...)
	case "single":
		RunSpecsLevels(t, cases, compiler.Basic)
	case "excluded":
		RunSpecsLevels(t, []spec.Spec{cases[0].Skip("intentional mode exclusion")}, compiler.Basic)
	case "duplicate":
		RunSpecsLevels(t, cases, compiler.None, compiler.None)
	case "unsupported":
		RunSpecsLevels(t, cases, compiler.None, compiler.OptimizationLevel(99))
	case "empty":
		RunSpecsLevels(t, cases)
	case "empty_compile_cases":
		compile.RunSpecsLevels(t, nil, compiler.Basic)
	case "debug":
		RunDebugSpecs(t, append(cases, Native("// comment only", nil, "implicit return")))
	case "prebuilt", "composed_program", "prebuilt_in_matrix", "late_program_factory", "late_sequence_factory":
		program := &bytecode.Program{
			ISAVersion: bytecode.Version, Constants: []runtime.Value{runtime.Int(7)}, Registers: 1,
			Bytecode: []bytecode.Instruction{
				bytecode.NewInstruction(bytecode.OpLoadConst, bytecode.NewRegister(0), bytecode.NewConstant(0)),
				bytecode.NewInstruction(bytecode.OpReturn, bytecode.NewRegister(0)),
			},
		}
		fixed := spec.NewSpecWith(spec.NewProgramInput(program, "fixed program")).Expect().ExecNative(int64(7))
		switch name {
		case "composed_program":
			RunSpecs(t, []spec.Spec{spec.Compose(fixed, Native("", int64(7)))})
		case "prebuilt":
			RunSpecs(t, []spec.Spec{fixed})
		case "prebuilt_in_matrix":
			RunSpecsLevels(t, []spec.Spec{fixed}, compiler.Basic)
		case "late_program_factory":
			calls := 0
			RunSpecFactory(t, func() []spec.Spec {
				calls++
				if calls == 1 {
					return nil
				}
				return []spec.Spec{fixed}
			})
		case "late_sequence_factory":
			calls := 0
			RunSequenceFactory(t, func() []spec.Sequence {
				calls++
				if calls == 1 {
					return nil
				}
				return []spec.Sequence{{Base: fixed.Base, Steps: []spec.SequenceStep{spec.NativeStep("first", int64(7))}}}
			})
		}
	case "compile_only", "compile_only_in_matrix", "legacy_compile_only":
		compileCase := spec.NewSpec("RETURN NEVER_EXECUTED()", "compile probe").Expect().Compile(assert.ShouldNotBeNil)
		switch name {
		case "compile_only":
			compile.RunSpecsLevels(t, []spec.Spec{compileCase}, spec.AllOptimizationLevels()...)
		case "compile_only_in_matrix":
			RunSpecsLevels(t, []spec.Spec{compileCase}, compiler.Basic)
		case "legacy_compile_only":
			RunSpecs(t, []spec.Spec{compileCase})
		}
	case "fresh", "shared", "artifact", "shared_artifact":
		runMutableFixtureControl(t, name)
	case "fixture_error", "environment_error":
		runFixtureSetupControl(t, name)
	case "sequence", "sequence_effect", "sequence_close", "sequence_selection":
		runSequenceFixtureControl(t, name)
	default:
		t.Fatalf("unknown matrix control %q", name)
	}
}

func runMutableFixtureControl(t *testing.T, name string) {
	t.Helper()

	artifact := name == "artifact" || name == "shared_artifact"
	makeFixture := func(*testing.T) (spec.Fixture, error) {
		param := runtime.NewArrayWith(runtime.Int(7))
		var calls []runtime.Int
		var resource *controlResource
		return spec.Fixture{
			Env: []vm.EnvironmentOption{
				vm.WithParam("items", param),
				vm.WithFunction("MUTATE", func(ctx context.Context, args ...runtime.Value) (runtime.Value, error) {
					if len(args) != 1 || args[0] != param {
						return nil, fmt.Errorf("MUTATE expected the fixture's array, got %v", args)
					}
					value, err := param.At(ctx, 0)
					if err != nil {
						return nil, err
					}
					calls = append(calls, value.(runtime.Int))
					if err := param.SetAt(ctx, 0, value.(runtime.Int)+1); err != nil {
						return nil, err
					}
					if artifact {
						resource = &controlResource{Value: value, data: value.String()}
						return resource, nil
					}

					return value, nil
				}),
			},
			After: func(t *testing.T) {
				t.Helper()
				if len(calls) != 1 {
					t.Errorf("host entries = %d, want 1", len(calls))
				}
				if !slices.Equal(calls, []runtime.Int{7}) {
					t.Errorf("host arguments contained %v, want [7]", calls)
				}
				value, err := param.At(t.Context(), 0)
				if err != nil || value != runtime.Int(8) {
					t.Errorf("mutated parameter = %v, error = %v, want 8", value, err)
				}
				if artifact && (resource == nil || resource.closes != 1 || resource.marshals != 1) {
					t.Errorf("artifact resource = %+v, want one marshal and one close", resource)
				}
			},
		}, nil
	}
	factory := spec.FixtureFactory(makeFixture)
	if name == "shared" || name == "shared_artifact" {
		shared, _ := makeFixture(t)
		factory = func(*testing.T) (spec.Fixture, error) { return shared, nil }
	}

	const query = "RETURN MUTATE(@items)"
	if artifact {
		RunRoundTripsLevels(t, []RoundTrip{{Input: spec.NewExpressionInput(query), Expected: 7, Description: "fixture", Fixture: factory}}, compiler.Basic)
	} else {
		RunSpecsLevels(t, []spec.Spec{Native(query, int64(7), "fixture").WithFixture(factory)}, compiler.Full, compiler.Basic, compiler.None)
	}
}

func runFixtureSetupControl(t *testing.T, name string) {
	t.Helper()

	sentinel := errors.New("effect sentinel")
	fixture := func(*testing.T) (spec.Fixture, error) {
		result := spec.Fixture{After: func(t *testing.T) { t.Error("effects ran after setup failure") }}
		if name == "fixture_error" {
			return result, sentinel
		}

		result.Env = []vm.EnvironmentOption{vm.WithParam("", runtime.Int(7))}
		return result, nil
	}
	RunSpecsLevels(t, []spec.Spec{ErrorAs("RETURN FAULT()", sentinel, "fixture").WithFixture(fixture)}, compiler.Basic)
}

func runSequenceFixtureControl(t *testing.T, name string) {
	t.Helper()

	sentinel := errors.New("sequence execution fault")
	sequence := spec.NewSequence("RETURN STEP(@fault)", "sequence")
	sequence.Fixture = func(*testing.T) (spec.SequenceFixture, error) {
		var calls, faults int
		var firstResult string
		var resource *controlResource
		stepFn := vm.WithFunction("STEP", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
			calls++
			if args[0] == runtime.True {
				faults++
				return nil, sentinel
			}
			if calls == 1 {
				resource = &controlResource{Value: runtime.Int(1)}
				if name == "sequence_close" {
					resource.closeErr = errors.New("fixture close error")
				}
			}
			return runtime.Int(calls), nil
		})
		first := spec.InspectResultStep("first", func(t *testing.T, result *vm.Result) {
			vm.TrackLegacy(result, resource)
			firstResult = fmt.Sprintf("%p", result)
			if result.Root() != runtime.Int(1) || resource.closes != 0 {
				t.Fatalf("first result = %v, closes = %d, want Int(1) and zero closes", result.Root(), resource.closes)
			}
		})
		first.After = func(t *testing.T) {
			if resource.closes != 1 {
				t.Errorf("before next step, close count = %d, want 1", resource.closes)
			}
		}
		fault := spec.ErrorStep("fault", assert.ShouldMatchError, sentinel)
		fault.Env = []vm.EnvironmentOption{vm.WithParam("fault", runtime.True)}
		fault.After = func(t *testing.T) {
			expected := 1
			if name == "sequence_effect" {
				expected = 2
			}
			if faults != expected || resource.closes != 1 {
				t.Errorf("fault effects = %d calls and %d close, want %d call and 1 close", faults, resource.closes, expected)
			}
		}
		final := spec.InspectResultStep("final", func(t *testing.T, result *vm.Result) {
			if got := fmt.Sprintf("%p", result); got != firstResult {
				t.Errorf("benchmark result identity changed from %s to %s across the sequence", firstResult, got)
			}
			if result.Root() != runtime.Int(3) || resource.closes != 1 {
				t.Errorf("final result = %v, closes = %d, want Int(3) and one close", result.Root(), resource.closes)
			}
		})

		return spec.SequenceFixture{
			Fixture: spec.Fixture{
				Env: []vm.EnvironmentOption{stepFn, vm.WithParam("fault", runtime.False)},
				VM:  []vm.Option{vm.WithTesting(vmtest.WithBenchmarkMode())},
				After: func(t *testing.T) {
					if resource != nil && resource.closes != 1 {
						t.Errorf("after VM close, resource closes = %d, want 1", resource.closes)
					}
				},
			},
			Steps: []spec.SequenceStep{first, fault, final},
		}, nil
	}
	levels := []compiler.OptimizationLevel{compiler.Basic}
	if name == "sequence" {
		levels = []compiler.OptimizationLevel{compiler.Full, compiler.Basic}
	}
	RunSequencesLevels(t, []spec.Sequence{sequence}, levels...)
}

func TestSiblingSpecOptions(t *testing.T) {
	for _, method := range []string{"builder", "compose"} {
		t.Run(method, func(t *testing.T) {
			base := Native("RETURN @value", int64(1), "first sibling")
			// Spare capacity exposes an append that overwrites a sibling's options.
			base.Exec.Env = make([]vm.EnvironmentOption, 0, 1)
			base.Exec.VM = make([]vm.Option, 0, 1)
			extend := func(value runtime.Int, limit int) spec.Spec {
				param, cache := vm.WithParam("value", value), vm.WithShapeCacheLimit(limit)
				if method == "compose" {
					return spec.Compose(base, spec.NewSpec("").Env(param).VM(cache))
				}
				return base.Env(param).VM(cache)
			}
			first := extend(1, 1)
			t.Run("environment", func(t *testing.T) {
				_ = extend(2, 1)
				RunSpecsLevels(t, []spec.Spec{first}, compiler.Basic)
			})
			t.Run("vm", func(t *testing.T) {
				_ = extend(1, 0)
				RunSpecsLevels(t, []spec.Spec{first}, compiler.Basic)
			})
		})
	}
}
