package vm_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestConcatChainPreservesLeftToRightEvaluationOrder(t *testing.T) {
	query := `RETURN TRACE_CALL("a") + "-x-" + TRACE_CALL("b") + "-y-" + TRACE_CALL("c")`
	trace := Native(query, "a-x-b-y-c", "concat call order").WithFixture(func(*testing.T) (spec.Fixture, error) {
		var calls []runtime.String
		return spec.Fixture{
			Env: []vm.EnvironmentOption{vm.WithFunction("TRACE_CALL", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
				if len(args) != 1 {
					return runtime.None, fmt.Errorf("unexpected TRACE_CALL arg count: got %d, want 1", len(args))
				}
				value, ok := args[0].(runtime.String)
				if !ok {
					return runtime.None, fmt.Errorf("unexpected TRACE_CALL arg: got %T, want String", args[0])
				}

				calls = append(calls, value)
				return value, nil
			})},
			After: func(t *testing.T) {
				t.Helper()
				if want := []runtime.String{"a", "b", "c"}; !slices.Equal(calls, want) {
					t.Errorf("call trace: got %q, want %q", calls, want)
				}
			},
		}, nil
	})
	RunSpecsLevels(t, []spec.Spec{trace}, spec.AllOptimizationLevels()...)
}
