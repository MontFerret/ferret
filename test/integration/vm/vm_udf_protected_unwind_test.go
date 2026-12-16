package vm_test

import (
	"testing"

	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
)

func TestUDFProtectedUnwindDeepFrames(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		Array(`
FUNC ok() => 9
FUNC bomb() => T::FAIL()
FUNC level2() => bomb()
FUNC level1() => level2()
FUNC guard() {
  LET failed = level1()?
  LET safe = ok()
  RETURN [failed, safe]
}
RETURN guard()
`, []any{nil, 9}, "Protected unwind drops nested frames and resumes caller"),
		Nil(`
FUNC dive(n) {
  RETURN MATCH n {
    0 => T::FAIL(),
    _ => dive(n - 1),
  }
}
RETURN dive(8)?
`, "Protected unwind across deep recursion"),
		Array(`
FUNC bomb() => T::FAIL()
FUNC level2() => bomb()
FUNC level1() => level2()
FUNC once() => level1()?
RETURN [once(), once(), once()]
`, []any{nil, nil, nil}, "Repeated protected unwinds in one run"),
		Array(`
FUNC outer() {
  VAR total = 1
  FUNC wrapper(v) {
    FUNC setAndFail(next) {
      total = next
      RETURN T::FAIL()
    }
    RETURN setAndFail(v)
  }

  LET failed = wrapper(9)?
  RETURN [failed, total]
}
RETURN outer()
`, []any{nil, 9}, "Protected unwind preserves updated promoted VAR state"),
	})
}

func TestUDFCallErrorReturnFallback(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		S(`
FUNC f() => 1 / 0
RETURN f() ON ERROR RETURN 0
`, 0, "Arrow UDF failure is recovered by the call site's fallback"),
		S(`
FUNC f() => 1 / 0
RETURN (f()) ON ERROR RETURN 0
`, 0, "Parenthesized UDF call is recovered by its fallback"),
		S(`
FUNC f() => 1 / 0
LET v = f() ON ERROR RETURN 0
RETURN v
`, 0, "UDF call in a LET is recovered by its fallback"),
		S(`
FUNC f() {
  LET v = T::FAIL()
  RETURN v
}
RETURN f() ON ERROR RETURN 0
`, 0, "Host failure inside a block-bodied UDF is recovered by the call site's fallback"),
		Array(`
FUNC ok() => 9
FUNC bomb() => T::FAIL()
FUNC level2() => bomb()
FUNC level1() => level2()
RETURN [level1() ON ERROR RETURN 5, ok(), level1() ON ERROR RETURN 6]
`, []any{5, 9, 6}, "Fallback unwinds nested frames and resumes the caller"),
		S(`
FUNC f() => (1 / 0) ON ERROR RETURN 1
RETURN f() ON ERROR RETURN 2
`, 1, "Recovery inside the UDF takes precedence over the call site"),
		S(`
FUNC bomb() => T::FAIL()
FUNC middle() => bomb() ON ERROR RETURN 3
RETURN middle() ON ERROR RETURN 4
`, 3, "The nearest call site with a fallback recovers the failure"),
		Array(`
FUNC bomb() => T::FAIL()
FUNC level1() => bomb()
FUNC guard() => level1()?
RETURN [guard() ON ERROR RETURN 1, level1() ON ERROR RETURN 2]
`, []any{nil, 2}, "Protected call inside the UDF takes precedence over the call site"),
		S(`
FUNC f() => 1 / 0
RETURN f() ON ERROR RETRY 2 OR RETURN 7
`, 7, "Retry fallback recovers a UDF failure"),
	})
}
