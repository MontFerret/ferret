package vm_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	spec "github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestForWhile(t *testing.T) {
	cases := []spec.Spec{
		Array("RETURN FOR i WHILE false RETURN i", []any{}, "false predicate"),
		Array("RETURN FOR i WHILE UNTIL(5) RETURN i", []any{0, 1, 2, 3, 4}, "until counter"),
		Array(`
			RETURN FOR i WHILE COUNTER() < 5
				LET y = i + 1
				FOR x IN 1..y
					RETURN i * x
		`, []any{0, 1, 2, 2, 4, 6, 3, 6, 9, 12, 4, 8, 12, 16, 20}, "nested counter"),
	}
	for i := range cases {
		cases[i] = cases[i].Env(vm.WithFunctionsRegistrar(spec.RegisterForWhileHelpers))
	}
	RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
}

func TestForWhileUntilAccepts64BitLimit(t *testing.T) {
	probe := Native("RETURN UNTIL(2147483648)", true).
		Env(vm.WithFunctionsRegistrar(spec.RegisterForWhileHelpers))
	RunSpecsLevels(t, []spec.Spec{probe}, compiler.Basic)
}
