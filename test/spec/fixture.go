package spec

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type (
	// Fixture owns the mutable state of one execution or one sequence. After
	// observes fixture state after the VM closes if execution was attempted.
	Fixture struct {
		After func(*testing.T)
		Env   []vm.EnvironmentOption
		VM    []vm.Option
	}

	// FixtureFactory allocates equivalent state for a selected execution. A
	// factory can register cleanup for partially constructed resources on t.
	FixtureFactory func(*testing.T) (Fixture, error)
)
