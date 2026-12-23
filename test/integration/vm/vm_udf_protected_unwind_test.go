package vm_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
	"github.com/MontFerret/ferret/v2/test/spec"
	. "github.com/MontFerret/ferret/v2/test/spec/exec"
	. "github.com/MontFerret/ferret/v2/test/spec/mock"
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
	})
}

func TestUDFCallErrorRetryFallbackAttemptCount(t *testing.T) {
	for _, level := range []compiler.OptimizationLevel{compiler.None, compiler.Full} {
		callCount := 0

		RunSpecsWith(
			t,
			fmt.Sprintf("VM/%s", level),
			mustNewCompiler(t, compiler.WithOptimizationLevel(level)),
			[]spec.Spec{
				S(`FUNC f() => STEP()
RETURN f() ON ERROR RETRY 2 OR RETURN 7`, 7, "Retry fallback recovers a UDF failure after exhausting every retry"),
			},
			vm.WithFunction("STEP", func(context.Context, ...runtime.Value) (runtime.Value, error) {
				callCount++
				return runtime.None, fmt.Errorf("boom-%d", callCount)
			}),
		)

		if got, want := callCount, 3; got != want {
			t.Fatalf("unexpected retry attempt count for %s: got %d, want %d", level, got, want)
		}
	}
}

func TestUDFCallErrorRecoveryInOtherCatchRegions(t *testing.T) {
	RunSpecs(t, []spec.Spec{
		Nil(`
FUNC f() => T::FAIL()
RETURN (f() + 1)?
`, "Protected optional suppression recovers a UDF failure"),
		Array(`
FUNC g(i) {
  RETURN MATCH i {
    2 => T::FAIL(),
    _ => i,
  }
}
RETURN (FOR i IN [1, 2] RETURN g(i))?
`, []any{1}, "Protected FOR expression recovers a UDF failure raised mid-iteration"),
	})
}

func TestUDFCallErrorSuppressionInLoop(t *testing.T) {
	const query = `FUNC g(i) => 10 / i
RETURN (FOR i IN [1, 0] RETURN `
	RunSpecsLevels(t, []spec.Spec{
		Array(query+"(g(i) + 1)?)", []any{11, nil}, "Optional expression clears the previous iteration's result"),
		Array(query+"(g(i) + 1) ON ERROR RETURN NONE)", []any{11, nil}, "Explicit suppression clears the previous iteration's result"),
		Array(`FUNC rows(i) => [10 / i]
RETURN (FOR i IN [1, 0] RETURN (FOR x IN rows(i) RETURN x)?)`, []any{[]any{10}, nil}, "A failed source leaves no result from the previous loop"),
		Array(`FUNC val(i) => 10 / i
RETURN (FOR i IN [1, 0] RETURN (FOR x IN [1, i] RETURN val(x))?)`, []any{[]any{10, 10}, []any{10}}, "A failed loop body keeps this iteration's partial result"),
		Array(`FUNC val(i) => 10 / i
RETURN (FOR i IN [0, 2] RETURN (FOR x IN [1, i, 5] LIMIT 1, 2 RETURN val(x))?)`, []any{[]any{}, []any{5, 2}}, "A failed loop body resets its offset and limit"),
	}, spec.AllOptimizationLevels()...)
}

func TestUDFCallErrorRecoveryInWaitForEventOnError(t *testing.T) {
	RunSpecFactory(t, func() []spec.Spec {
		return []spec.Spec{
			S(`FUNC boom() => T::FAIL()
RETURN WAITFOR EVENT "test" IN SOURCE()
	TRIGGER boom()
	TIMEOUT 1ms
	ON ERROR RETURN "error"`, "error", "WAITFOR EVENT ON ERROR recovers a UDF failure raised by TRIGGER"),
		}
	}, vm.WithFunction("SOURCE", func(context.Context, ...runtime.Value) (runtime.Value, error) {
		return NewBlockingObservable(), nil
	}))
}
