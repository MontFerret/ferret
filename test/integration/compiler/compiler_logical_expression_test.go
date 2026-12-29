package compiler_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/test/spec"
	specexec "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestLogicalExpressionsExecuteAtStatementEnd(t *testing.T) {
	specexec.RunSpecs(t, []spec.Spec{
		specexec.S(`RETURN false ? 1 : true OR false`, true),
		specexec.S(`LET a = false ? 1 : true OR false RETURN a`, true),
		specexec.S(`RETURN 2 AND true OR true AND 0`, true),
		specexec.S(`RETURN NOT ((true) OR (NOT (2)))`, false),
		specexec.S(`RETURN [false ? 1 : true OR false]`, []any{true}),
		specexec.S(`RETURN false OR true AND false`, false),
		specexec.S(`RETURN 0 OR 1 AND 2`, float64(2)),
		specexec.S(`RETURN NOT (true OR false)`, false),
		specexec.S(`RETURN NOT NOT (true OR false)`, true),
		specexec.S(`RETURN true ? false : true OR false`, false),
		specexec.S(`RETURN false ? true OR false : true AND false`, false),
		specexec.S(`RETURN true ? false OR true : false AND true`, true),
		specexec.S(`RETURN 1 ? 2 : 3 AND 4`, float64(2)),
		specexec.S(`RETURN false ? 1 : true OR false OR true`, true),
		specexec.S(`LET a = false ? 1 : true OR false
RETURN a`, true),
		specexec.S(`VAR a = 0
a = false ? 1 : true OR false
RETURN a`, true),
		specexec.S(`FUNC f() => false ? 1 : true OR false
RETURN f()`, true),
		specexec.S(`FUNC f() { RETURN false ? 1 : true OR false }
RETURN f()`, true),
		specexec.S(`RETURN FOR i IN [1, 2] FILTER i == 1 OR false RETURN i`, []any{float64(1)}),
		specexec.S(`RETURN FOR i IN [1, 2] FILTER false ? 1 : true OR false RETURN i`, []any{float64(1), float64(2)}),
		specexec.S(`LET ready = true
ready OR false
RETURN ready`, true),
	})
}
