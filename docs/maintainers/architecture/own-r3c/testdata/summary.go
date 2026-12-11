// Regenerate paired timing changes, including the unrounded median for even n.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type samples struct {
	ns           []float64
	bytes, alloc int
}

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		panic(s)
	}

	return n
}

func median(v []float64) float64 {
	sorted := slices.Clone(v)
	slices.Sort(sorted)

	if len(v) != 6 {
		panic("need six rounds")
	}

	return (sorted[2] + sorted[3]) / 2
}

func main() {
	groups := map[string]*samples{}
	var mode string
	var round, passes int
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		f := strings.Fields(scan.Text())
		if len(f) == 0 {
			continue
		}

		if f[0] == "round" {
			round = number(f[1])
			mode = f[3]
			continue
		}

		if f[0] == "PASS" {
			passes++
			continue
		}

		if !strings.HasPrefix(f[0], "BenchmarkR3c") {
			continue
		}

		if len(f) != 8 || number(f[1]) < 1 || f[3] != "ns/op" || f[5] != "B/op" || f[7] != "allocs/op" {
			panic(scan.Text())
		}

		key := strings.TrimPrefix(f[0], "BenchmarkR3c") + "/" + mode

		group := groups[key]
		if group == nil {
			group = &samples{bytes: number(f[4]), alloc: number(f[6])}
			groups[key] = group
		}

		if round != len(group.ns)+1 || number(f[4]) != group.bytes || number(f[6]) != group.alloc {
			panic(key + " round or allocation changed")
		}

		ns, err := strconv.ParseFloat(f[2], 64)
		if err != nil || ns <= 0 || math.IsNaN(ns) || math.IsInf(ns, 0) {
			panic(scan.Text())
		}

		group.ns = append(group.ns, ns)
	}

	if scan.Err() != nil || len(groups) != 38 || passes != 18 {
		panic("incomplete data")
	}

	fmt.Println("workload/mode\tmedian ns\tmin ns\tmax ns\tB/op\tallocs/op\tpaired % vs stock\tpaired % vs outcome")
	var keys []string
	for _, w := range []string{"object", "fast", "index", "iteration", "host"} {
		for _, n := range []string{"8", "128"} {
			for _, m := range []string{"stock", "outcome", "candidate"} {
				keys = append(keys, "Ordinary/"+w+"/"+n+"/"+m)
			}
		}
	}

	for _, w := range []string{"ordinary", "optional", "immediate", "captured", "bind-view", "scope", "nested", "lease"} {
		keys = append(keys, "Component/"+w+"/candidate")
	}

	for _, key := range keys {
		g := groups[key]
		if g == nil {
			panic(key)
		}

		fmt.Printf("%s\t%.4f\t%.4f\t%.4f\t%d\t%d", key, median(g.ns), slices.Min(g.ns), slices.Max(g.ns), g.bytes, g.alloc)
		for _, base := range []string{"stock", "outcome"} {
			ref := groups[key[:strings.LastIndex(key, "/")+1]+base]
			if ref == nil || ref == g {
				fmt.Print("\t-")
				continue
			}

			var paired []float64
			for i, x := range g.ns {
				paired = append(paired, 100*(x/ref.ns[i]-1))
			}

			fmt.Printf("\t%+.2f", median(paired))
		}

		fmt.Println()
	}
}
