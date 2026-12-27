package vm_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
	. "github.com/MontFerret/ferret/v2/test/spec/mock"
)

// SORT and COLLECT in a nested loop that writes into its parent's result, and
// projected or unfused grouped aggregation in any loop, insert setup
// instructions at the loop start after the loop body has been lowered. Catch
// regions, cleanup handlers and jumps lowered in that body must keep covering
// and targeting the same instructions.

var errLoopBodyFailure = errors.New("loop body failure")

type loopStartInsertionShape struct {
	result     func(e any) []any
	name       string
	query      string
	iterations int32
}

type loopBodyProtection struct {
	value     any
	name      string
	expr      string
	failCalls int32
	fails     bool
	waitfor   bool
}

func loopStartInsertionShapes() []loopStartInsertionShape {
	return []loopStartInsertionShape{
		{
			name:       "single loop SORT without insertion",
			query:      `RETURN (FOR x IN [1, 2] LET e = %s SORT x DESC RETURN [x, e])`,
			iterations: 2,
			result: func(e any) []any {
				return []any{[]any{2, e}, []any{1, e}}
			},
		},
		{
			name:       "nested SORT",
			query:      `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s SORT y DESC RETURN [x, y, e])`,
			iterations: 4,
			result: func(e any) []any {
				return []any{[]any{1, 4, e}, []any{1, 3, e}, []any{2, 4, e}, []any{2, 3, e}}
			},
		},
		{
			name:       "nested COLLECT INTO",
			query:      `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s COLLECT k = y INTO g = e RETURN [x, k, g])`,
			iterations: 4,
			result: func(e any) []any {
				return []any{
					[]any{1, 3, []any{e}},
					[]any{1, 4, []any{e}},
					[]any{2, 3, []any{e}},
					[]any{2, 4, []any{e}},
				}
			},
		},
		{
			name:       "nested COLLECT AGGREGATE",
			query:      `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s COLLECT AGGREGATE m = MAX(e) RETURN [x, m])`,
			iterations: 4,
			result: func(e any) []any {
				return []any{[]any{1, e}, []any{2, e}}
			},
		},
		{
			name:       "nested grouped COLLECT AGGREGATE",
			query:      `RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET e = %s COLLECT k = y AGGREGATE m = MAX(e) RETURN [x, k, m])`,
			iterations: 4,
			result: func(e any) []any {
				return []any{[]any{1, 3, e}, []any{1, 4, e}, []any{2, 3, e}, []any{2, 4, e}}
			},
		},
		{
			name:       "single loop COLLECT AGGREGATE INTO",
			query:      `RETURN (FOR x IN [1, 2] LET e = %s COLLECT AGGREGATE m = MAX(x) INTO g = e RETURN [m, g])`,
			iterations: 2,
			result: func(e any) []any {
				return []any{[]any{2, []any{e, e}}}
			},
		},
		{
			name:       "single loop grouped COLLECT AGGREGATE INTO",
			query:      `RETURN (FOR x IN [1, 2] LET e = %s COLLECT k = x AGGREGATE m = MAX(e) INTO g = e RETURN [k, m, g])`,
			iterations: 2,
			result: func(e any) []any {
				return []any{[]any{1, e, []any{e}}, []any{2, e, []any{e}}}
			},
		},
	}
}

func loopBodyProtections() []loopBodyProtection {
	return []loopBodyProtection{
		{
			name:      "suppressed failure",
			expr:      `(FAIL())?`,
			value:     nil,
			failCalls: 1,
		},
		{
			name:      "ON ERROR fallback",
			expr:      `(FAIL() ON ERROR RETURN -1)`,
			value:     -1,
			failCalls: 1,
		},
		{
			name:      "ON ERROR retry fallback",
			expr:      `(FAIL() ON ERROR RETRY 1 DELAY 0s OR RETURN -2)`,
			value:     -2,
			failCalls: 2,
		},
		{
			// SETTLED fails if the WAITFOR left its subscription open, so the
			// cleanup must run before the next loop body instruction.
			name:      "WAITFOR TRIGGER failure with ON ERROR fallback",
			expr:      `SETTLED((WAITFOR EVENT "test" IN @target TRIGGER FAIL() ON ERROR RETURN -3))`,
			value:     -3,
			failCalls: 1,
			waitfor:   true,
		},
		{
			name:      "WAITFOR TRIGGER failure",
			expr:      `(WAITFOR EVENT "test" IN @target TRIGGER FAIL())`,
			failCalls: 1,
			fails:     true,
			waitfor:   true,
		},
	}
}

func TestLoopStartInsertionKeepsProtectedRegions(t *testing.T) {
	var cases []spec.Spec

	for _, shape := range loopStartInsertionShapes() {
		for _, protection := range loopBodyProtections() {
			query := fmt.Sprintf(shape.query, protection.expr)
			desc := shape.name + ": " + protection.name

			var tc spec.Spec
			if protection.fails {
				tc = ErrorAs(query, errLoopBodyFailure, desc)
			} else {
				tc = Array(query, shape.result(protection.value), desc)
			}

			cases = append(cases, tc.WithFixture(loopBodyProtectionFixture(shape, protection)))
		}
	}

	RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
}

func loopBodyProtectionFixture(shape loopStartInsertionShape, protection loopBodyProtection) spec.FixtureFactory {
	return func(*testing.T) (spec.Fixture, error) {
		evaluations := shape.iterations
		if protection.fails {
			evaluations = 1
		}

		failCalls := int32(0)
		target := NewTriggerObservable()
		env := []vm.EnvironmentOption{
			vm.WithFunction("FAIL", func(runtime.CallContext, ...runtime.Value) (runtime.Value, error) {
				failCalls++

				return runtime.None, errLoopBodyFailure
			}),
		}

		if protection.waitfor {
			env = append(env,
				vm.WithParam("target", target),
				vm.WithFunction("SETTLED", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
					if len(args) != 1 {
						return runtime.None, fmt.Errorf("SETTLED expects 1 argument, got %d", len(args))
					}

					if open := target.SubscribeCount() - target.CloseCount(); open != 0 {
						return runtime.None, fmt.Errorf("%d WAITFOR subscription(s) still open", open)
					}

					return args[0], nil
				}),
			)
		}

		return spec.Fixture{
			Env: env,
			After: func(t *testing.T) {
				t.Helper()

				if want := evaluations * protection.failCalls; failCalls != want {
					t.Errorf("FAIL calls = %d, want %d", failCalls, want)
				}

				if !protection.waitfor {
					return
				}

				if got := target.SubscribeCount(); got != evaluations {
					t.Errorf("subscribes = %d, want %d", got, evaluations)
				}

				if got := target.CloseCount(); got != evaluations {
					t.Errorf("closes = %d, want %d", got, evaluations)
				}

				if got := target.DispatchCount(); got != 0 {
					t.Errorf("dispatches = %d, want 0", got)
				}
			},
		}, nil
	}
}

func TestLoopStartInsertionKeepsInnerLoopBackEdges(t *testing.T) {
	const maxSteps = 8

	// The innermost loop is lowered before SORT inserts at the start of the
	// loop that contains it. STEP bounds the run if its back edge drifts onto
	// the iterator setup and restarts the loop.
	loop := Array(
		`RETURN (FOR x IN [1, 2] FOR y IN [3, 4] LET zs = (FOR z IN [y, x] RETURN STEP(z)) SORT y DESC RETURN zs)`,
		[]any{[]any{4, 1}, []any{3, 1}, []any{4, 2}, []any{3, 2}},
		"inner FOR inside nested SORT",
	).WithFixture(func(*testing.T) (spec.Fixture, error) {
		steps := 0

		return spec.Fixture{
			Env: []vm.EnvironmentOption{
				vm.WithFunction("STEP", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
					steps++
					if steps > maxSteps {
						return runtime.None, fmt.Errorf("inner loop exceeded %d steps", maxSteps)
					}

					if len(args) != 1 {
						return runtime.None, fmt.Errorf("STEP expects 1 argument, got %d", len(args))
					}

					return args[0], nil
				}),
			},
			After: func(t *testing.T) {
				t.Helper()

				if steps != maxSteps {
					t.Errorf("STEP calls = %d, want %d", steps, maxSteps)
				}
			},
		}, nil
	})

	RunSpecsLevels(t, []spec.Spec{loop}, spec.AllOptimizationLevels()...)
}
