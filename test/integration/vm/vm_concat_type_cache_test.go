package vm_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

// A subquery may widen an outer variable's type while the expression around it
// is being compiled, so a type inferred before the subquery must not decide
// whether an addition after it is a concatenation.
func TestConcatTypeAfterSubqueryAssignment(t *testing.T) {
	cases := []spec.Spec{
		Native(`
			VAR x = "s"
			RETURN (FOR i IN [1] x = 2 RETURN 1)[0] * (x + 1) + 0
		`, int64(3), "addition after the assignment stays numeric"),
	}

	RunSpecsLevels(t, cases, spec.AllOptimizationLevels()...)
	RunDebugSpecs(t, cases)
}
