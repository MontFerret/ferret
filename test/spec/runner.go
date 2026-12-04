package spec

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type Runner struct {
	Name     string
	Compiler *compiler.Compiler
	Env      []vm.EnvironmentOption
}

func NewRunner(suite string, opts ...compiler.Option) *Runner {
	return &Runner{
		Name:     suite,
		Compiler: mustNewCompiler(opts...),
	}
}

func (r *Runner) Run(t *testing.T, specs []Spec) {
	t.Helper()

	std := Stdlib()

	for _, spec := range specs {
		suiteName := spec.SuiteName(r.Name)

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

			var prog *bytecode.Program

			defer func() {
				if recovered := recover(); recovered != nil {
					PrintDebug(t, suiteName, prog)
					t.Fatalf("panic: %v", recovered)
				}
			}()

			prog, err := spec.Base.Input.resolveFixture(t, suiteName, r.Compiler)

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

			if !spec.Exec.Result.Defined() && !spec.Exec.Error.Defined() {
				return
			}

			options := []vm.EnvironmentOption{
				vm.WithNamespace(std),
			}

			if len(r.Env) > 0 {
				options = append(options, r.Env...)
			}

			if len(spec.Exec.Env) > 0 {
				options = append(options, spec.Exec.Env...)
			}

			instance, err := vm.NewWith(prog, spec.Exec.VM...)
			if err != nil {
				t.Fatalf("VM construction: %v", err)
			}
			assertProgram(t, instance, spec.Exec, options)

			if spec.Base.DebugOutput {
				PrintDebug(t, suiteName, prog)
			}
		})
	}
}
