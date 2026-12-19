package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestQuartileAndWarning(t *testing.T) {
	var values []float64
	for i := range 16 {
		values = append(values, float64(15-i))
	}
	if got := quantiles(values); got != [3]float64{3.5, 7.5, 11.5} {
		t.Fatal(got)
	}
	for i := range values {
		if i < 12 {
			values[i] = 5
		} else {
			values[i] = 0
		}
	}
	if !warn(values) {
		t.Fatal("inclusive warning")
	}
	values[0] = 0
	if warn(values) {
		t.Fatal("only eleven slower")
	}
	for i := range values {
		values[i] = 4.99
	}
	if warn(values) {
		t.Fatal("below threshold")
	}
}
func TestSchedule(t *testing.T) {
	var b strings.Builder
	for i := range rounds {
		for _, a := range order[i%len(order)] {
			fmt.Fprintln(&b, "start", i+1, a, "time")
			for _, r := range rows {
				fmt.Fprintf(&b, "BenchmarkJ/%s-2 100 1234 ns/op 70 B/op 4 allocs/op\n", r)
			}
			fmt.Fprintln(&b, "PASS")
			fmt.Fprintln(&b, "end", i+1, a, "time <nil>")
		}
	}
	if parse(b.String())[key{16, "G", "scan1"}] != (sampleValues{1234, 70, 4}) {
		t.Fatal("parse")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("accepted missing sample")
		}
	}()
	parse(strings.Replace(b.String(), "BenchmarkJ/fixedRaw-2", "missing", 1))
}
