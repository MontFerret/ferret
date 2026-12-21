package main

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"example.org/ownx2i/internal/corpus"
)

func TestInventories(t *testing.T) {
	s := selectRows([]string{"survey"})
	c := selectRows([]string{"confirm"})
	if len(corpus.Rows) != 20 || len(s.rows["G"]) != 18 || len(s.rows["NG"]) != 15 || len(s.rows["B0"]) != 3 || len(c.rows["C"]) != 41 || len(c.rows["NC"]) != 30 {
		t.Fatal("unexpected coverage", s.rows, c.rows)
	}

	seen := map[string]bool{}
	for _, row := range corpus.Rows {
		if seen[row.Name] || row.Held == slices.Contains(s.rows["G"], "App/"+row.Name) || row.Owned && slices.Contains(c.rows["NC"], "App/"+row.Name) {
			t.Fatal(row)
		}

		seen[row.Name] = true
	}

	for _, rows := range [][]string{c.rows["G"], s.rows["G"], s.rows["NG"], s.rows["B0"], {"App/scan1", "Cursor/lazy128"}} {
		left, right, _ := strings.Cut(selector(rows), "/")
		g, n := regexp.MustCompile(left), regexp.MustCompile(right)
		for _, r := range c.rows["G"] {
			group, name, _ := strings.Cut(r, "/")
			if (g.MatchString("Benchmark"+group) && n.MatchString(name)) != slices.Contains(rows, r) {
				t.Errorf("%v selected incorrectly for %v", r, rows)
			}
		}
	}
}

func TestHeldRowsAndLimits(t *testing.T) {
	for _, args := range []string{
		"screen App/fixed App/heldShort",
		"screen App/heldProjects App/fixed",
		"screen App/scan1 App/scan1",
		"screen App/fixed App/scan1 App/scan10 App/scan100 App/scan1000 App/stress10000 App/borrow1000",
		"survey App/fixed",
		"confirm App/fixed",
		"followup App/scan1 App/lazy1000",
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("accepted", args)
				}
			}()
			selectRows(strings.Fields(args))
		}()
	}

	if len(selectRows([]string{"followup", "App/heldProjects"}).arms) != 3 || len(selectRows([]string{"followup", "App/heldShort"}).arms) != 5 {
		t.Fatal("follow-up control mismatch")
	}
}

func synthetic(s selection) string {
	var b strings.Builder
	fmt.Fprintln(&b, "phase", s.phase, strings.Join(s.subset, " "))
	fmt.Fprintln(&b, "duration", s.duration, "rounds", rounds)
	fmt.Fprintln(&b, "arms", strings.Join(s.arms, " "))
	for _, id := range s.arms {
		fmt.Fprintln(&b, "binary", id, strings.Repeat(map[string]string{"C": "a", "G": "b"}[base(id)], 64))
	}

	for r := 1; r <= rounds; r++ {
		for j, id := range order(r, s.arms) {
			fmt.Fprintln(&b, "round", r, "arm", j+1, id, "t")
			for _, name := range s.rows[id] {
				ns := 100 * r
				if base(id) == "C" && r <= 12 {
					ns = 90 * r
				}

				fmt.Fprintf(&b, "Benchmark%s-2 111 %d ns/op 64 B/op 1 allocs/op\n", name, ns)
			}

			fmt.Fprintln(&b, "PASS")
		}
	}

	fmt.Fprintln(&b, "finished t 1s")

	return b.String()
}

func TestPairedArithmeticAndInvalidLogs(t *testing.T) {
	s := selectRows([]string{"screen", "App/fixed", "Cursor/lazy128"})
	raw := synthetic(s)
	var out bytes.Buffer
	analyze(strings.NewReader(raw), &out, s)
	if !strings.Contains(out.String(), "C/G\tApp/fixed\t16\t-10.000000\t-10.000000\t-5.000000\t-45.000\t0.0\t0.0\t0\t12\t-85.000\t-5.000") {
		t.Fatal(out.String())
	}

	for _, change := range [][2]string{
		{"round 1 arm 1 G", "round 1 arm 1 C"},
		{"BenchmarkApp/fixed-2", "BenchmarkApp/heldProjects-2"},
		{"BenchmarkApp/fixed-2", "ignore"},
		{"aaaaaaaa", "cccccccc"},
		{strings.Repeat("b", 64), strings.Repeat("a", 64)},
		{"finished", "missing"},
		{"30ms", "150ms"},
		{"100 ns/op", "NaN ns/op"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted corruption %v", change)
				}
			}()
			parse(strings.NewReader(strings.Replace(raw, change[0], change[1], 1)), s)
		}()
	}
}
