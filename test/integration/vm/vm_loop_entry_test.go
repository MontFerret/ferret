package vm_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestLoopStartInsertionAtBranchTarget(t *testing.T) {
	const retry = `
LET xs = [1, 2]
RETURN (FOR y IN [1] FOR z IN [2]
    LET val = ((1 / 0) ON ERROR RETRY 1 DELAY 0s OR RETURN
        (FOR x IN %s COLLECT AGGREGATE m = MAX(x) INTO g = x RETURN g))
    SORT z RETURN val)`

	const poll = `
LET xs = [1, 2]
RETURN WAITFOR VALUE (FOR x IN %s COLLECT AGGREGATE m = MAX(x) INTO g = x RETURN g)
    WHEN TICK() TIMEOUT 1s EVERY 0ms`

	// Reading xs emits no code, so the branch target and the loop start
	// coincide. Constructing an equivalent array separates those positions.
	var cases []spec.Spec
	for _, input := range []struct{ name, expr string }{
		{"local", "xs"},
		{"literal", "[1, 2]"},
	} {
		cases = append(cases,
			JSON(fmt.Sprintf(retry, input.expr), "[[[1,2]]]", "retry fallback "+input.name),
			JSON(fmt.Sprintf(poll, input.expr), "[[1,2]]", "second poll "+input.name).
				WithFixture(acceptSecondLoopPoll),
		)
	}

	RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
	RunDebugSpecs(t, cases)
}

func acceptSecondLoopPoll(*testing.T) (spec.Fixture, error) {
	polls := 0

	return spec.Fixture{
		Env: []vm.EnvironmentOption{
			vm.WithFunction("TICK", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				polls++

				return runtime.NewBoolean(polls >= 2), nil
			}),
		},
		After: func(t *testing.T) {
			if polls != 2 {
				t.Errorf("polls = %d, want 2", polls)
			}
		},
	}, nil
}
