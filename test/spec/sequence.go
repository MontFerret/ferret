package spec

import (
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec/assert"
)

type (
	Sequence struct {
		Fixture func(*testing.T) (SequenceFixture, error)
		Env     []vm.EnvironmentOption
		VM      []vm.Option
		Steps   []SequenceStep
		Base    BaseSpec
	}

	// SequenceFixture owns state shared across the steps of one VM lifetime.
	// Its steps are appended to any static steps in the case.
	SequenceFixture struct {
		Fixture
		Steps []SequenceStep
	}

	SequenceStep struct {
		EnvFactory func() (*vm.Environment, error)
		After      func(*testing.T) // Runs after the attempted step's result closes.
		Result     Expectation
		Error      Expectation
		Panic      Expectation
		Name       string
		Env        []vm.EnvironmentOption
	}
)

func NewSequence(expression string, desc ...string) Sequence {
	return Sequence{
		Base: BaseSpec{
			Input:       NewExpressionInput(expression),
			Description: strings.Join(desc, " "),
		},
	}
}

func ResultStep(name string, fn assert.Assertion, val ...any) SequenceStep {
	return SequenceStep{
		Name:   name,
		Result: NewExpectation(fn, val...),
	}
}

// NativeStep matches a detached observation of the open result against want.
func NativeStep(name string, want any) SequenceStep {
	return SequenceStep{Name: name, Result: NewNativeExpectation(want)}
}

// InspectResultStep runs a synchronous assertion before the runner closes the result.
func InspectResultStep(name string, fn ResultAssertion) SequenceStep {
	return SequenceStep{Name: name, Result: openResultExpectation(fn)}
}

func ErrorStep(name string, fn assert.Assertion, val ...any) SequenceStep {
	return SequenceStep{
		Name:  name,
		Error: NewExpectation(fn, val...),
	}
}

func PanicStep(name string, fn assert.Assertion, val ...any) SequenceStep {
	return SequenceStep{
		Name:  name,
		Panic: NewExpectation(fn, val...),
	}
}
