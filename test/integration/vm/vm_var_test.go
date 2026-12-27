package vm_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
	"github.com/MontFerret/ferret/v2/test/spec/native"
)

func TestVarBindingInitialization(t *testing.T) {
	RunSpecsLevels(t, []spec.Spec{
		Native("LET a = 1 VAR b = a b += 10 RETURN [a, b]",
			[]any{int64(1), int64(11)}, "compound assignment preserves the source LET"),
		Native("VAR a = 1 VAR b = a b = b + 10 RETURN [a, b]",
			[]any{int64(1), int64(11)}, "reassignment preserves the source VAR"),
		Native("VAR a = 1 LET b = (a) a = 11 RETURN [a, b]",
			[]any{int64(11), int64(1)}, "LET retains the value before source reassignment"),
		Native("VAR a = 1 LET b = a a = 11 RETURN [a, b]",
			[]any{int64(11), int64(1)}, "LET from a bare name retains the value before source reassignment"),
		Native("VAR a = 1 VAR b = a a += 10 RETURN [a, b]",
			[]any{int64(11), int64(1)}, "source compound assignment preserves the copied VAR"),
		Native("VAR a = 1 VAR b = a VAR c = b c += 1 b += 10 RETURN [a, b, c]",
			[]any{int64(1), int64(11), int64(2)}, "chained VAR copies stay independent"),
		Native("RETURN FOR i IN [1, 2] VAR b = i b += 10 RETURN [i, b]",
			native.List{[]any{int64(1), int64(11)}, []any{int64(2), int64(12)}},
			"compound assignment preserves the loop variable"),
		Native("FUNC f(x) { VAR y = x y += 10 RETURN [x, y] } RETURN f(1)",
			[]any{int64(1), int64(11)}, "compound assignment preserves the parameter"),
		Native("VAR a = 1 LET r = (FOR i IN [1] VAR b = a b += 10 RETURN b) RETURN [a, r]",
			[]any{int64(1), native.List{int64(11)}}, "compound assignment in a nested loop preserves the outer VAR"),
		Native("VAR a = 1 LET r = (FOR i IN [1, 2] LET s = a a += 10 RETURN s) RETURN [a, r]",
			[]any{int64(21), native.List{int64(1), int64(11)}},
			"LET in a loop retains the value before source compound assignment"),
	}, spec.AllOptimizationLevels()...)
}

func TestVarBindings(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		S(`
	VAR x = 1
	x = x + 1
	RETURN x
	`, 2, "Top-level VAR can be reassigned"),
		S(`
	VAR x = 1
	x += 2
	RETURN x
	`, 3, "Top-level VAR supports +="),
		S(`
	VAR x = 5
	x -= 2
	RETURN x
	`, 3, "Top-level VAR supports -="),
		S(`
	VAR x = 3
	x *= 4
	RETURN x
	`, 12, "Top-level VAR supports *="),
		S(`
	VAR x = 12
	x /= 3
	RETURN x
	`, 4, "Top-level VAR supports /="),
		S(`
	VAR x = 1
	x = "hello"
	RETURN x
`, "hello", "Top-level VAR can be reassigned across types"),
		S(`
VAR CURRENT = 1
CURRENT = CURRENT + 1
RETURN CURRENT
`, 2, "Safe reserved words remain valid mutable binding names"),
		S(`
FUNC run() {
  VAR total = 1
  total = total + 2
  RETURN total
}
RETURN run()
`, 3, "Function-block VAR can be reassigned"),
		Array(`
RETURN FOR item IN [1, 2]
  VAR current = item
  current = current + 1
  RETURN current
`, []any{2, 3}, "FOR body VAR can be reassigned"),
		Array(`
VAR total = 1
FUNC bump() {
  total = total + 1
  RETURN total
}
LET after = bump()
RETURN [after, total]
`, []any{2, 2}, "Nested UDF assignment mutates the captured outer VAR"),
		Array(`
FUNC outer() {
  VAR total = 0
  FUNC add(n) {
    FUNC apply() {
      total = total + n
      RETURN total
    }
    RETURN apply()
  }
  LET first = add(1)
  LET second = add(2)
  RETURN [first, second, total]
}
RETURN outer()
`, []any{1, 3, 3}, "Nested UDF call chain mutates the captured outer VAR"),
		Array(`
FUNC run() {
  VAR carried = 0
  FUNC setCarried(v) {
    carried = v
    RETURN carried
  }

  RETURN (
    FOR item IN [3, 1]
      LET _ = setCarried(item * 10)
      SORT item
      RETURN { item, carried }
  )
}

RETURN run()
`, []any{
			map[string]any{"item": 1, "carried": 10},
			map[string]any{"item": 3, "carried": 30},
		}, "SORT snapshots the current value of a promoted VAR"),
		Array(`
FUNC run() {
  VAR carried = 0
  FUNC setCarried(v) {
    carried = v
    RETURN carried
  }

  RETURN (
    FOR item IN [1, 2, 3]
      LET _ = setCarried(item * 10)
      COLLECT parity = item % 2 INTO groups KEEP carried
      RETURN { parity, groups }
  )
}

RETURN run()
`, []any{
			map[string]any{
				"parity": 0,
				"groups": []any{
					map[string]any{"carried": 20},
				},
			},
			map[string]any{
				"parity": 1,
				"groups": []any{
					map[string]any{"carried": 10},
					map[string]any{"carried": 30},
				},
			},
		}, "COLLECT KEEP snapshots the current value of a promoted VAR"),
		Array(`
FUNC run() {
  VAR carried = 0
  FUNC setCarried(v) {
    carried = v
    RETURN carried
  }

	RETURN (
	    FOR item IN [1, 2, 3]
	      LET _ = setCarried(item * 10)
	      COLLECT parity = item % 2 INTO groups = { carried: carried }
	      RETURN { parity, groups }
  )
}

RETURN run()
`, []any{
			map[string]any{
				"parity": 0,
				"groups": []any{
					map[string]any{"carried": 20},
				},
			},
			map[string]any{
				"parity": 1,
				"groups": []any{
					map[string]any{"carried": 10},
					map[string]any{"carried": 30},
				},
			},
		}, "COLLECT INTO projection snapshots the current value of a promoted VAR"),
		S(`
	FUNC run() {
	  VAR total = 1
	  FUNC setTotal(v) {
	    total = v
	    RETURN 10
	  }
	  total += setTotal(5)
	  RETURN total
	}
	RETURN run()
	`, 11, "Compound assignment snapshots the old VAR value before RHS side effects"),
		Array(`
	FUNC outer() {
	  VAR total = 1
  FUNC middle(v) {
    FUNC inner() => total
    total = total + v
    RETURN inner()
  }
  RETURN [middle(2), total]
}
RETURN outer()
`, []any{3, 3}, "Deeply nested UDF reads updated VAR from grandparent scope"),
		Array(`
VAR total = 0
FUNC outer(multiplier) {
  FUNC accumulate(values) {
    RETURN (
      FOR item IN values
        total = total + item * multiplier
        RETURN total
    )
  }
  RETURN accumulate([1, 2])
}
RETURN (
  FOR factor IN [1, 10]
    LET inside = outer(factor)
    RETURN { factor, inside, total }
)
`, []any{
			map[string]any{"factor": 1, "inside": []any{1, 3}, "total": 3},
			map[string]any{"factor": 10, "inside": []any{13, 33}, "total": 33},
		}, "Mutable captured VAR survives loops inside and outside UDFs"),
	})
}
