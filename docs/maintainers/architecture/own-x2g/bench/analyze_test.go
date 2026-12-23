package main

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPaired(t *testing.T) {
	raw := campaign("all", "with-R")
	var summary bytes.Buffer
	analyze(strings.NewReader(raw), &summary)

	// For i=1..16 the median of 100/i differs from 100/median(i).
	for _, want := range []string{
		"G/X\tVM/constant\t16\t8.01\t11.81\t22.50\t1.000\t0.0\t0.0\t16",
		"G/dup\tCount/scan8\t16\t0.00\t0.00\t0.00\t0.000\t0.0\t0.0\t0",
		"R/X\tVM/constant\t16",
		"G/R\tCursor/eagerFirst\t16",
		"X/N-X\tCount/scan8\t16",
		"G/N-G\tCount/scan8\t16",
		"(G-NG)-(X-NX)\tCount/scan8\t16\t-5.000\t-5.000\t-5.000\t-16.0\t0.0\t0",
	} {
		if !strings.Contains(summary.String(), want) {
			t.Fatalf("missing %q in\n%s", want, summary.String())
		}
	}

	if strings.Count(raw, " ns/op") != 1264 || strings.Count(raw, "round ") != 96 {
		t.Fatal("wrong observation count")
	}

	for key, s := range map[string]string{
		"empty":         "",
		"partial":       strings.TrimSuffix(raw, "PASS\n"),
		"missing":       strings.Replace(raw, "BenchmarkVM/constant-2", "missing", 1),
		"duplicate":     strings.Replace(raw, "BenchmarkVM/fixed1-2", "BenchmarkVM/constant-2", 1),
		"wrong binary":  strings.Replace(raw, "binary dup 0", "binary dup 1", 1),
		"wrong command": strings.Replace(raw, "/x2g-X.test ", "/x2g-G.test ", 1),
		"bad hex":       strings.Replace(raw, "binary X 0", "binary X j", 1),
		"wrong order":   strings.Replace(raw, "round 1 arm 1 X", "round 1 arm 1 R", 1),
		"duration":      strings.Replace(raw, "-test.benchtime=150ms", "-test.benchtime=10ms", 1),
		"bad count":     strings.Replace(raw, "-2 100 ", "-2 0 ", 1),
		"invalid ns":    strings.Replace(raw, " 1 ns/op", " NaN ns/op", 1),
		"failed":        strings.Replace(raw, "PASS", "FAIL", 1),
		"extra":         raw + "PASS\n",
	} {
		t.Run(key, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted invalid campaign")
				}
			}()
			analyze(strings.NewReader(s), io.Discard)
		})
	}
}

func TestPairedPremium(t *testing.T) {
	raw := campaign("Count/scan8", "with-R")
	// X rises by 10 in eight rounds. G rises by 10 in four of those
	// rounds. The paired median remains -5, while subtracting the
	// separate median premiums would give -10.
	var changed strings.Builder
	var round, slot int
	var arm string

	for line := range strings.Lines(raw) {
		if strings.HasPrefix(line, "round ") {
			if _, err := fmt.Sscanf(line, "round %d arm %d %s", &round, &slot, &arm); err != nil {
				t.Fatal(err)
			}
		}

		if arm == "X" && round <= 8 {
			line = strings.Replace(line, " 100 ns/op", " 110 ns/op", 1)
		}

		if arm == "G" && round <= 4 {
			line = strings.Replace(line, " 93 ns/op", " 103 ns/op", 1)
		}

		changed.WriteString(line)
	}

	var summary bytes.Buffer
	analyze(strings.NewReader(changed.String()), &summary)
	if !strings.Contains(summary.String(), "(G-NG)-(X-NX)\tCount/scan8\t16\t-10.000\t-5.000\t-5.000\t-16.0\t0.0\t0") {
		t.Fatal(summary.String())
	}
}

func TestFocusAndOptionalStage(t *testing.T) {
	for _, tc := range []struct {
		row, stage string
		want       []string
	}{
		{"VM/get128", "with-R", []string{"X", "G", "dup"}},
		{"Engine/fresh", "with-R", []string{"X", "G", "R", "dup"}},
		{"Count/scan8", "no-R", []string{"X", "G", "N-X", "N-G", "dup"}},
		{"all", "no-R", []string{"X", "G", "N-X", "N-G", "dup"}},
	} {
		raw := campaign(tc.row, tc.stage)
		all := parse(strings.NewReader(raw))
		if len(all) != len(tc.want) {
			t.Fatal("unexpected arms", all)
		}

		for _, id := range tc.want {
			if len(all[id]) == 0 || (tc.row != "all" && (len(all[id]) != 1 || len(all[id][tc.row]) != rounds)) {
				t.Fatalf("wrong %s selection %v", id, all[id])
			}
		}

		analyze(strings.NewReader(raw), io.Discard)
	}
}

func TestSelectorsAndPreflight(t *testing.T) {
	for _, id := range []string{"R", "N-X", "N-G"} {
		group, leaf, _ := strings.Cut(selector(id, "all"), "/")
		groupRE, leafRE := regexp.MustCompile(group), regexp.MustCompile(leaf)
		want := inventory(id, "all")
		var log bytes.Buffer

		for _, row := range inventory("G", "all") {
			name, child, _ := strings.Cut(row, "/")
			matches := groupRE.MatchString("Benchmark"+name) && leafRE.MatchString(child)
			if matches != slices.Contains(want, row) {
				t.Fatalf("wrong selection for %s %s", id, row)
			}

			if matches {
				fmt.Fprintf(&log, "Benchmark%s\nBenchmark%s-2 2 120 ns/op 8 B/op 1 allocs/op\n", row, row)
			}
		}

		preflight(log.String(), want)
	}
}

func campaign(row, stage string) string {
	var log bytes.Buffer
	ids := selection(row, stage, "150ms")
	fmt.Fprintln(&log, "campaign", row, stage, "150ms", rounds)

	for _, id := range ids {
		fmt.Fprintf(&log, "binary %s %064d\n", id, 0)
	}

	for i := 1; i <= rounds; i++ {
		for j, id := range order(i, ids) {
			fmt.Fprintf(&log, "round %d arm %d %s start\n", i, j+1, id)
			fmt.Fprintln(&log, "exec", "/tmp/"+tree(id), executable("/tmp", id), strings.Join(options("150ms", selector(id, row)), " "))

			for _, name := range inventory(id, row) {
				ns, size := i, 8
				if id == "G" || id == "dup" {
					ns++
				}

				if name == "Count/scan8" {
					switch id {
					case "X", "R":
						ns, size = 100, 64
					case "G", "dup":
						ns, size = 93, 48
					case "N-X":
						ns, size = 45, 0
					case "N-G":
						ns, size = 43, 0
					}
				}

				fmt.Fprintf(&log, "Benchmark%s-2 100 %d ns/op %d B/op 1 allocs/op\n", name, ns, size)
			}

			fmt.Fprintln(&log, "PASS")
		}
	}

	return log.String()
}
