package compiler_test

import (
	"fmt"
	"strings"
)

// compilerScalingWorkload is a generated program whose size is controlled by an
// element count. The COMP.1 evaluation of issue #1089 measured these shapes.
type compilerScalingWorkload struct {
	build   func(n int) string
	name    string
	sizes   []int
	invalid bool
}

// The sizes keep every program below 64 KiB of source, except the largest
// ConditionalDeclarations, which the contributor's benchmark defines.
var (
	compilerScalingSizes = []int{32, 256, 500, 1000, 2000, 4000}

	// compilerScalingSumSizes adds 5,460 arguments, which is the 16 KiB
	// argument list of the original report.
	compilerScalingSumSizes = []int{32, 256, 500, 1000, 2000, 4000, 5460}

	compilerScalingBranchSizes = []int{32, 256, 500, 1000}

	compilerScalingLiveSizes = []int{32, 125, 250, 500, 1000}
)

// compilerScalingSizesOf returns the element counts a workload is offered at.
func compilerScalingSizesOf(w compilerScalingWorkload) []int {
	if w.sizes == nil {
		return compilerScalingSizes
	}

	return w.sizes
}

func compilerScalingJoin(n int, item, sep string) string {
	return strings.Repeat(item+sep, n-1) + item
}

func compilerScalingLines(n int, head, tail string, line func(out *strings.Builder, i int)) string {
	var out strings.Builder

	out.WriteString(head)

	for i := range n {
		line(&out, i)
	}

	out.WriteString(tail)

	return out.String()
}

// compilerScalingWorkloads lists the shapes in three groups: the five from the
// contributor's BenchmarkCompilerScaling (same text), the shapes of the original
// issue with matched malformed endings, and bounded probes of reported limits.
func compilerScalingWorkloads() []compilerScalingWorkload {
	return []compilerScalingWorkload{
		{name: "ArithmeticChain", build: func(n int) string {
			return "LET a = 1 RETURN " + compilerScalingJoin(n, "a", " + ")
		}},
		{name: "ConcatChain", build: func(n int) string {
			return "LET a = 'a' RETURN " + compilerScalingJoin(n, "a", " + ")
		}},
		{name: "ArgumentList", build: func(n int) string {
			return "RETURN F(" + compilerScalingJoin(n, "1", ", ") + ")"
		}},
		{name: "AndChain", build: func(n int) string {
			return "LET a = 1 RETURN " + compilerScalingJoin(n, "a == 1", " AND ")
		}},
		{name: "ConditionalDeclarations", build: func(n int) string {
			return compilerScalingLines(n, "LET a = 1\n", "RETURN a", func(out *strings.Builder, i int) {
				fmt.Fprintf(out, "LET v%d = a > %d ? 'x' : 'y'\n", i, i)
			})
		}},

		{name: "LiteralAddition", build: func(n int) string {
			return "RETURN " + compilerScalingJoin(n, "1", " + ")
		}},
		{name: "LiteralAdditionOpen", invalid: true, build: func(n int) string {
			return "RETURN " + compilerScalingJoin(n, "1", " + ") + " +"
		}},
		{name: "LiteralConcat", build: func(n int) string {
			return "RETURN " + compilerScalingJoin(n, "'a'", " + ")
		}},
		{name: "SumArguments", sizes: compilerScalingSumSizes, build: func(n int) string {
			return "RETURN SUM(" + compilerScalingJoin(n, "1", ", ") + ")"
		}},
		{name: "SumArgumentsOpen", sizes: compilerScalingSumSizes, invalid: true, build: func(n int) string {
			return "RETURN SUM(" + compilerScalingJoin(n, "1", ", ")
		}},
		{name: "VariadicCall", build: compilerScalingVariadicCall},
		{name: "ArrayLiteral", build: func(n int) string {
			return "RETURN [" + compilerScalingJoin(n, "1", ", ") + "]"
		}},
		{name: "BranchHeavy", sizes: compilerScalingBranchSizes, build: func(n int) string {
			return compilerScalingLines(n, "LET a = @p\n", "RETURN a", func(out *strings.Builder, i int) {
				fmt.Fprintf(out, "LET v%d = a > %d ? 'x' : (a < %d ? 'y' : 'z')\n", i, i, i)
			})
		}},

		{name: "LiveAcrossBranches", sizes: compilerScalingLiveSizes, build: compilerScalingLiveAcrossBranches},
		{name: "NestedParentheses", sizes: []int{8, 16, 32, 64, 128, 256}, build: func(n int) string {
			return "RETURN " + strings.Repeat("(", n) + "1" + strings.Repeat(")", n)
		}},
		{name: "CallStatements", sizes: []int{32, 256, 500, 1000, 2000}, build: func(n int) string {
			return compilerScalingLines(n, "", "RETURN v0", func(out *strings.Builder, i int) {
				fmt.Fprintf(out, "LET v%d = F(%d)\n", i, i)
			})
		}},
		{name: "Trivial", sizes: []int{1}, build: func(int) string { return "RETURN 1" }},
	}
}

// compilerScalingVariadicCall passes the arguments 1 through n, so a callable
// ARGS fixture can observe their number and order.
func compilerScalingVariadicCall(n int) string {
	var out strings.Builder

	out.WriteString("RETURN ARGS(")

	for i := 1; i <= n; i++ {
		if i > 1 {
			out.WriteString(", ")
		}

		fmt.Fprintf(&out, "%d", i)
	}

	out.WriteString(")")

	return out.String()
}

// compilerScalingLiveAcrossBranches declares n variables, branches n times and
// then reads every variable, so each one is live across every branch.
func compilerScalingLiveAcrossBranches(n int) string {
	var out strings.Builder

	for i := range n {
		fmt.Fprintf(&out, "LET v%d = @p\n", i)
	}

	for i := range n {
		fmt.Fprintf(&out, "LET r%d = v%d > 0 ? v%d : v%d\n", i, i, i, (i+1)%n)
	}

	for i := range n {
		fmt.Fprintf(&out, "LET s%d = v%d\n", i, i)
	}

	out.WriteString("RETURN s0")

	return out.String()
}
