package vm_test

import (
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestWarmupClearsStaleHostCacheAcrossEnvironments(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.BaseSpec{
					Input: spec.NewExpressionInput("RETURN F()"),
				},
				Steps: []spec.SequenceStep{
					{
						Name: "with function",
						Env: []vm.EnvironmentOption{
							vm.WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
								return runtime.NewInt(7), nil
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 7),
					},
					{
						Name: "missing function",
						EnvFactory: func() (*vm.Environment, error) {
							return vm.NewDefaultEnvironment(), nil
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "unresolved function"}),
					},
				},
			},
		}
	})
}

func TestWarmupRebindsWhenEnvironmentFunctionNamesMatch(t *testing.T) {
	sequence := spec.NewSequence("RETURN F()", "rebind same function name")
	sequence.Fixture = func(*testing.T) (spec.SequenceFixture, error) {
		var calls []int64
		first := spec.NativeStep("env a", int64(1))
		second := spec.NativeStep("env b", int64(2))
		for i, step := range []*spec.SequenceStep{&first, &second} {
			value := int64(i + 1)
			step.Env = []vm.EnvironmentOption{vm.WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
				calls = append(calls, value)
				return runtime.Int(value), nil
			})}
		}
		first.After = func(t *testing.T) {
			if !slices.Equal(calls, []int64{1}) {
				t.Errorf("first step calls = %v, want [1]", calls)
			}
		}
		second.After = func(t *testing.T) {
			if !slices.Equal(calls, []int64{1, 2}) {
				t.Errorf("shared sequence calls = %v, want [1 2]", calls)
			}
		}

		return spec.SequenceFixture{Steps: []spec.SequenceStep{first, second}}, nil
	}
	RunSequencesLevels(t, []spec.Sequence{sequence}, spec.AllOptimizationLevels()...)
}

func TestWarmupRebindThrashesAcrossSameNamedHostImplementations(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec("RETURN F()"),
				Steps: []spec.SequenceStep{
					{
						Name: "env a",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(1), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 1),
					},
					{
						Name: "env b",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(2), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 2),
					},
					{
						Name: "env a again",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(1), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 1),
					},
				},
			},
		}
	})
}

func TestWarmupRebindSwitchesBetweenFixedArityAndVarargImplementations(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec("RETURN F(1, 2)"),
				Steps: []spec.SequenceStep{
					{
						Name: "fixed arity",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A2().Add("F", func(runtime.CallContext, runtime.Value, runtime.Value) (runtime.Value, error) {
									return runtime.NewInt(12), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 12),
					},
					{
						Name: "vararg",
						Env: []vm.EnvironmentOption{
							vm.WithFunction("F", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
								return runtime.NewInt(102), nil
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 102),
					},
					{
						Name: "fixed arity again",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A2().Add("F", func(runtime.CallContext, runtime.Value, runtime.Value) (runtime.Value, error) {
									return runtime.NewInt(22), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 22),
					},
				},
			},
		}
	})
}

func TestWarmupRepeatedMissingRunsAfterSuccessRecoverCleanly(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec("RETURN F()"),
				Steps: []spec.SequenceStep{
					{
						Name: "valid",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(7), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 7),
					},
					{
						Name: "missing first",
						EnvFactory: func() (*vm.Environment, error) {
							return vm.NewDefaultEnvironment(), nil
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "unresolved function"}),
					},
					{
						Name: "missing second",
						EnvFactory: func() (*vm.Environment, error) {
							return vm.NewDefaultEnvironment(), nil
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "unresolved function"}),
					},
					{
						Name: "recovered",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(9), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 9),
					},
				},
			},
		}
	})
}

func TestWarmupArityMismatchProducesDescriptiveError(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec("RETURN F(1, 2)"),
				Steps: []spec.SequenceStep{
					{
						Name: "arity mismatch",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A1().Add("F", func(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
									return arg, nil
								})
							}),
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{
							Message: "invalid number of arguments",
							Contains: []string{
								"wrong number of arguments in call to F",
								"Note: F expects 1 argument, but got 2",
								"Hint: Pass 1 argument to F",
							},
						}),
					},
				},
			},
		}
	})
}

func TestWarmupOverloadArityMismatchListsAvailableAritiesDeterministically(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec("RETURN F(1, 2)"),
				Steps: []spec.SequenceStep{
					{
						Name: "arity mismatch",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A3().Add("F", func(runtime.CallContext, runtime.Value, runtime.Value, runtime.Value) (runtime.Value, error) {
									return runtime.None, nil
								})
								fns.A1().Add("F", func(runtime.CallContext, runtime.Value) (runtime.Value, error) {
									return runtime.None, nil
								})
							}),
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{
							Message: "invalid number of arguments",
							Contains: []string{
								"Note: F expects 1 or 3 arguments, but got 2",
								"Hint: Pass 1 or 3 arguments to F",
							},
						}),
					},
				},
			},
		}
	})
}

func TestWarmupArityMismatchRecovery(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec("RETURN F(1, 2)"),
				Steps: []spec.SequenceStep{
					{
						Name: "correct arity",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A2().Add("F", func(_ runtime.CallContext, a, b runtime.Value) (runtime.Value, error) {
									return runtime.NewInt(12), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 12),
					},
					{
						Name: "wrong arity",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A1().Add("F", func(_ runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
									return arg, nil
								})
							}),
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "invalid number of arguments"}),
					},
					{
						Name: "recovered",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A2().Add("F", func(_ runtime.CallContext, a, b runtime.Value) (runtime.Value, error) {
									return runtime.NewInt(22), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqual, 22),
					},
				},
			},
		}
	})
}

func TestWarmupTrulyMissingFunctionStillReportsUnresolved(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec("RETURN G(1)"),
				Steps: []spec.SequenceStep{
					{
						Name: "truly missing",
						EnvFactory: func() (*vm.Environment, error) {
							return vm.NewDefaultEnvironment(), nil
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "unresolved function"}),
					},
				},
			},
		}
	})
}

func TestWarmupMultiCallsiteRecoveryAfterPartialMissingRun(t *testing.T) {
	RunSequenceFactory(t, func() []spec.Sequence {
		return []spec.Sequence{
			{
				Base: spec.NewBaseSpec(`
LET a = F()
LET b = G()
LET c = F()
RETURN [a, b, c]
`,
				),
				Steps: []spec.SequenceStep{
					{
						Name: "all functions",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(1), nil
								})
								fns.A0().Add("G", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(2), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqualJSON, []any{1, 2, 1}),
					},
					{
						Name: "missing g",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(20), nil
								})
							}),
						},
						Error: spec.NewExpectation(ShouldBeRuntimeError, &ExpectedRuntimeError{Message: "unresolved function"}),
					},
					{
						Name: "recovered",
						Env: []vm.EnvironmentOption{
							vm.WithFunctionsRegistrar(func(fns runtime.FunctionDefs) {
								fns.A0().Add("F", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(30), nil
								})
								fns.A0().Add("G", func(runtime.CallContext) (runtime.Value, error) {
									return runtime.NewInt(40), nil
								})
							}),
						},
						Result: spec.NewExpectation(assert.ShouldEqualJSON, []any{30, 40, 30}),
					},
				},
			},
		}
	})
}
