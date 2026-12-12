// Validate complete fresh-process blocks before calculating paired differences.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type sample struct{ ns, bytes, allocs float64 }
type table map[string][]sample

func number(s string) float64 {
	f, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		panic(s)
	}
	return f
}

func read(path string, rounds int) table {
	file, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	r := bufio.NewScanner(file)
	t := table{}
	block := 0
	for r.Scan() {
		line := r.Text()
		if line == "PASS" {
			for _, samples := range t {
				if len(samples) != block+1 {
					panic("missing row in " + path)
				}
			}
			block++
			continue
		}
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 8 || f[3] != "ns/op" || f[5] != "B/op" || f[7] != "allocs/op" || number(f[1]) < 1 || number(f[2]) == 0 || !strings.HasSuffix(f[0], "-2") {
			panic(line)
		}
		name := strings.TrimSuffix(strings.TrimPrefix(f[0], "Benchmark"), "-2")
		if len(t[name]) != block {
			panic("duplicate or missing row " + line)
		}
		t[name] = append(t[name], sample{number(f[2]), number(f[4]), number(f[6])})
	}
	if r.Err() != nil || block != rounds || len(t) == 0 {
		panic("incomplete " + path)
	}
	for _, row := range t {
		if len(row) != rounds {
			panic(path)
		}
	}
	return t
}

func quantile(values []float64, p float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	j := p * float64(len(sorted)-1)
	k := int(j)
	if k == len(sorted)-1 {
		return sorted[k]
	}
	return sorted[k] + (sorted[k+1]-sorted[k])*(j-float64(k))
}
func median(v []float64) float64 { return quantile(v, .5) }
func main() {
	dir := os.Args[1]
	rounds, err := strconv.Atoi(os.Args[2])
	if err != nil || rounds < 2 {
		panic("rounds")
	}
	modes := os.Args[3:]
	sets := map[string]table{}
	names := map[string]bool{}
	for _, m := range modes {
		t := read(filepath.Join(dir, m+".txt"), rounds)
		sets[m] = t
		for n := range t {
			names[n] = true
		}
	}
	var keys []string
	for n := range names {
		keys = append(keys, n)
	}
	sort.Strings(keys)
	fmt.Printf("# %s · %d rounds per build\n\n", filepath.Base(dir), rounds)
	fmt.Printf("Medians across processes. Quartiles interpolate at (N − 1)p. Rates use reciprocal median latency. Paired change and its quartiles use same-round latency ratios relative to %s. Positive means slower. Rows do not imply matching lifetime guarantees.\n\n", modes[0])
	fmt.Println("| Workload | Build | ns/op | p25–p75 | ops/s | B/op | allocs/op | Paired change | p25–p75 |")
	fmt.Println("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
	for _, key := range keys {
		for _, m := range modes {
			row := sets[m][key]
			if key == "Managed/CachedRecipe" && m != "C" && len(row) == 0 {
				continue
			}
			if len(row) != rounds {
				panic(m + key)
			}
			var ns, b, a, delta []float64
			base := sets[modes[0]][key]
			for i, r := range row {
				ns = append(ns, r.ns)
				b = append(b, r.bytes)
				a = append(a, r.allocs)
				if len(base) > 0 {
					delta = append(delta, 100*(r.ns/base[i].ns-1))
				}
			}
			d := "— | —"
			if m != modes[0] && len(delta) > 0 {
				d = fmt.Sprintf("%+.1f%% | %+.1f%% to %+.1f%%", median(delta), quantile(delta, .25), quantile(delta, .75))
			}
			fmt.Printf("| %s | %s | %.1f | %.1f–%.1f | %.0f | %g | %g | %s |\n", key, m, median(ns), quantile(ns, .25), quantile(ns, .75), 1e9/median(ns), median(b), median(a), d)
		}
	}
}
