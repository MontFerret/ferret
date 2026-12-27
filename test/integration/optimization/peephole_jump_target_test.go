package optimization_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	"github.com/MontFerret/ferret/v2/test/spec/exec"
)

// TestPeepholeKeepsAdditionOperandAcrossBranches adds a value that the
// branches of a conditional, MATCH or coalescing expression produce. The
// branches meet at the addition, and the last of them loads a constant. The
// addition has to use what the taken branch produced at every optimization
// level and with debug information.
func TestPeepholeKeepsAdditionOperandAcrossBranches(t *testing.T) {
	seven := vm.WithParam("p", runtime.NewInt(7))
	two := vm.WithParam("p", runtime.NewInt(2))

	cases := []spec.Spec{
		exec.Native("LET a = @p\nRETURN a + (a > 3 ? a : 1)", int64(14),
			"conditional takes its variable branch").Env(seven),
		exec.Native("LET a = @p\nRETURN a + (a > 3 ? a : 1)", int64(3),
			"conditional takes its constant branch").Env(two),
		exec.Native("LET a = @p\nLET b = (a > 3 ? a : 1)\nRETURN a + b", int64(14),
			"conditional bound to a variable").Env(seven),
		exec.Native("LET a = @p\nRETURN a + (a > 3 ? 2 : 1)", int64(9),
			"conditional with a constant in both branches").Env(seven),
		exec.Native("LET a = @p\nRETURN a + (MATCH a { 7 => a, _ => 5 })", int64(14),
			"match takes its variable arm").Env(seven),
		exec.Native("LET a = @p\nRETURN a + (a ?? 1)", int64(14),
			"coalescing keeps its left value").Env(seven),
		exec.Native("LET a = @p\nRETURN a + (a == 'x' ? a : 'y')", "xx",
			"string concatenation").Env(vm.WithParam("p", runtime.NewString("x"))),
		exec.Array("LET a = @p\nRETURN (FOR i IN [1, 7] RETURN a + (i > 3 ? i : 1))", []any{8, 14},
			"conditional inside a loop").Env(seven),
		exec.Native("LET a = @p\nFUNC f(x) => x + (x > 3 ? x : 1)\nRETURN f(a)", int64(14),
			"conditional inside a function").Env(seven),
	}

	exec.RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
	exec.RunDebugSpecs(t, cases)
}
