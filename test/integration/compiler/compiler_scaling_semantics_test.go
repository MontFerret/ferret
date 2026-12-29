package compiler_test

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/test/internal/compilerscaling"
)

// FERRET_COMPILER_SCALING_SIZES adds element counts, comma separated, to the
// semantic checks of the scaling workloads. The default is each workload's
// smallest size, which keeps the test cheap at every optimization level. At
// 4,000 elements one compilation of ConditionalDeclarations takes more than
// 8 GB of memory on a revision without the optimizations of issue #1089.
const compilerScalingSizesEnv = "FERRET_COMPILER_SCALING_SIZES"

// TestCompilerScalingWorkloadSemantics runs every scaling workload at every
// optimization level and with debug information. The benchmarks time
// compilation alone; this test checks what the compiled programs do, including
// the number and order of the arguments a long call receives.
func TestCompilerScalingWorkloadSemantics(t *testing.T) {
	requested := compilerScalingRequestedSizes(t)
	modes := snapshotModes(t)

	for _, w := range compilerScalingWorkloads() {
		if largest := slices.Max(compilerScalingSizesOf(w)); slices.ContainsFunc(requested, func(n int) bool { return n > largest }) {
			t.Logf("%s is not run above its largest size, %d", w.name, largest)
		}

		for _, n := range compilerScalingSmallSizes(w, requested) {
			c := snapshotCase{id: w.name, query: w.build(n), execute: !w.invalid}

			for _, mode := range modes {
				t.Run(fmt.Sprintf("%s/n=%d/%s", w.name, n, mode.name), func(t *testing.T) {
					record := takeSnapshot(mode, c, snapshotOptions{})

					if !w.invalid {
						checkCompilerObserved(t, mode, record, compilerScalingWant(w.name, n))
					} else if record.Accepted || len(record.Diagnostics) == 0 {
						t.Errorf("malformed workload accepted=%t with %d diagnostics", record.Accepted, len(record.Diagnostics))
					}
				})
			}
		}
	}
}

// compilerScalingSmallSizes returns the sizes at which a workload is checked.
// Requested sizes beyond the workload's own largest size are ignored, so a
// bounded probe is never enlarged.
func compilerScalingSmallSizes(w compilerScalingWorkload, requested []int) []int {
	own := compilerScalingSizesOf(w)
	sizes := []int{own[0]}

	for _, n := range requested {
		if n <= slices.Max(own) && !slices.Contains(sizes, n) {
			sizes = append(sizes, n)
		}
	}

	return sizes
}

func compilerScalingRequestedSizes(t *testing.T) []int {
	t.Helper()

	var sizes []int

	for _, field := range strings.FieldsFunc(os.Getenv(compilerScalingSizesEnv), func(r rune) bool { return r == ',' }) {
		n, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil || n < 1 {
			t.Fatalf("%s: invalid size %q", compilerScalingSizesEnv, field)
		}

		sizes = append(sizes, n)
	}

	return sizes
}

// compilerScalingWant states what running a workload of n elements must
// produce: its result as JSON and the host calls it makes, in order.
func compilerScalingWant(name string, n int) compilerObserved {
	one := runtime.NewInt(1)
	ones := make([]runtime.Value, n)

	for i := range ones {
		ones[i] = one
	}

	count := strconv.Itoa(n)

	switch name {
	case "ArithmeticChain", "LiteralAddition":
		return compilerObserved{result: count}
	case "ConcatChain", "LiteralConcat":
		return compilerObserved{result: strconv.Quote(strings.Repeat("a", n))}
	case "ArgumentList":
		return compilerObserved{result: count, calls: []string{snapshotCall("F", ones...)}}
	case "SumArguments":
		return compilerObserved{result: count, calls: []string{snapshotCall("SUM", ones...)}}
	case "VariadicCall":
		args := make([]runtime.Value, n)
		for i := range args {
			args[i] = runtime.NewInt(i + 1)
		}

		return compilerObserved{result: count, calls: []string{snapshotCall("ARGS", args...)}}
	case "AndChain":
		return compilerObserved{result: "true"}
	case "ArrayLiteral":
		return compilerObserved{result: "[" + compilerscaling.Join(n, "1", ",") + "]"}
	case "BranchHeavy", "LiveAcrossBranches":
		return compilerObserved{result: "7"}
	case "CallStatements":
		calls := make([]string, n)
		for i := range calls {
			calls[i] = snapshotCall("F", runtime.NewInt(i))
		}

		return compilerObserved{result: "1", calls: calls}
	case "ConditionalDeclarations", "NestedParentheses", "Trivial":
		return compilerObserved{result: "1"}
	default:
		panic("no expected result for the scaling workload " + name)
	}
}
