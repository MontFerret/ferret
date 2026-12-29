package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestPairing(t *testing.T) {
	var b strings.Builder
	for i := range rounds {
		for j, id := range arms {
			fmt.Fprintf(&b, "round %d arm %d %s t\n", i+1, j+1, id)
			names := slicesForTest(j)
			for _, n := range names {
				v := 100
				if i >= 8 {
					v = 400
				}
				if id == "X2e" {
					if i < 8 {
						v = 120
					} else {
						v = 440
					}
				}
				fmt.Fprintf(&b, "Benchmark%s-2 2 %d ns/op 0 B/op 0 allocs/op\n", n, v)
			}
			b.WriteString("PASS\n")
		}
	}
	raw := b.String()
	d := parse(strings.NewReader(raw))
	var out strings.Builder
	report(&out, d)
	if !strings.Contains(out.String(), "Op/scan F-S3 16 +15.00 +10.00 +20.00 16 +30.000") {
		t.Fatal("not paired")
	}
	first := strings.Index(raw, "round 1 arm 2 ")
	next := strings.Index(raw, "round 1 arm 3 ")
	for _, bad := range []string{
		raw[:len(raw)-6],
		strings.Replace(raw, "Op/scan", "Op/measured", 1),
		strings.Replace(raw, "100 ns/op", "NaN ns/op", 1),
		strings.Replace(raw, "arm 2 B1s", "arm 2 B0", 1),
		raw[:first] + "round 1 arm 2 B0 t\nPASS\n" + raw[next:],
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("accepted incomplete or duplicate")
				}
			}()
			parse(strings.NewReader(bad))
		}()
	}
}
func slicesForTest(j int) []string {
	if j < 2 {
		return ordinary
	}
	return append(append([]string{}, ordinary...), private...)
}
