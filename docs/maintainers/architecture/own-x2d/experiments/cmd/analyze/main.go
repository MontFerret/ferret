// Command analyze validates the blocked benchmark inventory and reports paired changes.
package main

import (
	"bufio"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type (
	sample     struct{ ns, bytes, allocs float64 }
	block      map[string][]sample
	comparison struct {
		name                             string
		delta, percent, bytes, allocs, p float64
		up, n                            int
	}
)

func number(s string) float64 {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(err)
	}
	return n
}
func require(ok bool, reason string) {
	if !ok {
		panic(reason)
	}
}
func load() map[string]block {
	expected := map[string]int{"B0": 22, "dup": 22, "B1": 22, "B2": 22, "B3": 22, "B1s": 39, "S1": 32, "S2": 32, "B4": 61}
	short := len(os.Args) > 1
	data := map[string]block{}
	input := bufio.NewScanner(os.Stdin)
	round, arm, total := 0, 0, 0
	var id string
	for input.Scan() {
		f := strings.Fields(input.Text())
		if len(f) == 0 {
			continue
		}
		switch {
		case f[0] == "round":
			require(id == "", "missing PASS")
			round, arm, id = int(number(f[1])), int(number(f[3])), f[4]
			require(expected[id] != 0 && round > 0 && round <= 16, "bad arm")
			if data[id] == nil {
				data[id] = block{}
			}
		case strings.HasPrefix(f[0], "Benchmark"):
			require(id != "" && len(f) == 8 && f[3] == "ns/op" && f[5] == "B/op" && f[7] == "allocs/op" && number(f[1]) > 0, input.Text())
			key := strings.TrimSuffix(strings.TrimPrefix(f[0], "Benchmark"), "-2")
			row := data[id][key]
			require(len(row) == round-1, "duplicate or skipped observation: "+key)
			data[id][key] = append(row, sample{number(f[2]), number(f[4]), number(f[6])})
		case f[0] == "PASS":
			require(id != "" && len(data[id]) > 0, "empty arm")
			if !short {
				require(len(data[id]) == expected[id], id+" wrong workload count")
			}
			total++
			id = ""
		}
	}
	if e := input.Err(); e != nil {
		panic(e)
	}
	require(id == "" && round == 16 && arm == len(data) && total == 16*len(data), "incomplete blocks")
	require(short || len(data) == len(expected), "incomplete arms")
	for _, b := range data {
		for k, r := range b {
			require(len(r) == 16, k)
		}
	}
	return data
}
func median(v []float64) float64 {
	slices.Sort(v)
	return (v[7] + v[8]) / 2
}
func summarize(r []sample) sample {
	var ns, bytes, allocs []float64
	for _, v := range r {
		ns = append(ns, v.ns)
		bytes = append(bytes, v.bytes)
		allocs = append(allocs, v.allocs)
	}
	return sample{median(ns), median(bytes), median(allocs)}
}

// Exact upper binomial tail, discarding ties.
func sign(up, n int) float64 {
	sum, choose := 0, 1
	for i := 0; i <= n; i++ {
		if i >= up {
			sum += choose
		}
		choose = choose * (n - i) / (i + 1)
	}
	return math.Ldexp(float64(sum), -n)
}
func compare(name string, x, y []sample) comparison {
	var d, p []float64
	up, n := 0, 0
	for i, v := range x {
		base := y[i].ns
		d = append(d, v.ns-base)
		p = append(p, 100*(v.ns/base-1))
		if v.ns != base {
			n++
		}
		if v.ns > base {
			up++
		}
	}
	a, b := summarize(x), summarize(y)
	return comparison{name, median(d), median(p), a.bytes - b.bytes, a.allocs - b.allocs, sign(up, n), up, n}
}
func main() {
	data := load()
	fmt.Println("build workload ns/op ops/s bytes/op allocs/op")
	for _, id := range slices.Sorted(maps.Keys(data)) {
		for _, key := range slices.Sorted(maps.Keys(data[id])) {
			a := summarize(data[id][key])
			fmt.Printf("%s %s %.3f %.0f %.1f %.1f\n", id, key, a.ns, 1e9/a.ns, a.bytes, a.allocs)
		}
	}
	fmt.Println("pair workload delta_ns delta_pct delta_B delta_alloc up/nonzero p holm review")
	for _, pair := range []string{"dup/B0", "B1/B0", "B2/B1", "B3/B0", "B1s/B3", "B1s/B0", "B4/B1s", "B4/B0", "B4/S2", "S2/S1"} {
		x, y, _ := strings.Cut(pair, "/")
		var rows []comparison
		for key, a := range data[x] {
			if b := data[y][key]; b != nil {
				rows = append(rows, compare(key, a, b))
			}
		}
		slices.SortFunc(rows, func(a, b comparison) int {
			if a.p < b.p {
				return -1
			}
			if a.p > b.p {
				return 1
			}
			return strings.Compare(a.name, b.name)
		})
		holm := 0.
		for i, c := range rows {
			holm = max(holm, min(1, c.p*float64(len(rows)-i)))
			flag := "-"
			if c.percent >= 5 {
				flag = "check"
				if holm < .05 {
					flag = "signal"
				}
			}
			fmt.Printf("%s %s %+.3f %+.2f %+.1f %+.1f %d/%d %.5g %.5g %s\n", pair, c.name, c.delta, c.percent, c.bytes, c.allocs, c.up, c.n, c.p, holm, flag)
		}
	}
}
