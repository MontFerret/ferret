package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type key struct {
	round    int
	arm, row string
}
type sampleValues [3]float64

var metrics = []string{"ns", "bytes", "allocs"}

func quantiles(series []float64) [3]float64 {
	assert(len(series) == rounds, "expected sixteen pairs")
	v := slices.Clone(series)
	slices.Sort(v)
	return [3]float64{(v[3] + v[4]) / 2, (v[7] + v[8]) / 2, (v[11] + v[12]) / 2}
}
func positive(series []float64) int {
	n := 0
	for _, x := range series {
		if x > 0 {
			n++
		}
	}
	return n
}
func warn(p []float64) bool { return quantiles(p)[1] >= 5 && positive(p) >= 12 }
func parse(raw string) map[key]sampleValues {
	data := map[key]sampleValues{}
	var arm string
	var n, pos, next int
	var passed bool
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "start":
			assert(arm == "" && len(f) == 4, "start record ", line)
			n = number(f[1])
			arm = f[2]
			assert(n == pos/len(arms)+1 && arm == order[(n-1)%len(order)][pos%len(arms)], "schedule mismatch ", line)
			pos++
			next = 0
			passed = false
		case "PASS":
			passed = true
		case "end":
			assert(len(f) == 5 && number(f[1]) == n && f[2] == arm && f[4] == "<nil>" && next == len(rows) && passed, "incomplete ", line)
			arm = ""
		default:
			if !strings.HasPrefix(f[0], "BenchmarkJ/") {
				continue
			}
			assert(arm != "" && len(f) == 8 && f[3] == "ns/op" && f[5] == "B/op" && f[7] == "allocs/op" && number(f[1]) > 0, "unexpected sample ", line)
			name := strings.TrimSuffix(strings.TrimPrefix(f[0], "BenchmarkJ/"), "-2")
			assert(next < len(rows) && name == rows[next], "row order ", line)
			next++
			k := key{n, arm, name}
			_, exists := data[k]
			assert(!exists, "duplicate ", line)
			var s sampleValues
			for j := range s {
				x, e := strconv.ParseFloat(f[2+2*j], 64)
				must(e)
				assert(x >= 0, "negative metric")
				s[j] = x
			}
			assert(s[0] > 0, "nonpositive time")
			data[k] = s
		}
	}
	assert(arm == "" && pos == rounds*len(arms) && len(data) == rounds*len(arms)*len(rows), "partial campaign")
	return data
}

func report(dir, out string) {
	raw := string(read(filepath.Join(dir, "raw.txt")))
	digest := sha256.Sum256(read(filepath.Join(dir, "freeze.txt")))
	assert(strings.HasPrefix(raw, fmt.Sprintf("freeze %x\n", digest)), "raw header")
	data := parse(raw)
	var values, paired, summary bytes.Buffer
	fmt.Fprintln(&values, "row\tarm\tunit\tq1\tmedian\tq3")
	fmt.Fprintln(&paired, "row\tcomparison\tunit\tq1\tmedian\tq3\thigher\tequal\tlower")
	fmt.Fprintln(&summary, "row\tG/P_pct\tG/P_slower\tdup/P_pct\tdup/P_slower\twarning\tdup/G_pct\tG/NG_pct\tG/P_ns\tG/P_bytes\tG/P_allocs\tG/NG_ns\tG/NG_bytes\tG/NG_allocs")
	for _, row := range rows {
		get := func(arm string, j int) []float64 {
			s := make([]float64, rounds)
			for i := range s {
				s[i] = data[key{i + 1, arm, row}][j]
			}
			return s
		}
		for _, arm := range arms {
			for j, metric := range metrics {
				q := quantiles(get(arm, j))
				fmt.Fprintf(&values, "%s\t%s\t%s\t%.3f\t%.3f\t%.3f\n", row, arm, metric, q[0], q[1], q[2])
			}
		}
		result := map[string][]float64{}
		for _, pair := range [][2]string{{"G", "P"}, {"dup=G", "P"}, {"G", "NG"}, {"dup=G", "NG"}, {"dup=G", "G"}} {
			label := pair[0] + "/" + pair[1]
			for j, metric := range []string{"ns", "bytes", "allocs", "time_pct"} {
				k := j % 3
				a, b := get(pair[0], k), get(pair[1], k)
				lt, gt := 0, 0
				for i := range a {
					a[i] -= b[i]
					if j == 3 {
						a[i] = 100 * a[i] / b[i]
					}
					if a[i] > 0 {
						gt++
					} else if a[i] < 0 {
						lt++
					}
				}
				q := quantiles(a)
				fmt.Fprintf(&paired, "%s\t%s\t%s\t%.4f\t%.4f\t%.4f\t%d\t%d\t%d\n", row, label, metric, q[0], q[1], q[2], gt, rounds-lt-gt, lt)
				result[label+"_"+metric] = a
			}
		}
		g, d := result["G/P_time_pct"], result["dup=G/P_time_pct"]
		med := func(k string) float64 { return quantiles(result[k])[1] }
		fmt.Fprintf(&summary, "%s\t%.3f\t%d\t%.3f\t%d\t%t\t%.3f\t%.3f", row, quantiles(g)[1], positive(g), quantiles(d)[1], positive(d), warn(g) && warn(d), med("dup=G/G_time_pct"), med("G/NG_time_pct"))
		for _, prefix := range []string{"G/P_", "G/NG_"} {
			for _, m := range metrics {
				fmt.Fprintf(&summary, "\t%.3f", med(prefix+m))
			}
		}
		fmt.Fprintln(&summary)
	}
	must(os.MkdirAll(out, 0755))
	for k, b := range map[string]*bytes.Buffer{"absolute": &values, "paired": &paired, "summary": &summary} {
		must(os.WriteFile(filepath.Join(out, k+".tsv"), b.Bytes(), 0644))
	}
	fmt.Print(summary.String())
}
