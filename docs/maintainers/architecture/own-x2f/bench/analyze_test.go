package main

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestPaired(t *testing.T) {
	var log, summary bytes.Buffer
	for _, arm := range arms {
		fmt.Fprintf(&log, "binary %s %064d\n", arm, 0)
	}
	for i := 1; i <= rounds; i++ {
		for j, arm := range order(i, arms) {
			fmt.Fprintf(&log, "round %d arm %d %s start\n", i, j+1, arm)
			for _, row := range inventory(arm) {
				ns := i
				if arm == "X" || arm == "dup" {
					ns++
				}
				fmt.Fprintf(&log, "Benchmark%s-2 100 %d ns/op 8 B/op 1 allocs/op\n", row, ns)
			}
			fmt.Fprintln(&log, "PASS")
		}
	}
	raw := log.String()
	analyze(strings.NewReader(raw), &summary)
	// For i=1..16 the median of 100/i differs from 100/median(i).
	if !strings.Contains(summary.String(), "X/F\tVM/constant\t16\t8.01\t11.81\t22.50\t1.000\t0.0\t0.0\t16") {
		t.Fatal("wrong paired result", summary.String())
	}
	for key, s := range map[string]string{
		"partial":      strings.TrimSuffix(raw, "PASS\n"),
		"missing":      strings.Replace(raw, "BenchmarkVM/constant-2", "missing", 1),
		"duplicate":    strings.Replace(raw, "BenchmarkVM/fixed1-2", "BenchmarkVM/constant-2", 1),
		"wrong binary": strings.Replace(raw, "binary dup 0", "binary dup 1", 1),
		"failed":       strings.Replace(raw, "PASS", "FAIL", 1),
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

func TestFocus(t *testing.T) {
	var log, summary bytes.Buffer
	ids := focused("VM/get128", "F")
	fmt.Fprintln(&log, "focus VM/get128 F")
	for _, id := range ids {
		fmt.Fprintf(&log, "binary %s %064d\n", id, 0)
	}
	for i := 1; i <= rounds; i++ {
		for j, id := range order(i, ids) {
			fmt.Fprintf(&log, "round %d arm %d %s start\n", i, j+1, id)
			fmt.Fprintln(&log, "BenchmarkVM/get128-2 100 20 ns/op 32 B/op 0 allocs/op")
			fmt.Fprintln(&log, "PASS")
		}
	}
	analyze(&log, &summary)
	if !strings.Contains(summary.String(), "X/F\tVM/get128\t16\t0.00") || strings.Contains(summary.String(), "X/N") {
		t.Fatal(summary.String())
	}
}
