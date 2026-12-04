package vm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	spec "github.com/MontFerret/ferret/v2/test/spec"
	specexec "github.com/MontFerret/ferret/v2/test/spec/exec"
)

type roundTripQueryable struct {
	onQuery func(context.Context, runtime.Query) error
}

func (q *roundTripQueryable) Query(ctx context.Context, query runtime.Query) (runtime.List, error) {
	if q.onQuery != nil {
		if err := q.onQuery(ctx, query); err != nil {
			return nil, err
		}
	}

	return runtime.NewArrayWith(runtime.NewString("ok")), nil
}

func (q *roundTripQueryable) QueryOne(ctx context.Context, query runtime.Query) (runtime.Value, error) {
	return runtime.DefaultQueryOne(ctx, query, q.Query)
}

func (q *roundTripQueryable) QueryCount(ctx context.Context, query runtime.Query) (runtime.Int, error) {
	return runtime.DefaultQueryCount(ctx, query, q.Query)
}

func (q *roundTripQueryable) QueryExists(ctx context.Context, query runtime.Query) (runtime.Boolean, error) {
	return runtime.DefaultQueryExists(ctx, query, q.Query)
}

func (q *roundTripQueryable) MarshalJSON() ([]byte, error) {
	return json.Marshal("queryable")
}

func (q *roundTripQueryable) String() string {
	return "queryable"
}

func (q *roundTripQueryable) Hash() uint64 {
	return 0
}

func (q *roundTripQueryable) Copy() runtime.Value {
	return q
}

func TestProgramJSONRoundTrip(t *testing.T) {
	queryable := &roundTripQueryable{}

	specexec.RunRoundTrips(t, []specexec.RoundTrip{
		{
			Input:       spec.NewExpressionInput("RETURN TYPENAME(1.0)"),
			Expected:    "Float",
			Description: "Float constants preserve type",
		},
		{
			Input: spec.NewExpressionInput(`
LET users = [
  { gender: "m", age: 31 },
  { gender: "f", age: 25 },
  { gender: "m", age: 45 }
]
RETURN FOR u IN users
  COLLECT gender = u.gender
  AGGREGATE minAge = MIN(u.age)
  RETURN { gender, minAge }
`),
			Expected: []any{
				map[string]any{"gender": "f", "minAge": 25},
				map[string]any{"gender": "m", "minAge": 31},
			},
			Description: "Grouped aggregate round-trip",
		},
		{
			Input: spec.NewExpressionInput(`LET users = [
  { gender: "M", age: 30, salary: 100 },
  { gender: "F", age: 28, salary: 120 },
  { gender: "M", age: 40, salary: 90 }
]

RETURN FOR u IN users
  COLLECT g = u.gender
  AGGREGATE
    cnt = COUNT(u.age),
    sum = SUM(u.salary),
    minAge = MIN(u.age)
  RETURN { g, cnt, sum, minAge }`),
			Expected: []any{
				map[string]any{"g": "F", "cnt": 1, "sum": 120, "minAge": 28},
				map[string]any{"g": "M", "cnt": 2, "sum": 190, "minAge": 30},
			},
			Description: "Grouped aggregate round-trip with multiple documents",
		},
		{
			Input:       spec.NewExpressionInput("RETURN @doc[~ text]"),
			Expected:    []any{"ok"},
			Env:         []vm.EnvironmentOption{vm.WithParams(map[string]runtime.Value{"doc": queryable})},
			Description: "Query literal without params",
		},
		configuredLiteralQueryRoundTrip(queryable),
		{
			Input: spec.NewExpressionInput(`
FUNC add(x, y) => x + y
RETURN add(2, 3)
`),
			Expected:    5,
			Description: "UDF round-trip",
		},
	})
	specexec.RunRoundTripsLevels(t, []specexec.RoundTrip{configuredQueryRoundTrip(specexec.ProgramJSON)}, spec.AllOptimizationLevels()...)
}

func configuredLiteralQueryRoundTrip(queryable *roundTripQueryable) specexec.RoundTrip {
	return specexec.RoundTrip{
		Input:       spec.NewExpressionInput("RETURN QUERY `.items` IN @doc USING css WITH { value: 1 } OPTIONS { timeout: 5000 }"),
		Expected:    []any{"ok"},
		Env:         []vm.EnvironmentOption{vm.WithParams(runtime.Params{"doc": queryable})},
		Description: "Configured query expression",
	}
}

func configuredQueryRoundTrip(codec specexec.RoundTripCodec) specexec.RoundTrip {
	return (specexec.RoundTrip{
		Input:       spec.NewExpressionInput("RETURN QUERY `.items` IN @doc USING css WITH FILTER_PARAMS(@filter) OPTIONS { timeout: 5000 }"),
		Description: "configured query with mutable parameter",
		Codec:       codec,
		Fixture: func(*testing.T) (spec.Fixture, error) {
			filter := runtime.NewObjectWith(map[string]runtime.Value{"value": runtime.Int(1)})
			var hostCalls, queryCalls int
			doc := &roundTripQueryable{onQuery: func(ctx context.Context, query runtime.Query) error {
				queryCalls++
				if query.Expression != ".items" || query.Kind != "css" || query.Params != filter {
					return fmt.Errorf("unexpected query: %s using %s, params %v", query.Expression, query.Kind, query.Params)
				}
				options, ok := query.Options.(runtime.KeyReadable)
				if !ok {
					return fmt.Errorf("expected readable query options, got %T", query.Options)
				}
				timeout, err := options.Get(ctx, runtime.String("timeout"))
				if err != nil || timeout != runtime.Int(5000) {
					return fmt.Errorf("query timeout = %v, error = %v, want 5000", timeout, err)
				}
				value, err := filter.Get(ctx, runtime.String("value"))
				if err != nil || value != runtime.Int(1) {
					return fmt.Errorf("initial filter value = %v, error = %v, want 1", value, err)
				}

				return filter.Set(ctx, runtime.String("value"), runtime.Int(2))
			}}

			return spec.Fixture{
				Env: []vm.EnvironmentOption{
					vm.WithParams(runtime.Params{"doc": doc, "filter": filter}),
					vm.WithFunction("FILTER_PARAMS", func(_ runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
						hostCalls++
						if len(args) != 1 || args[0] != filter {
							return nil, fmt.Errorf("FILTER_PARAMS args = %v, want the fixture filter", args)
						}
						return args[0], nil
					}),
				},
				After: func(t *testing.T) {
					t.Helper()
					if hostCalls != 1 || queryCalls != 1 {
						t.Errorf("host calls = %d, query calls = %d, want one of each", hostCalls, queryCalls)
					}
					value, err := filter.Get(t.Context(), runtime.String("value"))
					if err != nil || value != runtime.Int(2) {
						t.Errorf("final filter value = %v, error = %v, want 2", value, err)
					}
				},
			}, nil
		},
	}).ExpectNative([]any{"ok"})
}
