package optimization_test

import (
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/compile"
	"github.com/MontFerret/ferret/v2/test/spec/exec"
	. "github.com/MontFerret/ferret/v2/test/spec/optimize"
)

func TestSourceMatrixUsesDistinctOptimizationPipelines(t *testing.T) {
	const udfs = `FUNC used() => 1 FUNC unused() => 2 RETURN used()`
	const registers = `LET a = 1 LET b = 2 LET c = a + b RETURN c`

	for _, tc := range []struct {
		level     compiler.OptimizationLevel
		functions int
		registers int
	}{
		{level: compiler.None, functions: 2},
		{level: compiler.Basic, functions: 1, registers: 3},
		{level: compiler.Full, functions: 1, registers: 1},
	} {
		cases := []spec.Spec{
			compile.ProgramCheck(udfs, func(program *bytecode.Program) error {
				if got := len(program.Functions.UserDefined); got != tc.functions {
					return fmt.Errorf("UDF count = %d, want %d", got, tc.functions)
				}
				return nil
			}, "unused function elimination").Expect().ExecNative(int64(1)),
		}
		if tc.registers != 0 {
			cases = append(cases, Registers(registers, tc.registers, 3, "register coalescing"))
		}

		exec.RunSpecsLevels(t, cases, tc.level)
	}
}

func TestBasicDoesNotCoalesceRegisters(t *testing.T) {
	RunUseCases(t, compiler.Basic, []spec.Spec{
		Registers(`
LET a = 1
LET b = 2
LET c = a + b
RETURN c
`, 3, 3, "Basic optimization preserves the uncoalesced register layout"),
	})
}

// TestRegisterCoalescingKeepsLiveValuesApart runs programs whose result is
// wrong when coalescing lets two registers share one while both values are
// still read. The parameter keeps constant propagation from resolving them.
func TestRegisterCoalescingKeepsLiveValuesApart(t *testing.T) {
	param := vm.WithParams(map[string]runtime.Value{"p": runtime.NewInt(7)})

	exec.RunSpecsLevels(t, []spec.Spec{
		exec.Array(`
VAR m = @p
LET a = m
m = m + 1
RETURN [a, m]
`, []any{7, 8}, "A copy keeps its value when its source is reassigned without a branch").Env(param),
		exec.Array(`
LET m = @p
LET a = m
LET c = (a > 3 ? 1 : 2)
RETURN [a, m, c]
`, []any{7, 7, 1}, "A copied register that is read after a branch stays defined").Env(param),
	}, spec.AllOptimizationLevels()...)
}

func TestRegisterCoalescing(t *testing.T) {
	RunUseCases(t, compiler.Full, []spec.Spec{
		Registers("LET foo = 'bar' RETURN `${foo} baz`", 1, "bar baz", "Should coalesce registers across string interpolation"),
		Registers("RETURN `${@foo} baz`", 1, "bar baz", "Should coalesce registers across string interpolation with param").Env(vm.WithParams(map[string]runtime.Value{"foo": runtime.NewString("bar")})),
		Registers(`
LET a = 10
LET b = a + 1
LET c = b * 2
LET d = c - 3
RETURN d
`, 1, 19),
		Registers(`
LET a = 10
LET b = a + 1
LET c = b * 2
LET d = c - 3
RETURN d
`, 1, 19),
		Registers(`
		LET a = 10
		LET b = a
		LET c = b + 1
		RETURN c
		`, 1, 11),
		Registers(`
		LET a = 1
		LET b = a
		LET c = b
		RETURN c
		`, 1, 1),
		Registers(`
		LET a = 1
		LET b = 2
		LET c = a + b
		RETURN c
		`, 1, 3),
		RegistersArray(`
		LET a = 10
		LET arr = [a, a + 1, a + 2, a + 3]
		RETURN arr
		`, 2, []any{10, 11, 12, 13}, "Flat array literal with expression elems"),
		RegistersObject(`
		LET x = 5
		LET obj = {
		 a: x,
		 b: x + 1,
		 c: (x + 1) * 2,
		 d: (x + 2) * 3
		}
		RETURN obj
		`, 2, map[string]any{
			"a": 5,
			"b": 6,
			"c": 12,
			"d": 21,
		}, "Flat object literal with expression elems"),
		RegistersArray(`
		LET base = 100
		LET items = [ {a: base}, {a: 2 }, {a: 3} ]
		RETURN items
		`, 3, []any{
			map[string]any{"a": 100},
			map[string]any{"a": 2},
			map[string]any{"a": 3},
		}, "Nested literals (array of objects)"),
		RegistersObject(`
		LET x = 10
		LET doc = { meta:{ a: x }, data:[x, 3], sum:(x*2)+(x*3) }
		RETURN doc
		`, 3, map[string]any{
			"meta": map[string]any{"a": 10},
			"data": []any{10, 3},
			"sum":  50,
		}, "Object containing arrays + nested computed values"),
		RegistersArray(`
LET a = [10,20,30,40]
LET i = 1
LET out = [a[i], a[i+1], a[i+2]]
RETURN out`, 3, []any{20, 30, 40}, "Computed index pattern"),
		RegistersObject(`
LET k="price" 
LET v=123
LET obj = { [k]: v, ["qty"]:2, ["total"]: v*2 }
RETURN obj`, 3, map[string]any{
			"price": 123,
			"qty":   2,
			"total": 246,
		}, "Computed keys in object literal"),
		RegistersArray(`
LET o = { a: 1 }
LET arr = [o, o, o]
RETURN arr`, 2, []any{
			map[string]any{"a": 1},
			map[string]any{"a": 1},
			map[string]any{"a": 1},
		}, "Alias pitfall (same object ref in array)"),
		Registers(`
RETURN FIRST([])?.foo
`, 2, nil, "Optional chaining with FIRST on empty array"),
		RegistersArray(`
RETURN FOR x IN [1,2,3,4,5]
  LET row = { x:x, y:x*2, z:x*3 }
  RETURN row
`, 5, []any{
			map[string]any{"x": 1, "y": 2, "z": 3},
			map[string]any{"x": 2, "y": 4, "z": 6},
			map[string]any{"x": 3, "y": 6, "z": 9},
			map[string]any{"x": 4, "y": 8, "z": 12},
			map[string]any{"x": 5, "y": 10, "z": 15},
		}, "Register reuse across loop iterations"),
		Registers(`
LET x = 1
RETURN (x > 0) ? (x + 1) : (x - 1)
`, 1, 2, "Simple ternary with arithmetic on both sides"),
		Registers(`
LET a = 1
LET b = 2
RETURN (a == b)
  ? ((a + b) * 2)
  : ((a - b) / 2)
`, 1, -0.5, "Equality + ternary nesting (diamond inside diamond)"),
		Registers(`
LET x = 1
LET y = 2
RETURN (x > 0 AND y > 0) ? (x + y) : (x - y)
`, 1, 3, "Boolean combos with short-circuit"),
		Registers(`
LET x = 2
RETURN ((x + 1) * (x + 2) == (x + 3) * (x + 4))
  ? (x * x + 1)
  : (x * x - 1)
`, 1, 3, "Chained comparisons + math cascade"),
		Registers(`
			LET departments = [
				{ name: "IT", budget: 500000 },
				{ name: "Marketing", budget: 300000 },
				{ name: "Management", budget: 200000 }
			]
			LET users = [
				{
					active: true,
					age: 31,
					gender: "m",
					married: true,
					salary: 75000,
					department: "IT"
				},
				{
					active: true,
					age: 25,
					gender: "f",
					married: false,
					salary: 60000,
					department: "Marketing"
				},
				{
					active: true,
					age: 36,
					gender: "m",
					married: false,
					salary: 80000,
					department: "IT"
				},
				{
					active: false,
					age: 69,
					gender: "m",
					married: true,
					salary: 95000,
					department: "Management"
				},
				{
					active: true,
					age: 45,
					gender: "f",
					married: true,
					salary: 70000,
					department: "Marketing"
				}
			]
			VAR i = 0
			RETURN FOR WHILE i < LENGTH(departments)
				LET d = departments[i]
				i = i + 1
				VAR j = 0
				LET deptUsers = (
					FOR WHILE j < LENGTH(users)
						LET u = users[j]
						j = j + 1
						FILTER u.department == d.name
						RETURN u
				)
				VAR k = 0
				LET stats = (
					FOR WHILE k < LENGTH(deptUsers)
						LET u = deptUsers[k]
						k = k + 1
						COLLECT AGGREGATE 
							avgAge = AVERAGE(u.age),
							totalSalary = SUM(u.salary),
							kount = LENGTH(u)
						RETURN {
							avgAge,
							totalSalary,
							count: kount
						}
				)
				RETURN {
					department: d.name,
					budget: d.budget,
					stats: stats[0]
				}
		`, 12, []any{
			map[string]any{
				"department": "IT",
				"budget":     500000.0,
				"stats": map[string]any{
					"avgAge":      33.5,
					"totalSalary": 155000.0,
					"count":       2.0,
				},
			},
			map[string]any{
				"department": "Marketing",
				"budget":     300000.0,
				"stats": map[string]any{
					"avgAge":      35.0,
					"totalSalary": 130000.0,
					"count":       2.0,
				},
			},
			map[string]any{
				"department": "Management",
				"budget":     200000.0,
				"stats": map[string]any{
					"avgAge":      69.0,
					"totalSalary": 95000.0,
					"count":       1.0,
				},
			},
		}, "Should handle nested FOR loops with COLLECT AGGREGATE"),
		Registers(`RETURN FIRST([])?.foo`, 2, nil, "Optional chaining with array access and property access"),
		RegistersArray(`
			LET users = [
				{ gender: "m", age: null },
				{ gender: "m", age: 40 },
				{ gender: "f", age: 20 },
				{ gender: "f", age: null }
			]
			RETURN FOR u IN users
				COLLECT gender = u.gender
				AGGREGATE 
					count = COUNT(u.age), 
					sum = SUM(u.age), 
					avg = AVERAGE(u.age)
				RETURN {
					gender, count, sum, avg
				}
		`, 8, []any{
			map[string]any{"gender": "f", "count": 2, "sum": 20, "avg": 20},
			map[string]any{"gender": "m", "count": 2, "sum": 40, "avg": 40},
		}, "Should skip nulls in COUNT, SUM, AVG"),
		RegistersArray(
			`RETURN FOR i IN [ 1, 2, 3, 4, 1, 3 ]
							RETURN DISTINCT i
		`,
			3, []any{1, 2, 3, 4},
		),
		RegistersArray(
			`RETURN DISTINCT [1, 2, 1, 3]`,
			2, []any{1, 2, 3},
			"Should coalesce registers around top-level RETURN DISTINCT",
		),
	})
}
