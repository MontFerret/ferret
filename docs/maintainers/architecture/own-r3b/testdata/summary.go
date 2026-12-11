// Read raw Go benchmark output on stdin. Write five-sample medians and ranges.
package main

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type sample struct{ ns, b, a float64 }

func median(v []float64) float64 { slices.Sort(v); return v[len(v)/2] }
func main() {
	rows := map[string][]sample{}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		f := strings.Fields(scanner.Text())
		if len(f) < 2 || !strings.HasPrefix(f[0], "Benchmark") {
			continue
		}
		m := map[string]float64{}
		for i := 2; i+1 < len(f); i += 2 {
			n, err := strconv.ParseFloat(f[i], 64)
			if err != nil {
				panic(err)
			}
			m[f[i+1]] = n
		}
		for _, k := range []string{"ns/op", "B/op", "allocs/op"} {
			if _, ok := m[k]; !ok {
				panic(scanner.Text())
			}
		}
		rows[f[0]] = append(rows[f[0]], sample{m["ns/op"], m["B/op"], m["allocs/op"]})
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}
	if len(rows) != 49 {
		panic(fmt.Sprintf("expected 49 cohorts, found %d", len(rows)))
	}
	var keys []string
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println("benchmark\tns/op\tB/op\tallocs/op\tmin_ns\tmax_ns")
	for _, k := range keys {
		if len(rows[k]) != 5 {
			panic(k)
		}
		var ns, b, a []float64
		for _, r := range rows[k] {
			ns = append(ns, r.ns)
			b = append(b, r.b)
			a = append(a, r.a)
		}
		fmt.Printf("%s\t%g\t%.0f\t%.0f\t%g\t%g\n", k, median(ns), median(b), median(a), ns[0], ns[4])
	}
}
