package spec

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type Runner struct {
	Compiler    *compiler.Compiler
	Source      *SourceCompiler
	Name        string
	Env         []vm.EnvironmentOption
	CompileOnly bool
}

func NewRunner(suite string, opts ...compiler.Option) *Runner {
	return &Runner{
		Name:     suite,
		Compiler: mustNewCompiler(opts...),
	}
}

func (r *Runner) Run(t *testing.T, specs []Spec) {
	t.Helper()

	var std runtime.Namespace
	if !r.CompileOnly {
		std = Stdlib()
	}

	for _, spec := range specs {
		executes := spec.Exec.Result.Defined() || spec.Exec.Error.Defined()
		hasExecution := executes || spec.Exec.Result.openResult || spec.Exec.Error.openResult || spec.Exec.Fixture != nil
		suiteName := spec.SuiteName(r.Name)
		if r.Source != nil && !r.CompileOnly {
			suiteName = r.Name + "/" + spec.Base.CaseName()
		} else if !r.CompileOnly && !hasExecution {
			suiteName = spec.SuiteName("CompileOnly/" + r.Name)
		}

		t.Run(suiteName, func(t *testing.T) {
			if spec.Base.SkipInfo.Active {
				t.Skip(spec.Base.SkipInfo.Reason)
			}

			if spec.Compile.Result.openResult || spec.Compile.Error.openResult || spec.Exec.Error.openResult {
				t.Fatal("open result expectation requires an execution result")
			}

			if spec.Exec.Result.openResult && (spec.Exec.RawOutput || !spec.Exec.Result.Defined()) {
				t.Fatal("open result expectation requires a callback and cannot use raw output")
			}

			if spec.Compile.Error.Defined() && (spec.Compile.Result.Defined() || spec.Exec.Result.Defined() || spec.Exec.Error.Defined()) {
				t.Fatal("fixture expects both compilation failure and successful compilation")
			}
			if spec.Exec.Result.Defined() && spec.Exec.Error.Defined() {
				t.Fatal("fixture expects both an execution result and an execution error")
			}

			if r.CompileOnly && (executes || spec.Exec.Fixture != nil) {
				t.Fatal("compile-only case cannot define an execution expectation or fixture")
			}

			if !executes && (spec.Exec.Fixture != nil || (r.Source != nil && !r.CompileOnly)) {
				t.Fatal("execution case requires a result or runtime error expectation")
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
				prog, err = r.Source.Resolve(t, suiteName, spec.Base.Input)
			} else {
				if spec.Base.Input.Source.Build != nil {
					t.Log(spec.Base.Input.Origin())
				}
				prog, err = spec.Base.Input.Resolve(t, suiteName, r.Compiler)
			}

			if err != nil {
				if spec.Base.DebugOutput {
					PrintError(t, err)
				}

				if spec.Compile.Error.Defined() {
					spec.Compile.Error.Assert(t, err)
					return
				}

				t.Fatalf("unexpected compilation error:\n%s", diagnostics.Format(err))
			}

			if spec.Compile.Error.Defined() {
				t.Fatal("expected compilation error, got none")
			}

			if spec.Compile.Result.Defined() {
				spec.Compile.Result.Assert(t, prog)
			}

			if !executes {
				return
			}

			AssertProgram(t, prog, spec.Exec, std, r.Env)

			if spec.Base.DebugOutput {
				PrintDebug(t, suiteName, prog)
			}
		})
	}
}
