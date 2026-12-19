package matrix

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/harness"
)

// abandoned are debugging sessions that are closed before the query ends.
// Whatever the query opened by then belongs to the abandoned execution and
// must be released when the session is closed.
var abandoned = []scenario{
	{id: "D1", title: "session closed at the first stop", abandon: true, steps: 0, query: `LET a = OPEN("a") LET b = OPEN("b") RETURN [USE(a), USE(b)]`},
	{id: "D2", title: "session closed with one resource open", abandon: true, steps: 1, query: `LET a = OPEN("a") LET b = OPEN("b") RETURN [USE(a), USE(b)]`},
	{id: "D3", title: "session closed with two resources open", abandon: true, steps: 2, query: `LET a = OPEN("a") LET b = OPEN("b") RETURN [USE(a), USE(b)]`},
	{id: "D4", title: "session closed with a resource in a container", abandon: true, steps: 2, query: `LET a = OPEN("a") LET xs = [a] RETURN LENGTH(xs)`},
	{id: "D5", title: "session closed inside a loop over a cursor", abandon: true, steps: 2, query: `RETURN FOR v IN CURSOR("cur", 5) RETURN v`},
	{id: "D6", title: "session closed while a host-owned parameter is in scope", abandon: true, steps: 1, param: true, query: `LET a = OPEN("a") RETURN [USE(a), USE(@res)]`},
}

// TestMatrixDebug runs the scenarios in a debugging session. It is a separate
// report because the debugger compiles without optimization and drives the VM
// through a different entry, so its verdicts are not interchangeable with the
// other two paths.
func TestMatrixDebug(t *testing.T) {
	impl := os.Getenv("OWNX1_IMPL")
	if impl == "" {
		impl = "unlabelled"
	}

	var report strings.Builder

	fmt.Fprintf(&report, "# OWN.X1 cleanup matrix, debugging sessions\n# implementation: %s\n# explicit acquisition-site registration: %v\n", impl, harness.Explicit)
	fmt.Fprintf(&report, "# columns: id | path | verdict | open at run-return/settled/end | peak open | close order | notes | title\n")

	total, clean := 0, 0

	run := func(sc scenario) {
		w := harness.NewWorld()
		out := execute(w, sc, "debug")
		f := judge(w, sc, "debug", out)

		// An abandoned session that produced output was not abandoned: the
		// scenario then tested something other than what it claims.
		if sc.abandon && out.Output != "" {
			f.problem("NOT-ABANDONED")
		}

		total++

		if len(f.problems) == 0 {
			clean++
		}

		fmt.Fprintf(&report, "%-4s| %-6s | %-44s | %d/%d/%d | %d | %s | %s | %s\n",
			sc.id, "debug", f.verdict(),
			out.OpenAtReturn, out.OpenAtSettled, out.OpenAtEnd,
			out.Final.MaxOpen,
			closeOrder(out.Final.CloseOrder),
			strings.Join(f.notes, "; "),
			sc.title)
	}

	for _, sc := range scenarios {
		// Scenarios that drive the engine themselves, or exist only for the
		// low-level VM API, have no debugging counterpart.
		if sc.custom != nil || sc.path == "vm" {
			continue
		}

		run(sc)
	}

	for _, sc := range abandoned {
		run(sc)
	}

	fmt.Fprintf(&report, "# clean: %d of %d\n", clean, total)
	t.Log("\n" + report.String())

	if path := os.Getenv("OWNX1_DEBUG_OUT"); path != "" {
		if err := os.WriteFile(path, []byte(report.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if os.Getenv("OWNX1_STRICT") == "1" && clean != total {
		t.Fatalf("%d of %d scenario runs have findings", total-clean, total)
	}
}
