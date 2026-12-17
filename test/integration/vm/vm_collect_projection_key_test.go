package vm_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/exec"
	"github.com/MontFerret/ferret/v2/test/spec/native"
)

func TestCollectProjectionPreservesGroupingKey(t *testing.T) {
	exec.RunSpecsLevels(t, []spec.Spec{
		exec.Native(
			`RETURN FOR i IN [1,1,2] {
				COLLECT g = i INTO rows = i + 100
				SORT g
				RETURN [g, rows]
			}`,
			native.List{[]any{int64(1), []any{int64(101), int64(101)}}, []any{int64(2), []any{int64(102)}}},
			"custom_projection",
		),
		exec.Native(
			"RETURN FOR h IN [1] { COLLECT a = h INTO rows RETURN [a, rows] }",
			native.List{[]any{int64(1), []any{map[string]any{"h": int64(1)}}}},
			"default_projection",
		),
		exec.Native(
			"RETURN FOR h IN [1] { COLLECT a = h INTO rows KEEP h RETURN [a, rows] }",
			native.List{[]any{int64(1), []any{map[string]any{"h": int64(1)}}}},
			"keep_projection",
		),
		exec.Native(
			"RETURN FOR i IN [1,1,2] { COLLECT g = i INTO rows = 0 SORT g RETURN [g, rows] }",
			native.List{[]any{int64(1), []any{int64(0), int64(0)}}, []any{int64(2), []any{int64(0)}}},
			"identical_projections",
		),
	}, spec.AllOptimizationLevels()...)
}

func TestCollectProjectionGroupingShapes(t *testing.T) {
	exec.RunSpecsLevels(t, []spec.Spec{
		exec.Native(
			"RETURN FOR v, i IN [8,9] { COLLECT g = i INTO rows = 0 SORT g RETURN [g, rows] }",
			native.List{[]any{int64(0), []any{int64(0)}}, []any{int64(1), []any{int64(0)}}},
			"iterator_index",
		),
		exec.Native(
			"RETURN FOR i IN [1,2,3] { COLLECT g = i % 2 INTO rows = i + 100 SORT g RETURN [g, rows] }",
			native.List{[]any{int64(0), []any{int64(102)}}, []any{int64(1), []any{int64(101), int64(103)}}},
			"computed_key",
		),
		exec.Native(
			"RETURN FOR i IN [1,1,2] { LET v = i COLLECT g = v INTO rows = 0 SORT g RETURN [g, rows] }",
			native.List{[]any{int64(1), []any{int64(0), int64(0)}}, []any{int64(2), []any{int64(0)}}},
			"row_local_alias",
		),
		exec.Native(
			`RETURN FOR i IN [1,1,2,3] {
				COLLECT a = i % 2, b = i INTO rows KEEP i
				SORT a, b
				RETURN [a, b, rows]
			}`,
			native.List{
				[]any{int64(0), int64(2), []any{map[string]any{"i": int64(2)}}},
				[]any{int64(1), int64(1), []any{map[string]any{"i": int64(1)}, map[string]any{"i": int64(1)}}},
				[]any{int64(1), int64(3), []any{map[string]any{"i": int64(3)}}},
			},
			"composite_key",
		),
		exec.Native(
			`RETURN FOR i IN [1,1,2] {
				COLLECT g = i AGGREGATE n = COUNT(i), s = SUM(i), m = MAX(i) INTO rows = i + 100
				SORT g
				RETURN [g, n, s, m, rows]
			}`,
			native.List{
				[]any{int64(1), int64(2), float64(2), float64(1), []any{int64(101), int64(101)}},
				[]any{int64(2), int64(1), float64(2), float64(2), []any{int64(102)}},
			},
			"fused_aggregation",
		),
		exec.Native(
			`RETURN FOR i IN [1,1,2] {
				COLLECT g = i AGGREGATE n = COUNT(i), s = SUM(i) INTO rows = i + 100
				SORT g
				RETURN [g, n, s, rows]
			}`,
			native.List{[]any{int64(1), int64(2), float64(2), []any{int64(101), int64(101)}},
				[]any{int64(2), int64(1), float64(2), []any{int64(102)}}},
			"generic_aggregation",
		),
		exec.Native(
			"RETURN FOR i WHILE i < 2 { COLLECT g = i INTO rows = i + 100 SORT g RETURN [g, rows] }",
			native.List{[]any{int64(0), []any{int64(100)}}, []any{int64(1), []any{int64(101)}}},
			"while",
		),
		exec.Native(
			"RETURN FOR i IN [] { COLLECT g = i INTO rows RETURN [g, rows] }",
			native.List{},
			"empty_source",
		),
		exec.Native(
			`RETURN FOR j IN [10,20] {
				RETURN (FOR i IN [1,1,2] { COLLECT g = i INTO rows = i + j SORT g RETURN [g, rows] })
			}`,
			native.List{
				native.List{[]any{int64(1), []any{int64(11), int64(11)}}, []any{int64(2), []any{int64(12)}}},
				native.List{[]any{int64(1), []any{int64(21), int64(21)}}, []any{int64(2), []any{int64(22)}}},
			},
			"nested",
		),
		exec.Native(
			`RETURN FOR i IN [1,1,2] {
				COLLECT g = i INTO vals = i
				COLLECT h = vals INTO rows = 0
				SORT h[0]
				RETURN [h, rows]
			}`,
			native.List{[]any{[]any{int64(1), int64(1)}, []any{int64(0)}}, []any{[]any{int64(2)}, []any{int64(0)}}},
			"repeated_and_identity_projection",
		),
	}, spec.AllOptimizationLevels()...)
}

func TestCollectProjectionEvaluationOrder(t *testing.T) {
	type call struct {
		stage runtime.String
		value runtime.Int
	}

	trace := exec.Native(
		`RETURN FOR i IN [1,1,2] {
			COLLECT g = TRACE_COLLECT("group", i)
			AGGREGATE total = SUM(TRACE_COLLECT("aggregate", i))
			INTO rows = TRACE_COLLECT("project", i) + 100
			SORT g
			RETURN [g, total, rows]
		}`,
		native.List{[]any{int64(1), float64(2), []any{int64(101), int64(101)}}, []any{int64(2), float64(2), []any{int64(102)}}},
		"each_input_row_in_clause_order",
	).WithFixture(func(*testing.T) (spec.Fixture, error) {
		var calls []call
		traceCall := vm.WithFunction("TRACE_COLLECT", func(_ context.Context, args ...runtime.Value) (runtime.Value, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("TRACE_COLLECT received %d arguments, want 2", len(args))
			}

			stage, stageOK := args[0].(runtime.String)
			value, valueOK := args[1].(runtime.Int)
			if !stageOK || !valueOK {
				return nil, fmt.Errorf("TRACE_COLLECT received %T and %T, want String and Int", args[0], args[1])
			}

			calls = append(calls, call{stage: stage, value: value})

			return value, nil
		})

		return spec.Fixture{
			Env: []vm.EnvironmentOption{traceCall},
			After: func(t *testing.T) {
				t.Helper()
				want := []call{
					{stage: "group", value: 1}, {stage: "aggregate", value: 1}, {stage: "project", value: 1},
					{stage: "group", value: 1}, {stage: "aggregate", value: 1}, {stage: "project", value: 1},
					{stage: "group", value: 2}, {stage: "aggregate", value: 2}, {stage: "project", value: 2},
				}
				if !slices.Equal(calls, want) {
					t.Errorf("call trace = %v, want %v", calls, want)
				}
			},
		}, nil
	})

	exec.RunSpecsLevels(t, []spec.Spec{trace}, spec.AllOptimizationLevels()...)
}

func TestCollectProjectionPreservesOwnedResource(t *testing.T) {
	testCollectScopeProjectedResources(t, `RETURN FOR i, index IN [7,7,7] {
		COLLECT g = i INTO hs = RESOURCE(index + 1)
		RETURN [g, hs]
	}`)
}
