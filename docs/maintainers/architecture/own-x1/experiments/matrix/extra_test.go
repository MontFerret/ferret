package matrix

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x1/experiments/internal/harness"
)

// Lines that start with "#extra " are collected by the runner into the
// results directory.

// TestCloseOrder repeats three queries and reports how many different release
// orders each implementation produces, and how often a parent is released
// before the resource derived from it.
func TestCloseOrder(t *testing.T) {
	const repeats = 200

	cases := []struct {
		id, query string
	}{
		{"parent-and-child", `LET p = OPEN("p") LET c = CHILD(p, "c") RETURN USE(c)`},
		{"three-independent", `LET a = OPEN("a") LET b = OPEN("b") LET c = OPEN("c") RETURN 1`},
		{"five-in-a-loop", `RETURN FOR i IN 1..5 LET r = OPEN(CONCAT("r", i)) RETURN USE(r)`},
	}

	for _, tc := range cases {
		for _, path := range []string{"engine", "vm"} {
			orders := map[string]int{}

			for i := 0; i < repeats; i++ {
				w := harness.NewWorld()
				req := harness.Request{Query: tc.query}

				var out harness.Outcome
				if path == "engine" {
					out = w.RunEngine(req)
				} else {
					out = w.RunVM(req)
				}

				if out.Err != nil {
					t.Fatalf("%s/%s: %v", tc.id, path, out.Err)
				}

				orders[strings.Join(out.Final.CloseOrder, ",")]++
			}

			keys := make([]string, 0, len(orders))
			for key := range orders {
				keys = append(keys, key)
			}

			sort.Slice(keys, func(i, j int) bool { return orders[keys[i]] > orders[keys[j]] })

			parentFirst := 0

			for key, n := range orders {
				if strings.HasPrefix(key, "p,") {
					parentFirst += n
				}
			}

			line := fmt.Sprintf("close-order | %-17s | %-6s | distinct orders in %d runs: %d | most common: %s (%d)",
				tc.id, path, repeats, len(orders), keys[0], orders[keys[0]])

			if tc.id == "parent-and-child" {
				line += fmt.Sprintf(" | parent released first: %d", parentFirst)
			}

			t.Log("#extra " + line)
		}
	}
}

// TestCleanupLatency reports how long after a cancellation the resources of
// the cancelled execution are released.
func TestCleanupLatency(t *testing.T) {
	const (
		repeats = 15
		timeout = 40 * time.Millisecond
	)

	cases := []struct {
		id, query string
	}{
		{"200 resources, native call observes cancellation", `LET xs = (FOR i IN 1..200 LET r = OPEN(CONCAT("r", i)) RETURN USE(r)) LET s = SLEEP(5000) RETURN 1`},
		{"1 resource, native call ignores cancellation for 150ms", `LET r = OPEN("a") LET s = SLEEP_HARD(150) RETURN 1`},
		{"1 resource, cancelled inside a scalar loop", `LET r = OPEN("a") LET xs = (FOR i IN 1..100000000 RETURN i) RETURN 1`},
	}

	for _, tc := range cases {
		var (
			lags   []time.Duration
			leaked int
		)

		for i := 0; i < repeats; i++ {
			w := harness.NewWorld()
			start := time.Now()
			out := w.RunEngine(harness.Request{Query: tc.query, Timeout: timeout})

			if out.Err == nil {
				t.Fatalf("%s: expected cancellation", tc.id)
			}

			leaked += out.OpenAtEnd

			if !out.Final.LastClose.IsZero() {
				lags = append(lags, out.Final.LastClose.Sub(start)-timeout)
			}
		}

		sort.Slice(lags, func(i, j int) bool { return lags[i] < lags[j] })

		if len(lags) == 0 {
			t.Log("#extra cleanup-latency | " + tc.id + " | nothing was released")

			continue
		}

		t.Logf("#extra cleanup-latency | %s | last release after the deadline: median %s, max %s | left open: %d",
			tc.id, lags[len(lags)/2].Round(10*time.Microsecond), lags[len(lags)-1].Round(10*time.Microsecond), leaked)
	}
}
