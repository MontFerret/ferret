// Command analyze rejects incomplete campaigns before computing paired effects.
package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

const rounds = 16

var (
	arms     = []string{"B0", "B1s", "B4", "F-S3", "X2e", "dup"}
	ordinary = strings.Fields("Run/constant Run/fixed1 Run/fixed128 Run/get1 Run/get128 Run/native Run/nested Op/scan Op/measured Op/borrowed Op/hostList Op/nativeList")
	private  = strings.Fields("Private/eager Private/unopened Private/lazy Private/reads8 Private/reads128 Private/forward Private/stage Private/rollback")
)

type (
	observation struct{ ns, bytes, allocs float64 }
	series      [rounds]observation
	data        map[string]map[string]*series
)

func label(id string) string {
	switch id {
	case "B1s", "B4":
		return "A-" + id
	case "dup":
		return "X2e-repeat"
	}
	return id
}

func number(s string) float64 {
	n, e := strconv.ParseFloat(s, 64)
	if e != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		panic("bad metric " + s)
	}
	return n
}

func parse(in io.Reader) data {
	out := data{}
	for i, id := range arms {
		m := map[string]*series{}
		for _, name := range ordinary {
			m[name] = new(series)
		}
		if i >= 2 {
			for _, name := range private {
				m[name] = new(series)
			}
		}
		out[id] = m
	}
	s := bufio.NewScanner(in)
	var id string
	seen := make(map[string]bool)
	n, completed := 0, 0
	for s.Scan() {
		line := s.Text()
		switch {
		case strings.HasPrefix(line, "round "):
			var r, k int
			if id != "" {
				panic("incomplete " + id)
			}
			if _, e := fmt.Sscanf(line, "round %d arm %d %s", &r, &k, &id); e != nil || r != completed/len(arms)+1 || k != completed%len(arms)+1 || r > rounds || out[id] == nil {
				panic(line)
			}
			if k == 1 {
				clear(seen)
			}
			if seen[id] {
				panic("duplicate arm " + id)
			}
			seen[id] = true
			n = r - 1
		case strings.HasPrefix(line, "Benchmark"):
			f := strings.Fields(line)
			if len(f) != 8 || f[3] != "ns/op" || f[5] != "B/op" || f[7] != "allocs/op" || number(f[1]) < 1 || !strings.HasSuffix(f[0], "-2") {
				panic(line)
			}
			key := strings.TrimSuffix(strings.TrimPrefix(f[0], "Benchmark"), "-2")
			a := out[id][key]
			if a == nil || a[n].ns != 0 {
				panic("unknown or duplicate " + line)
			}
			a[n] = observation{number(f[2]), number(f[4]), number(f[6])}
		case line == "PASS":
			if id == "" {
				panic("missing arm")
			}
			for name, a := range out[id] {
				if a[n].ns == 0 {
					panic("missing " + id + " " + name)
				}
			}
			id = ""
			completed++
		case strings.HasPrefix(line, "goos: "), strings.HasPrefix(line, "goarch: "), strings.HasPrefix(line, "cpu: "), strings.HasPrefix(line, "pkg: "):
		default:
			panic(line)
		}
	}
	if s.Err() != nil || id != "" || completed != len(arms)*rounds {
		panic("incomplete campaign")
	}
	return out
}

func median(v []float64) float64 {
	a := slices.Clone(v)
	slices.Sort(a)
	n := len(a)
	return (a[(n-1)/2] + a[n/2]) / 2
}
func quartiles(v []float64) (float64, float64) {
	a := slices.Clone(v)
	slices.Sort(a)
	return median(a[:len(a)/2]), median(a[len(a)/2:])
}

func report(out io.Writer, d data) {
	fmt.Fprintln(out, "workload arm n ns/op ns_Q1 ns_Q3 B/op allocs/op")
	names := append(slices.Clone(ordinary), private...)
	for _, name := range names {
		for _, id := range arms {
			a := d[id][name]
			if a == nil {
				continue
			}
			var ns, bytes, allocs []float64
			for _, o := range a {
				ns = append(ns, o.ns)
				bytes = append(bytes, o.bytes)
				allocs = append(allocs, o.allocs)
			}
			q1, q3 := quartiles(ns)
			fmt.Fprintf(out, "%s %s %d %.3f %.3f %.3f %.1f %.1f\n", name, label(id), len(ns), median(ns), q1, q3, median(bytes), median(allocs))
		}
	}
	fmt.Fprintln(out, "workload X2e_vs n median_pct pct_Q1 pct_Q3 slower delta_ns delta_B delta_allocs")
	for _, name := range names {
		for _, id := range arms {
			a := d[id][name]
			if a == nil || id == "X2e" {
				continue
			}
			var ns, bytes, allocs, pct []float64
			slower := 0
			for i, o := range a {
				x := d["X2e"][name][i]
				if x.ns > o.ns {
					slower++
				}
				ns = append(ns, x.ns-o.ns)
				bytes = append(bytes, x.bytes-o.bytes)
				allocs = append(allocs, x.allocs-o.allocs)
				pct = append(pct, 100*(x.ns/o.ns-1))
			}
			q1, q3 := quartiles(pct)
			fmt.Fprintf(out, "%s %s %d %+.2f %+.2f %+.2f %d %+.3f %+.1f %+.1f\n", name, label(id), rounds, median(pct), q1, q3, slower, median(ns), median(bytes), median(allocs))
		}
	}
	fmt.Fprintln(out, "arm marginal_ns_per_row_8_to_128 Q1 Q3")
	for _, id := range arms[2:] {
		var slope []float64
		for i, x := range d[id]["Private/reads128"] {
			slope = append(slope, (x.ns-d[id]["Private/reads8"][i].ns)/120)
		}
		q1, q3 := quartiles(slope)
		fmt.Fprintf(out, "%s %.3f %.3f %.3f\n", label(id), median(slope), q1, q3)
	}
}

func main() { report(os.Stdout, parse(os.Stdin)) }
