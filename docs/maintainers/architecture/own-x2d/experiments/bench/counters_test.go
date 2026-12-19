//go:build ownx2d_managed && ownx2d_count

package bench

import (
	"context"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/own"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// TestOwnershipWorkPerExecution counts, on the instrumented candidate build,
// how often ownership code resolved an authority from a context and how often
// it took the ledger lock during one execution of each workload. Ordinary
// dispatch must cost none of either, however many calls the program makes.
func TestOwnershipWorkPerExecution(t *testing.T) {
	measure := func(w Workload, m *meter) own.Counters {
		t.Helper()

		var runner *Runner

		var err error

		if m != nil {
			runner, err = RawVM(w, m.register)
		} else {
			runner, err = RawVM(w)
		}

		if err != nil {
			t.Fatal(err)
		}

		defer runner.Close()

		ctx := context.Background()

		if err := runner.Run(ctx); err != nil {
			t.Fatal(err)
		}

		before := own.ReadCounters()

		if err := runner.Run(ctx); err != nil {
			t.Fatal(err)
		}

		after := own.ReadCounters()

		return own.Counters{
			DirectLookups: after.DirectLookups - before.DirectLookups,
			ValueLookups:  after.ValueLookups - before.ValueLookups,
			Locks:         after.Locks - before.Locks,
		}
	}

	t.Logf("%-34s %8s %8s %6s", "workload (one execution)", "lookups", "walks", "locks")

	// Workloads whose 128 operations are ordinary dispatch or traversal of
	// Ferret-owned collections: no ownership work at all.
	ordinary := map[string]bool{
		"const": true, "short-native-call": true, "short-native-loop": true,
		"native-fixed1-128": true, "native-fixed2-128": true, "native-variadic-128": true,
		"getter-128": true, "capability-index-128": true, "capability-length-128": true,
		"native-iteration-128": true, "native-short-traversals-128": true, "nested-native-11x11": true,
		"count-native-128": true, "reverse-native-128": true,
		"sort-short-traversals-128": true, "collect-short-traversals-128": true,
		"object-literal-traversals-128": true, "loop-result-traversals-128": true,
	}

	for _, w := range Ordinary() {
		c := measure(w, nil)

		t.Logf("%-34s %8d %8d %6d", w.Name, c.DirectLookups, c.ValueLookups, c.Locks)

		if ordinary[w.Name] && c != (own.Counters{}) {
			t.Errorf("%s: ordinary dispatch did ownership work: %+v", w.Name, c)
		}

		// A host traversal or construction that acquires nothing resolves
		// its authority once and never locks.
		if c.Locks != 0 || c.ValueLookups != 0 {
			t.Errorf("%s: an acquisition-free program locked or walked: %+v", w.Name, c)
		}
	}

	for _, every := range []int{0, 1} {
		for _, f := range []struct{ name, query string }{
			{"published-native", `LET xs = (FOR i IN 1..128 RETURN ACQ(@every)) RETURN LENGTH(xs)`},
			{"private-vm-traversal", `LET h = HCUR(@every) LET xs = (FOR i IN 1..128 RETURN (FOR x IN h RETURN x)) RETURN LENGTH(xs)`},
		} {
			name := f.name + "/d=" + strings.Repeat("128", every) + strings.Repeat("0", 1-every)
			c := measure(Workload{Name: name, Query: f.query, Params: map[string]runtime.Value{"every": runtime.NewInt(every)}}, newMeter())

			t.Logf("%-34s %8d %8d %6d", name, c.DirectLookups, c.ValueLookups, c.Locks)
		}
	}
}
