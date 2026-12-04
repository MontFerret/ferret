package spec

import (
	"fmt"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type SequenceRunner struct {
	Name     string
	Compiler *compiler.Compiler
	Source   *SourceCompiler
	Env      []vm.EnvironmentOption
}

func NewSequenceRunner(suite string, opts ...compiler.Option) *SequenceRunner {
	return &SequenceRunner{
		Name:     suite,
		Compiler: mustNewCompiler(opts...),
	}
}

func (r *SequenceRunner) Run(t *testing.T, sequences []Sequence) {
	t.Helper()

	std := Stdlib()

	for _, sequence := range sequences {
		suiteName := sequence.Base.SuiteName(r.Name)
		if r.Source != nil {
			suiteName = r.Name + "/" + sequence.Base.CaseName()
		}

		t.Run(suiteName, func(t *testing.T) {
			if sequence.Base.SkipInfo.Active {
				t.Skip(sequence.Base.SkipInfo.Reason)
			}

			var prog *bytecode.Program

			defer func() {
				if recovered := recover(); recovered != nil {
					PrintDebug(t, suiteName, prog)
					t.Fatalf("panic: %v", recovered)
				}
			}()

			var err error
			if r.Source != nil {
				prog, err = r.Source.Resolve(t, suiteName, sequence.Base.Input)
			} else {
				if sequence.Base.Input.Source.Build != nil {
					t.Log(sequence.Base.Input.Origin())
				}
				prog, err = sequence.Base.Input.Resolve(t, suiteName, r.Compiler)
			}
			if err != nil {
				if sequence.Base.DebugOutput {
					PrintError(t, err)
				}

				t.Fatalf("unexpected compilation error:\n%s", diagnostics.Format(err))
			}

			var fixture SequenceFixture
			if sequence.Fixture != nil {
				fixture, err = sequence.Fixture(t)
				if err != nil {
					t.Fatalf("sequence fixture construction: %v", err)
				}
			}

			steps := slices.Concat(sequence.Steps, fixture.Steps)
			if r.Source != nil && len(steps) == 0 {
				t.Fatal("source sequence requires at least one execution step")
			}

			sequence.Env = slices.Concat(sequence.Env, fixture.Env)
			instance, err := vm.NewWith(prog, slices.Concat(sequence.VM, fixture.VM)...)
			if err != nil {
				t.Fatalf("unexpected VM constructor error: %v", err)
			}
			attempted := 0
			defer func() {
				if attempted > 0 && fixture.After != nil {
					fixture.After(t)
				}
			}()
			defer reportClose(t, "VM", instance.Close)

			for i, step := range steps {
				stepName := step.Name
				if stepName == "" {
					stepName = fmt.Sprintf("Step %d", i+1)
				}

				t.Run(stepName, func(t *testing.T) {
					if r.Source != nil && attempted != i {
						t.Fatal("prerequisite sequence step did not execute; select the whole sequence")
					}
					r.runStep(t, suiteName, prog, std, instance, sequence, step, &attempted)
				})
			}

			if sequence.Base.DebugOutput {
				PrintDebug(t, suiteName, prog)
			}
		})
	}
}

func (r *SequenceRunner) runStep(
	t *testing.T,
	suiteName string,
	prog *bytecode.Program,
	std runtime.Namespace,
	instance *vm.VM,
	sequence Sequence,
	step SequenceStep,
	attempted *int,
) {
	t.Helper()

	if step.Error.openResult || step.Panic.openResult {
		t.Fatal("open result expectation requires an execution result")
	}

	if step.Result.openResult && !step.Result.Defined() {
		t.Fatal("open result expectation requires a callback")
	}

	if countStepExpectations(step) != 1 {
		t.Fatal("sequence step must define exactly one of result, error, or panic expectation")
	}

	defer func() {
		if recovered := recover(); recovered != nil {
			PrintDebug(t, suiteName, prog)
			t.Fatalf("panic: %v", recovered)
		}
	}()

	env, err := r.newStepEnvironment(std, sequence, step)
	if err != nil {
		t.Fatalf("environment construction: %v", err)
	}
	// t.Run returns after result closure and step observation, including on failure.
	*attempted++
	if step.After != nil {
		defer step.After(t)
	}

	if step.Panic.Defined() {
		r.runPanicStep(t, instance, env, step)
		return
	}
	assertExecution(t, instance, env, false, Outcomes{Result: step.Result, Error: step.Error})
}

func (r *SequenceRunner) newStepEnvironment(ns runtime.Namespace, sequence Sequence, step SequenceStep) (*vm.Environment, error) {
	if step.EnvFactory != nil {
		env, err := step.EnvFactory()
		if env == nil && err == nil {
			return nil, fmt.Errorf("step environment factory returned nil")
		}
		return env, err
	}

	opts := []vm.EnvironmentOption{
		vm.WithNamespace(ns),
	}

	if len(r.Env) > 0 {
		opts = append(opts, r.Env...)
	}

	if len(sequence.Env) > 0 {
		opts = append(opts, sequence.Env...)
	}

	if len(step.Env) > 0 {
		opts = append(opts, step.Env...)
	}

	return vm.NewEnvironment(opts)
}

func (r *SequenceRunner) runPanicStep(t *testing.T, instance *vm.VM, env *vm.Environment, step SequenceStep) {
	t.Helper()

	ctx := newTestContext()
	var out *vm.Result
	var err error
	var panicked any
	func() {
		defer func() { panicked = recover() }()
		out, err = instance.Run(ctx, env)
	}()
	if out != nil {
		defer reportClose(t, "result", out.Close)
	}
	if err != nil {
		t.Fatalf("unexpected runtime error: %v", err)
	}
	if panicked == nil {
		t.Fatal("expected execution panic, got none")
	}
	step.Panic.Assert(t, panicked)
}

func countStepExpectations(step SequenceStep) int {
	count := 0

	if step.Result.Defined() {
		count++
	}

	if step.Error.Defined() {
		count++
	}

	if step.Panic.Defined() {
		count++
	}

	return count
}
