package exec

import (
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
)

func RunSequencesWith(t *testing.T, level compiler.OptimizationLevel, sequences []spec.Sequence, opts ...vm.EnvironmentOption) {
	t.Helper()

	runner := spec.SequenceRunner{
		Name:     fmt.Sprintf("VM/%s", level),
		Compiler: mustNewCompiler(t, compiler.WithOptimizationLevel(level)),
		Env:      opts,
	}

	runner.Run(t, sequences)
}

func RunSequences(t *testing.T, sequences []spec.Sequence, opts ...vm.EnvironmentOption) {
	t.Helper()

	configs, programs := partitionPrograms(sequences, sequenceInput)
	if len(configs) > 0 {
		for _, level := range legacyLevels {
			RunSequencesWith(t, level, configs, opts...)
		}
	}
	runProgramSequences(t, programs, opts)
}

func RunSequenceFactory(t *testing.T, factory func() []spec.Sequence, opts ...vm.EnvironmentOption) {
	t.Helper()

	for _, level := range legacyLevels {
		configs, programs := partitionPrograms(factory(), sequenceInput)
		if len(configs) > 0 {
			RunSequencesWith(t, level, configs, opts...)
		}
		runProgramSequences(t, programs, opts)
	}
}

// RunSequencesLevels runs required source sequences at explicitly chosen levels.
func RunSequencesLevels(t *testing.T, sequences []spec.Sequence, levels ...compiler.OptimizationLevel) {
	t.Helper()
	if len(sequences) == 0 {
		t.Fatal("source sequence matrix requires at least one sequence")
	}

	spec.RunOptimizationLevels(t, levels, func(c *spec.SourceCompiler) {
		runner := spec.SequenceRunner{Name: "VM/source/" + c.Level().String(), Source: c}
		runner.Run(t, sequences)
	})
}

func sequenceInput(tc spec.Sequence) spec.Input {
	return tc.Base.Input
}

func runProgramSequences(t *testing.T, cases []spec.Sequence, opts []vm.EnvironmentOption) {
	t.Helper()
	if len(cases) > 0 {
		runner := spec.SequenceRunner{Name: "VM/Program", Env: opts}
		runner.Run(t, cases)
	}
}
