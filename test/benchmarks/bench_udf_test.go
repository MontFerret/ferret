package benchmarks_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm"
)

type udfArityCase struct {
	name   string
	params string
	args   string
}

var udfArityCases = []udfArityCase{
	{name: "A0", params: "", args: ""},
	{name: "A1", params: "a", args: "1"},
	{name: "A2", params: "a, b", args: "1, 2"},
	{name: "A3", params: "a, b, c", args: "1, 2, 3"},
	{name: "A4", params: "a, b, c, d", args: "1, 2, 3, 4"},
	{name: "A6", params: "a, b, c, d, e, f", args: "1, 2, 3, 4, 5, 6"},
}

const udfTransitiveCaptureQuery = `
LET base = 1

FUNC target(value) => base + value
FUNC forward(value) => target(value)

RETURN FOR i IN 1..500
  RETURN forward(i)
`

const (
	udfDirectForQuery = `
FUNC project(items) {
  RETURN FOR item IN items {
    RETURN item * 2
  }
}
RETURN project(1..500)
`
	udfFallthroughForQuery = `
FUNC project(items) {
  FOR item IN items {
    RETURN item * 2
  }
}
RETURN project(1..500)
`
	udfExplicitWrapperForQuery = `
FUNC project(items) {
  LET result = (
    FOR item IN items {
      RETURN item * 2
    }
  )
  RETURN result
}
RETURN project(1..500)
`
)

func udfReturnExpr(params string) string {
	if params == "" {
		return "1"
	}

	parts := strings.Split(params, ",")
	return strings.TrimSpace(parts[0])
}

func udfTopLevelQuery(a udfArityCase) string {
	expr := udfReturnExpr(a.params)

	return fmt.Sprintf(`
FUNC f(%s) => %s
RETURN f(%s)
`, a.params, expr, a.args)
}

func udfNestedQuery(a udfArityCase) string {
	expr := udfReturnExpr(a.params)

	return fmt.Sprintf(`
FUNC outer(%s) {
  FUNC inner(%s) {
    RETURN %s
  }
  LET v = inner(%s)
  RETURN v
}
RETURN outer(%s)
`, a.params, a.params, expr, a.args, a.args)
}

func hostTopLevelQuery(a udfArityCase) string {
	return fmt.Sprintf(`
RETURN TEST(%s)
`, a.args)
}

func hostOption(a udfArityCase) vm.EnvironmentOption {
	return withBuilder(func(b *runtime.FunctionsBuilder) {
		switch a.name {
		case "A0":
			b.A0().Add("TEST", func(ctx runtime.CallContext) (runtime.Value, error) {
				return runtime.True, nil
			})
		case "A1":
			b.A1().Add("TEST", func(ctx runtime.CallContext, arg runtime.Value) (runtime.Value, error) {
				return runtime.True, nil
			})
		case "A2":
			b.A2().Add("TEST", func(ctx runtime.CallContext, arg1, arg2 runtime.Value) (runtime.Value, error) {
				return runtime.True, nil
			})
		case "A3":
			b.A3().Add("TEST", func(ctx runtime.CallContext, arg1, arg2, arg3 runtime.Value) (runtime.Value, error) {
				return runtime.True, nil
			})
		case "A4":
			b.A4().Add("TEST", func(ctx runtime.CallContext, arg1, arg2, arg3, arg4 runtime.Value) (runtime.Value, error) {
				return runtime.True, nil
			})
		default:
			b.Var().Add("TEST", func(ctx runtime.CallContext, args ...runtime.Value) (runtime.Value, error) {
				return runtime.True, nil
			})
		}
	})
}

func BenchmarkUdfCalls(b *testing.B) {
	for _, c := range udfArityCases {
		c := c

		b.Run(fmt.Sprintf("UDF/TopLevel/%s/None", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkNone(b, udfTopLevelQuery(c))
		})
		b.Run(fmt.Sprintf("UDF/TopLevel/%s/Basic", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkBasic(b, udfTopLevelQuery(c))
		})
		b.Run(fmt.Sprintf("UDF/TopLevel/%s/Full", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkFull(b, udfTopLevelQuery(c))
		})
		b.Run(fmt.Sprintf("UDF/Nested/%s/None", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkNone(b, udfNestedQuery(c))
		})
		b.Run(fmt.Sprintf("UDF/Nested/%s/Basic", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkBasic(b, udfNestedQuery(c))
		})
		b.Run(fmt.Sprintf("UDF/Nested/%s/Full", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkFull(b, udfNestedQuery(c))
		})
	}
}

func BenchmarkUdfCalls_HostBaseline(b *testing.B) {
	for _, c := range udfArityCases {
		c := c

		b.Run(fmt.Sprintf("Host/TopLevel/%s/None", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkNone(b, hostTopLevelQuery(c), hostOption(c))
		})
		b.Run(fmt.Sprintf("Host/TopLevel/%s/Basic", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkBasic(b, hostTopLevelQuery(c), hostOption(c))
		})
		b.Run(fmt.Sprintf("Host/TopLevel/%s/Full", c.name), func(b *testing.B) {
			b.ReportAllocs()
			RunBenchmarkFull(b, hostTopLevelQuery(c), hostOption(c))
		})
	}
}

func BenchmarkUdfCalls_TransitiveCapture_None(b *testing.B) {
	RunBenchmarkNone(b, udfTransitiveCaptureQuery)
}

func BenchmarkUdfCalls_TransitiveCapture_Basic(b *testing.B) {
	RunBenchmarkBasic(b, udfTransitiveCaptureQuery)
}

func BenchmarkUdfCalls_TransitiveCapture_Full(b *testing.B) {
	RunBenchmarkFull(b, udfTransitiveCaptureQuery)
}

func BenchmarkUdfCalls_DirectFor_None(b *testing.B) {
	RunBenchmarkNone(b, udfDirectForQuery)
}

func BenchmarkUdfCalls_DirectFor_Basic(b *testing.B) {
	RunBenchmarkBasic(b, udfDirectForQuery)
}

func BenchmarkUdfCalls_DirectFor_Full(b *testing.B) {
	RunBenchmarkFull(b, udfDirectForQuery)
}

func BenchmarkUdfCalls_FallthroughFor_None(b *testing.B) {
	RunBenchmarkNone(b, udfFallthroughForQuery)
}

func BenchmarkUdfCalls_FallthroughFor_Basic(b *testing.B) {
	RunBenchmarkBasic(b, udfFallthroughForQuery)
}

func BenchmarkUdfCalls_FallthroughFor_Full(b *testing.B) {
	RunBenchmarkFull(b, udfFallthroughForQuery)
}

func BenchmarkUdfCalls_ExplicitWrapperFor_None(b *testing.B) {
	RunBenchmarkNone(b, udfExplicitWrapperForQuery)
}

func BenchmarkUdfCalls_ExplicitWrapperFor_Basic(b *testing.B) {
	RunBenchmarkBasic(b, udfExplicitWrapperForQuery)
}

func BenchmarkUdfCalls_ExplicitWrapperFor_Full(b *testing.B) {
	RunBenchmarkFull(b, udfExplicitWrapperForQuery)
}
