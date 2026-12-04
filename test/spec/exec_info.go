package spec

import (
	"slices"

	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type ExecInfo struct {
	Outcomes
	Fixture   FixtureFactory
	Env       []vm.EnvironmentOption
	VM        []vm.Option
	RawOutput bool
}

func (e ExecInfo) Merge(other ExecInfo) ExecInfo {
	out := e

	if other.RawOutput {
		out.RawOutput = true
	}

	if other.Fixture != nil {
		out.Fixture = other.Fixture
	}

	if len(other.Env) > 0 {
		out.Env = slices.Concat(out.Env, other.Env)
	}

	if len(other.VM) > 0 {
		out.VM = slices.Concat(out.VM, other.VM)
	}

	out.Outcomes = out.Outcomes.Merge(other.Outcomes)

	return out
}
