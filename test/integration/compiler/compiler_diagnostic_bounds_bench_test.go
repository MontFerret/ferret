package compiler_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/diagnostics"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// The parser diagnostics review measured this open object with a complete
// recovery tail at 8–1,024 properties.
func BenchmarkUnclosedObjectDiagnostic(b *testing.B) {
	c := mustNewCompiler(b)
	for _, size := range []int{8, 64, 256, 1024} {
		var q strings.Builder
		q.WriteString("return {")
		for i := range size {
			fmt.Fprintf(&q, "k%d: 1, ", i)
		}
		q.WriteString("tail: FAIL() on error return 0")

		for _, test := range []struct{ name, end string }{{"open", ""}, {"closed", "}"}} {
			b.Run(fmt.Sprintf("%d/%s", size, test.name), func(b *testing.B) {
				benchmarkCompileDiagnostics(b, c, source.NewAnonymous(q.String()+test.end), test.end == "")
			})
		}
	}
}

// Each malformed program has one small defect at the end of an expression that
// grows with the source. Its repaired counterpart compiles. Optimizing a long
// argument list or operator chain is superlinear in the compiler, so those valid
// controls stay small.
func BenchmarkParserDiagnosticInputSize(b *testing.B) {
	c := mustNewCompiler(b)
	for _, test := range []struct {
		entry                      func(int) string
		name, prefix, open, closed string
		maxValidKiB                int
	}{
		{func(i int) string { return fmt.Sprintf("k%d: 1, ", i) }, "object", "RETURN {", "tail: 1", "tail: 1}", 64},
		{func(int) string { return "1, " }, "array", "RETURN [", "1", "1]", 64},
		{func(int) string { return "1, " }, "call", "RETURN SUM(", "1", "1)", 1},
		{func(int) string { return "{a: [1, {b: 2}]}, " }, "nested", "RETURN [", "{a: [1, {b:", "{a: [1, {b: 2}]}]", 64},
		{func(int) string { return " + 1" }, "operand", "RETURN 1", " +", " + 1", 1},
		{func(i int) string { return fmt.Sprintf("k%d: 1, ", i) }, "unexpected", "RETURN {", "b: 2 3}", "b: 2}", 64},
	} {
		for _, kib := range []int{1, 4, 16, 64} {
			body := sizedSource(test.prefix, test.entry, kib<<10)
			for _, variant := range []struct{ name, end string }{{"open", test.open}, {"valid", test.closed}} {
				if variant.name == "valid" && kib > test.maxValidKiB {
					continue
				}

				b.Run(fmt.Sprintf("%s/%dKiB/%s", test.name, kib, variant.name), func(b *testing.B) {
					benchmarkCompileDiagnostics(b, c, source.NewAnonymous(body+variant.end), variant.name == "open")
				})
			}
		}
	}
}

// A single large token can be the offender, sit inside a failed prediction, or
// be the name that a specialized or semantic diagnostic quotes.
func BenchmarkParserDiagnosticLargeToken(b *testing.B) {
	c := mustNewCompiler(b)
	str := `"` + strings.Repeat("x", 64<<10) + `"`
	name := strings.Repeat("v", 64<<10)
	for _, test := range []struct {
		name, query string
		invalid     bool
	}{
		{"extraneous", "RETURN 1 " + str, true},
		{"prediction", "RETURN {a: " + str + " b: 1}", true},
		{"name", "LET " + name + " =", true},
		{"dialect", "LET doc = {} RETURN doc[~ " + name + "()]", true},
		{"undefined", "RETURN " + name, true},
		{"valid", "RETURN " + str, false},
	} {
		b.Run(test.name, func(b *testing.B) {
			benchmarkCompileDiagnostics(b, c, source.NewAnonymous(test.query), test.invalid)
		})
	}
}

// Independent statements each publish a generic diagnostic, below the
// collector's ten-error limit.
func BenchmarkParserDiagnosticRepeated(b *testing.B) {
	c := mustNewCompiler(b)
	array := sizedSource("[", func(int) string { return "1, " }, 8<<10) + "1]"
	for _, test := range []struct {
		name, statement string
		count           int
	}{
		{"unexpected", "LET a%d = ]\n", 4},
		{"operator", "LET a%d = 1 ** 2\n", 8},
		{"large", "LET a%d = " + array + " ** 2\n", 4},
	} {
		var q strings.Builder
		for i := range test.count {
			fmt.Fprintf(&q, test.statement, i)
		}
		q.WriteString("RETURN 1")
		b.Run(test.name, func(b *testing.B) {
			benchmarkCompileDiagnostics(b, c, source.NewAnonymous(q.String()), true)
		})
	}
}

// Successive editor snapshots of the review's Playground program.
func BenchmarkParserDiagnosticSnapshots(b *testing.B) {
	c := mustNewCompiler(b)
	valid := playgroundObject + "}"
	snapshots := []string{
		valid,
		playgroundObject,
		valid + "}",
		strings.Replace(valid, "'')) on error", "'') on error", 1),
		strings.Replace(valid, ", '$', '')) on error return 0}", ", ", 1),
		strings.Replace(valid, "length(.) > 0", "length(.) >", 1),
		strings.Replace(valid, "title: product[~? css`.product-title`].textContent,", "title: product[~? css`.product-title`].,", 1),
		strings.Replace(valid, "brand: product[~? css`.product-brand`].textContent", "brand: ", 1),
		strings.Replace(valid, "    when length(.) > 0\n", "    when length(\n", 1),
		valid[:strings.Index(valid, "        title")],
	}

	sources := make([]source.Source, len(snapshots))
	for i, snapshot := range snapshots {
		sources[i] = source.NewAnonymous(snapshot)
		if _, err := c.Analyze(sources[i]); (err == nil) != (i == 0) {
			b.Fatalf("snapshot %d: unexpected analysis result %v", i, err)
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		for _, src := range sources {
			c.Analyze(src)
		}
	}
}

func benchmarkCompileDiagnostics(b *testing.B, c *compiler.Compiler, src source.Source, invalid bool) {
	b.Helper()
	_, err := c.Compile(b.Context(), src)
	if (err != nil) != invalid {
		b.Fatalf("unexpected compile result: %v", err)
	}

	count, longest := 0, 0
	var set *diagnostics.DiagnosticSet
	var one *diagnostics.Diagnostic
	switch {
	case errors.As(err, &set):
		for _, d := range set.Errors() {
			count++
			longest = max(longest, len(d.Message))
		}
	case errors.As(err, &one):
		count, longest = 1, len(one.Message)
	case err != nil:
		b.Fatalf("unexpected compiler failure %v", err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.Compile(b.Context(), src); (err != nil) != invalid {
			b.Fatalf("unexpected compile result: %v", err)
		}
	}
	b.ReportMetric(float64(longest), "msg-B")
	b.ReportMetric(float64(count), "diags")
}

func sizedSource(prefix string, entry func(int) string, size int) string {
	var q strings.Builder
	q.WriteString(prefix)
	for i := 0; q.Len() < size; i++ {
		q.WriteString(entry(i))
	}

	return q.String()
}
