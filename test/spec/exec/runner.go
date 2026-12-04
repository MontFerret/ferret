package exec

import (
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

var legacyLevels = [...]compiler.OptimizationLevel{compiler.None, compiler.Full}

func RunSpecsWith(t *testing.T, name string, c *compiler.Compiler, specs []spec.Spec, opts ...vm.EnvironmentOption) {
	runner := spec.Runner{
		Name:     name,
		Compiler: c,
		Env:      opts,
	}

	runner.Run(t, specs)
}

func RunSpecs(t *testing.T, specs []spec.Spec, opts ...vm.EnvironmentOption) {
	t.Helper()

	configs, programs := partitionPrograms(specs, specInput)
	for _, level := range legacyLevels {
		runLegacySpecs(t, configs, level, opts)
	}
	if len(programs) > 0 {
		RunProgramSpecs(t, programs, opts...)
	}
}

func RunSpecFactory(t *testing.T, factory func() []spec.Spec, opts ...vm.EnvironmentOption) {
	t.Helper()

	for _, level := range legacyLevels {
		configs, programs := partitionPrograms(factory(), specInput)
		runLegacySpecs(t, configs, level, opts)
		if len(programs) > 0 {
			RunProgramSpecs(t, programs, opts...)
		}
	}
}

// RunSpecsLevels runs required source execution cases at explicitly chosen levels.
func RunSpecsLevels(t *testing.T, cases []spec.Spec, levels ...compiler.OptimizationLevel) {
	t.Helper()
	if len(cases) == 0 {
		t.Fatal("source execution matrix requires at least one case")
	}

	spec.RunOptimizationLevels(t, levels, func(c *spec.SourceCompiler) {
		runner := spec.Runner{Name: "VM/source/" + c.Level().String(), Source: c}
		runner.Run(t, cases)
	})
}

// RunDebugSpecs executes direct source with source-level debugger metadata.
func RunDebugSpecs(t *testing.T, cases []spec.Spec, opts ...vm.EnvironmentOption) {
	t.Helper()
	if len(cases) == 0 {
		t.Fatal("debug execution requires at least one case")
	}

	runner := spec.Runner{Name: "VM/Debug", Source: spec.NewDebugCompiler(t), Env: opts}
	runner.Run(t, cases)
}

func RunProgramSpecs(t *testing.T, specs []spec.Spec, opts ...vm.EnvironmentOption) {
	t.Helper()

	for _, tc := range specs {
		if tc.Base.Input.Source.Build == nil {
			t.Fatalf("VM/Program requires a program input, got %s", tc.Base.Input.Origin())
		}
	}
	RunSpecsWith(t, "VM/Program", mustNewCompiler(t, compiler.WithOptimizationLevel(compiler.None)), specs, opts...)
}

func runLegacySpecs(t *testing.T, specs []spec.Spec, level compiler.OptimizationLevel, opts []vm.EnvironmentOption) {
	t.Helper()
	if len(specs) > 0 {
		RunSpecsWith(t, fmt.Sprintf("VM/%s", level), mustNewCompiler(t, compiler.WithOptimizationLevel(level)), specs, opts...)
	}
}

func specInput(tc spec.Spec) spec.Input {
	return tc.Base.Input
}

func partitionPrograms[T any](cases []T, input func(T) spec.Input) (configured, fixed []T) {
	for i, tc := range cases {
		if !input(tc).IsPrebuilt() {
			continue
		}

		// Most callers only supply source. Keep their slice until a partition is needed.
		configured = append([]T(nil), cases[:i]...)
		for _, candidate := range cases[i:] {
			if input(candidate).IsPrebuilt() {
				fixed = append(fixed, candidate)
			} else {
				configured = append(configured, candidate)
			}
		}
		return configured, fixed
	}
	return cases, nil
}
