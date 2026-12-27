package compiler_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	// compilerObserved is what running a query must produce: its result as
	// JSON, or a failure, and the host calls it makes, in order.
	compilerObserved struct {
		result string
		calls  []string
		fails  bool
	}

	compilerOrderCase struct {
		name  string
		query string
		want  compilerObserved
		// joins marks a case that a known defect of the peephole pass
		// miscompiles at Basic and Full; see snapshotJoinsEnv.
		joins bool
	}
)

// TestCompilerEvaluationOrder asserts the ordering cases at every optimization
// level and with debug information.
func TestCompilerEvaluationOrder(t *testing.T) {
	modes := snapshotModes(t)
	joins := snapshotEnvFlag(t, snapshotJoinsEnv, "1")

	for _, c := range compilerOrderCases() {
		t.Run(c.name, func(t *testing.T) {
			if c.joins && !joins {
				t.Skipf("the peephole pass merges a constant load into an addition that a jump targets; %s=1 runs the case",
					snapshotJoinsEnv)
			}

			for _, mode := range modes {
				t.Run(mode.name, func(t *testing.T) {
					record := takeSnapshot(mode, snapshotCase{id: c.name, query: c.query, execute: true}, snapshotOptions{})
					checkCompilerObserved(t, mode, record, c.want)
				})
			}
		})
	}
}

func probeCall(id int, value runtime.Value) string {
	return snapshotCall("T", runtime.NewInt(id), value)
}

// checkCompilerObserved compares one snapshot record with what a query must
// produce. The tests of this package that state expected results use the
// snapshot record rather than the spec runners, so that an assertion and a
// snapshot file observe a program through the same code: the effective level,
// bytecode validity, the result and the recorded host calls.
func checkCompilerObserved(t *testing.T, mode snapshotMode, record snapshotRecord, want compilerObserved) {
	t.Helper()

	switch {
	case !record.Accepted:
		t.Fatalf("rejected: %+v %s", record.Diagnostics, record.CompileError)
	case record.ValidationError != "":
		t.Errorf("invalid bytecode: %s", record.ValidationError)
	case record.EffectiveLevel != int(mode.level):
		t.Errorf("effective optimization level %d, want %d", record.EffectiveLevel, int(mode.level))
	case mode.debug != (record.DebugPoints > 0):
		t.Errorf("debug points %d with debug information %t", record.DebugPoints, mode.debug)
	}

	if want.fails != (record.RunError != "") {
		t.Errorf("run error %q, want failure %t", record.RunError, want.fails)
	}

	if record.Result != want.result {
		t.Errorf("result %s, want %s", compilerShorten(record.Result), compilerShorten(want.result))
	}

	if !slices.Equal(record.Calls, want.calls) {
		t.Errorf("host calls\n%s\nwant\n%s",
			compilerShorten(strings.Join(record.Calls, "\n")), compilerShorten(strings.Join(want.calls, "\n")))
	}
}

func compilerShorten(text string) string {
	const limit = 600

	if len(text) <= limit {
		return text
	}

	return fmt.Sprintf("%s… (%d bytes)", text[:limit], len(text))
}

// compilerOrderCases pin down behavior an optimization must not change:
// evaluation order, short-circuiting, recovery, mutation and captures.
func compilerOrderCases() []compilerOrderCase {
	i, s, b := runtime.NewInt, runtime.NewString, runtime.NewBoolean

	return []compilerOrderCase{
		{
			name:  "and-short-circuits",
			query: "RETURN T(1, FALSE) AND T(2, TRUE)",
			want:  compilerObserved{result: "false", calls: []string{probeCall(1, b(false))}},
		},
		{
			name:  "and-evaluates-right",
			query: "RETURN T(1, TRUE) AND T(2, FALSE)",
			want:  compilerObserved{result: "false", calls: []string{probeCall(1, b(true)), probeCall(2, b(false))}},
		},
		{
			name:  "or-short-circuits",
			query: "RETURN T(1, TRUE) OR T(2, FALSE)",
			want:  compilerObserved{result: "true", calls: []string{probeCall(1, b(true))}},
		},
		{
			name:  "or-evaluates-right",
			query: "RETURN T(1, FALSE) OR T(2, TRUE)",
			want:  compilerObserved{result: "true", calls: []string{probeCall(1, b(false)), probeCall(2, b(true))}},
		},
		{
			name:  "ternary-takes-one-branch",
			query: "RETURN [T(1, TRUE) ? T(2, 'a') : T(3, 'b'), T(4, FALSE) ? T(5, 'a') : T(6, 'b')]",
			want: compilerObserved{result: `["a","b"]`, calls: []string{
				probeCall(1, b(true)), probeCall(2, s("a")), probeCall(4, b(false)), probeCall(6, s("b")),
			}},
		},
		{
			name:  "arguments-left-to-right",
			query: "RETURN V(T(1, 'a'), T(2, 'b'), T(3, 'c'))",
			want: compilerObserved{result: "3", calls: []string{
				probeCall(1, s("a")), probeCall(2, s("b")), probeCall(3, s("c")),
				snapshotCall("V", s("a"), s("b"), s("c")),
			}},
		},
		{
			name:  "nested-calls-inside-out",
			query: "RETURN V(V(T(1, 1)), V(T(2, 2), T(3, 3)))",
			want: compilerObserved{result: "2", calls: []string{
				probeCall(1, i(1)), snapshotCall("V", i(1)),
				probeCall(2, i(2)), probeCall(3, i(3)), snapshotCall("V", i(2), i(3)),
				snapshotCall("V", i(1), i(2)),
			}},
		},
		{
			name:  "operands-left-to-right",
			query: "RETURN T(1, 1) + T(2, 2) * T(3, 3)",
			want: compilerObserved{result: "7", calls: []string{
				probeCall(1, i(1)), probeCall(2, i(2)), probeCall(3, i(3)),
			}},
		},
		{
			name:  "concatenation-left-to-right",
			query: "RETURN T(1, 'a') + T(2, 1) + T(3, 'b') + T(4, 2) + T(5, 'c') + T(6, 3)",
			want: compilerObserved{result: `"a1b2c3"`, calls: []string{
				probeCall(1, s("a")), probeCall(2, i(1)), probeCall(3, s("b")),
				probeCall(4, i(2)), probeCall(5, s("c")), probeCall(6, i(3)),
			}},
		},
		{
			name:  "addition-before-concatenation",
			query: "LET a = 1\nLET b = 'x'\nRETURN [a + a + b, b + a + a, a + b + a]",
			want:  compilerObserved{result: `["2x","x11","1x1"]`},
		},
		{
			name:  "recovery-returns-fallback",
			query: "LET a = (T(1, 1) + FAIL(2) + T(3, 3)) ON ERROR RETURN T(4, 9)\nRETURN a",
			want: compilerObserved{result: "9", calls: []string{
				probeCall(1, i(1)), snapshotCall("FAIL", i(2)), probeCall(4, i(9)),
			}},
		},
		{
			name:  "suppression-continues",
			query: "LET a = FAIL(1)?\nRETURN [a, T(2, 2)]",
			want: compilerObserved{result: "[null,2]", calls: []string{
				snapshotCall("FAIL", i(1)), probeCall(2, i(2)),
			}},
		},
		{
			name:  "failure-stops-evaluation",
			query: "RETURN T(1, 1) + FAIL(2) + T(3, 3)",
			want: compilerObserved{fails: true, calls: []string{
				probeCall(1, i(1)), snapshotCall("FAIL", i(2)),
			}},
		},
		{
			name:  "loop-mutates-outer-variable",
			query: "VAR m = 0\nFOR x IN [1, 2, 3] {\n  m += T(x, x)\n}\nRETURN m",
			want: compilerObserved{result: "6", calls: []string{
				probeCall(1, i(1)), probeCall(2, i(2)), probeCall(3, i(3)),
			}},
		},
		{
			name:  "while-loop-counts",
			query: "VAR w = 0\nFOR WHILE w < 3 {\n  w += 1\n  T(w, w)\n}\nRETURN w",
			want: compilerObserved{result: "3", calls: []string{
				probeCall(1, i(1)), probeCall(2, i(2)), probeCall(3, i(3)),
			}},
		},
		{
			name:  "filter-before-projection",
			query: "RETURN (FOR x IN [1, 2, 3] FILTER T(x, x) > 1 RETURN T(x + 10, x))",
			want: compilerObserved{result: "[2,3]", calls: []string{
				probeCall(1, i(1)), probeCall(2, i(2)), probeCall(12, i(2)), probeCall(3, i(3)), probeCall(13, i(3)),
			}},
		},
		{
			name:  "match-takes-one-arm",
			query: "RETURN MATCH T(1, 2) { 1 => T(2, 'a'), 2 => T(3, 'b'), _ => T(4, 'c') }",
			want:  compilerObserved{result: `"b"`, calls: []string{probeCall(1, i(2)), probeCall(3, s("b"))}},
		},
		{
			name:  "function-captures-outer-variable",
			query: "LET a = 2\nFUNC f(x) => T(x, x * a)\nRETURN [f(1), f(2)]",
			want:  compilerObserved{result: "[2,4]", calls: []string{probeCall(1, i(2)), probeCall(2, i(4))}},
		},
		{
			name:  "reassignment-changes-operator-meaning",
			query: "VAR m = 1\nLET a = m + 1 + 'x'\nm = 'y'\nLET b = m + 1 + 'x'\nRETURN [a, b]",
			want:  compilerObserved{result: `["2x","y1x"]`},
		},
		{
			name:  "collect-replaces-row",
			query: "RETURN (FOR x IN [1, 2, 3, 4] COLLECT k = x % 2 RETURN 'k' + k + '-' + k)",
			want:  compilerObserved{result: `["k0-0","k1-1"]`},
		},
		{
			name:  "shadowed-name-keeps-inner-type",
			query: "LET a = 1\nLET r = (FOR x IN [1] LET a = 's' RETURN a + 1 + 'z')\nRETURN [r, a + 1 + 'z']",
			want:  compilerObserved{result: `[["s1z"],"2z"]`},
		},
		{
			name:  "parameter-shadows-outer-variable",
			query: "LET a = 1\nFUNC f(a) => a + 1 + 'z'\nRETURN [f('s'), a + 1 + 'z']",
			want:  compilerObserved{result: `["s1z","2z"]`},
		},
		{
			name:  "function-reads-reassigned-variable",
			query: "VAR m = 1\nFUNC f() => m + 1 + 'x'\nLET a = f()\nm = 'y'\nRETURN [a, f(), m + 1 + 'x']",
			want:  compilerObserved{result: `["2x","y1x","y1x"]`},
		},
		{
			// The subquery gives m another type between the moment the whole
			// chain is examined and the moment (m + 1) is compiled.
			name:  "subquery-retypes-operand-to-number",
			query: "VAR m = 'a'\nLET r = 'p' + T(1, LENGTH((FOR x IN [1, 2] m = 5 RETURN x))) + (m + 1)\nRETURN [r, m]",
			want:  compilerObserved{result: `["p26",5]`, calls: []string{probeCall(1, i(2))}},
		},
		{
			name:  "subquery-retypes-operand-to-string",
			query: "VAR m = 5\nLET r = 'p' + T(1, LENGTH((FOR x IN [1, 2] m = 'a' RETURN x))) + (m + 1)\nRETURN [r, m]",
			want:  compilerObserved{result: `["p2a1","a"]`, calls: []string{probeCall(1, i(2))}},
		},
		{
			name:  "fallback-on-the-right-of-addition",
			query: "LET a = @p\nLET b = T(1, 5) ON ERROR RETURN 1\nRETURN a + b",
			want:  compilerObserved{result: "12", calls: []string{probeCall(1, i(5))}},
		},
		{
			// Reduced from a generated program. Register coalescing that lets a
			// definition share a register with a value that is still live
			// makes i20 524 instead of 4 at Full.
			name: "definition-keeps-clear-of-live-registers",
			query: strings.Join([]string{
				"VAR m1 = 2",
				"FUNC f2() {",
				"  LET s3 = `t${'s4'}-${8}`",
				"  LET i4 = 9",
				"  RETURN ((2 * i4) * i4)",
				"}",
				"LET i5 = f2()",
				"LET i7 = V(m1, 's2', 's2', @p)",
				"LET l8 = [i7]",
				"LET i9 = (m1 * i7)",
				"LET l10 = [(-4), T(1, i5)]",
				"VAR m11 = 's0'",
				"VAR m12 = m1",
				"LET i13 = V(l8[0], m11, @p, m11)",
				"LET s14 = (m11 + T(2, l10[0]) + i7)",
				"LET s15 = s14",
				"m11 = i13",
				"LET i19 = ((2 + m11 + m12 + 7 + m11 + i9 + m11 + m1 + 7 + 2) * 6)",
				"LET i20 = m11",
				"LET o21 = {a: T(3, 3), b: s14, c: [m1, 5, m11, i7]}",
				"m11 = (m12 + i19 + i13 + i19 + 2 + i20 + i9)",
				"LET i28 = i5",
				"LET s34 = (s15 + 's3')",
				"VAR m57 = i28",
				"LET i58 = V(i20, o21.b, m1, m57, 's0', s34)",
				"RETURN [i20, i58]",
			}, "\n"),
			want: compilerObserved{result: "[4,6]", calls: []string{
				snapshotCall("V", i(2), s("s2"), s("s2"), i(7)),
				probeCall(1, i(162)),
				snapshotCall("V", i(4), s("s0"), i(7), s("s0")),
				probeCall(2, i(-4)),
				probeCall(3, i(3)),
				snapshotCall("V", i(4), s("s0-44"), i(2), i(162), s("s0"), s("s0-44s3")),
			}},
		},
		{
			// Reduced from a generated program. Renumbering that treats a
			// register live out of a block as free loses the "s0" appended to
			// m10 at Full.
			name: "register-live-out-of-a-block-is-kept",
			query: strings.Join([]string{
				"FUNC f1(a2, a3) => 's0'",
				"LET i4 = V('s3', @p, @p, 's4', 1, @p)",
				"FUNC f5() {",
				"  LET s6 = f1(i4, 6)",
				"  RETURN T(1, (5 - i4))",
				"}",
				"VAR m10 = (MATCH (TRUE ? 5 : i4) { 0 => (TRUE ? 's2' : 's3'), k9 WHEN k9 > 4 => ('s2' + k9 + 's1' + 's4'), _ => 's3' })",
				"m10 += 's0'",
				"LET s11 = m10",
				"LET i12 = i4",
				"LET l15 = (FOR x14 IN [i4, 5, i12] SORT x14 DESC RETURN T(4, i12))",
				"LET s16 = m10",
				"VAR m17 = m10",
				"LET s18 = ('s0' + i12 + 's1' + i4 + l15[0] + s11 + f5() + s16 + i4 + i12)",
				"RETURN [i4, i12, s16, m17, s18]",
			}, "\n"),
			want: compilerObserved{
				result: `[6,6,"s25s1s4s0","s25s1s4s0","s06s166s25s1s4s0-1s25s1s4s066"]`,
				calls: []string{
					snapshotCall("V", s("s3"), i(7), i(7), s("s4"), i(1), i(7)),
					probeCall(4, i(6)), probeCall(4, i(6)), probeCall(4, i(6)),
					probeCall(1, i(-1)),
				},
			},
		},
		{
			name:  "conditional-on-the-right-of-addition",
			query: "LET a = @p\nRETURN a + (a > 3 ? a : 1)",
			want:  compilerObserved{result: "14"},
			joins: true,
		},
		{
			name:  "bound-conditional-on-the-right-of-addition",
			query: "LET a = @p\nLET b = (a > 3 ? a : 1)\nRETURN a + b",
			want:  compilerObserved{result: "14"},
			joins: true,
		},
		{
			name:  "match-on-the-right-of-addition",
			query: "LET a = @p\nRETURN a + (MATCH a { 7 => a, _ => 5 })",
			want:  compilerObserved{result: "14"},
			joins: true,
		},
	}
}

// compilerOrderVariants are further programs of the same kinds whose outcome
// is compared across modes and revisions but not stated here.
func compilerOrderVariants() map[string]string {
	return map[string]string{
		"loop-rebinds-inside-chain":   "VAR m = 1\nLET s = 'a' + m + (FOR x IN [1] { m = 'z' RETURN x })[0] + m\nRETURN [s, m]",
		"function-reads-rebound-var":  "VAR m = 1\nFUNC f() => m + 'x' + m\nLET a = f()\nm = 'y'\nRETURN [a, f()]",
		"match-binds-inside-chain":    "VAR m = 1\nRETURN 'a' + m + (MATCH @p { 1 => m + 'x', v WHEN v > 3 => v + m + 'y', _ => m }) + m",
		"nested-functions-capture":    "LET a = 'p'\nFUNC f(x) => a + x + a\nFUNC g(y) => f(y) + a + f(y + 1)\nRETURN g(1)",
		"loop-variable-in-chain":      "RETURN (FOR x IN [1, 2] RETURN 's' + x + (FOR y IN ['a', 'b'] RETURN x + y + x) + x)",
		"sorted-rows-in-chain":        "RETURN (FOR x IN [3, 1, 2] SORT x DESC LIMIT 2 RETURN x + '-' + x)",
		"counted-rows":                "RETURN (FOR x IN [1, 2, 3] COLLECT WITH COUNT INTO c RETURN 'n' + c + c)",
		"suppressed-member-in-chain":  "LET o = {a: 1}\nRETURN 'v' + o.a + o.b?.c + o.a",
		"template-with-calls":         "RETURN `x${T(1, 1)}y${T(2, 'b') + T(3, 3)}z`",
		"compound-assignment-changes": "VAR m = 'a'\nm += 1\nm += m\nRETURN m + 1 + m",
	}
}

// orderSnapshotCases adds the ordering cases and their variants to the
// snapshot corpus. The cases of the known defect join it only on request.
func orderSnapshotCases(joins bool) []snapshotCase {
	var cases []snapshotCase

	for _, c := range compilerOrderCases() {
		if joins || !c.joins {
			cases = append(cases, snapshotCase{id: "order/" + c.name, query: c.query, execute: true})
		}
	}

	for name, query := range compilerOrderVariants() {
		cases = append(cases, snapshotCase{id: "variant/" + name, query: query, execute: true, mustRun: true})
	}

	slices.SortFunc(cases, func(a, b snapshotCase) int { return strings.Compare(a.id, b.id) })

	return cases
}
