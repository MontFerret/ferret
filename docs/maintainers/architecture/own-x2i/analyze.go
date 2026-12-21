// Paired analysis adapted from OWN.X2g at 062bbe7f. Preserve all observations,
// bind the expected phase and exact selection, report faster pairs separately
// from ties and include the absolute paired quartiles.
package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

type (
	sample struct{ ns, bytes, alloc float64 }
	series map[string]map[string][]sample
)

func parse(r io.Reader, l selection) series {
	all := make(series)
	identities := make(map[string]string)
	active := ""
	completed, round := 0, 0
	header := 0
	finished := false
	headers := []string{"phase " + strings.Join(append([]string{l.phase}, l.subset...), " "), "duration " + l.duration + " rounds 16", "arms " + strings.Join(l.arms, " ")}
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 {
			continue
		}
		if finished {
			panic("trailing data")
		}
		switch fields[0] {
		case "phase", "duration", "arms":
			if header >= len(headers) || headers[header] != s.Text() {
				panic("header mismatch " + s.Text())
			}
			header++
		case "binary":
			if header != len(headers) || active != "" || completed != 0 || len(fields) != 3 || len(fields[2]) != 64 || identities[fields[1]] != "" || !slices.Contains(l.arms, fields[1]) {
				panic("invalid binary " + s.Text())
			}
			_, err := hex.DecodeString(fields[2])
			must(err)
			identities[fields[1]] = fields[2]
		case "finished":
			if active != "" || completed != rounds*len(l.arms) {
				panic("premature finish")
			}
			finished = true
		case "round":
			round = completed/len(l.arms) + 1
			slot := completed % len(l.arms)
			if len(identities) != len(l.arms) || active != "" || round > rounds || len(fields) != 6 || fields[1] != strconv.Itoa(round) || fields[2] != "arm" || fields[3] != strconv.Itoa(slot+1) || order(round, l.arms)[slot] != fields[4] {
				panic("invalid run order " + s.Text())
			}
			active = fields[4]
			if all[active] == nil {
				all[active] = make(map[string][]sample)
			}
		case "PASS":
			if active == "" {
				panic("unexpected PASS")
			}
			for _, name := range l.rows[active] {
				if len(all[active][name]) != round {
					panic("missing observation " + active + " " + name)
				}
			}
			active = ""
			completed++
		case "FAIL", "panic:":
			panic(s.Text())
		default:
			if !strings.HasPrefix(fields[0], "Benchmark") {
				continue
			}
			if active == "" || len(fields) != 8 || fields[3] != "ns/op" || fields[5] != "B/op" || fields[7] != "allocs/op" || !strings.HasSuffix(fields[0], "-2") || number(fields[1]) < 1 || number(fields[2]) <= 0 {
				panic("invalid sample " + s.Text())
			}
			name := strings.TrimSuffix(strings.TrimPrefix(fields[0], "Benchmark"), "-2")
			if !slices.Contains(l.rows[active], name) || len(all[active][name]) != round-1 {
				panic("unexpected or duplicate sample " + s.Text())
			}
			item := sample{number(fields[2]), number(fields[4]), number(fields[6])}
			all[active][name] = append(all[active][name], item)
		}
	}
	must(s.Err())
	if !finished || completed != rounds*len(l.arms) || len(identities) != len(l.arms) {
		panic("incomplete rounds")
	}

	for i, a := range l.arms {
		for _, b := range l.arms[i+1:] {
			if (identities[a] == identities[b]) != (base(a) == base(b)) {
				panic("executable identities disagree for " + a + " " + b)
			}
		}
	}

	return all
}
func number(s string) float64 {
	n, err := strconv.ParseFloat(s, 64)
	must(err)
	if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		panic("invalid numeric sample")
	}
	return n
}

// Median of all samples and medians of the lower and upper halves for n=16.
func mid(s []float64) float64 {
	i := len(s) / 2
	return (s[i-1] + s[i]) / 2
}

func quantiles(s []float64) (float64, float64, float64) {
	slices.Sort(s)
	half := len(s) / 2
	return mid(s[:half]), mid(s), mid(s[half:])
}

// Include the two scope premiums, control drift and the duplicate comparison.
func analyze(r io.Reader, w io.Writer, l selection) {
	all := parse(r, l)
	pairs := []string{"C/G", "dup=C/G", "dup=C/C"}
	if l.phase == "survey" {
		pairs = []string{"G/NG", "dup=G/NG", "dup=G/G", "G/B0", "dup=G/B0"}
	} else if slices.Contains(l.arms, "NG") {
		pairs = append(pairs, "G/NG", "C/NC", "dup=C/NC", "NC/NG")
	}
	fmt.Fprintln(w, "arm\tworkload\tn\tns_p25\tns_median\tns_p75\tB_median\tallocs_median")
	for _, id := range l.arms {
		for _, name := range slices.Sorted(maps.Keys(all[id])) {
			var ns, bytes, alloc []float64
			for _, v := range all[id][name] {
				ns = append(ns, v.ns)
				bytes = append(bytes, v.bytes)
				alloc = append(alloc, v.alloc)
			}
			lo, med, hi := quantiles(ns)
			_, b, _ := quantiles(bytes)
			_, a, _ := quantiles(alloc)
			fmt.Fprintf(w, "%s\t%s\t%d\t%.3f\t%.3f\t%.3f\t%.1f\t%.1f\n", id, name, len(ns), lo, med, hi, b, a)
		}
	}
	fmt.Fprintln(w, "\ncomparison\tworkload\tn\tpct_p25\tpct_median\tpct_p75\tdelta_ns\tdelta_B\tdelta_allocs\tslower\tfaster\tns_delta_p25\tns_delta_p75")
	for _, pair := range pairs {
		cand, ref, ok := strings.Cut(pair, "/")
		if !ok || all[cand] == nil || all[ref] == nil || cand == ref {
			panic("invalid comparison " + pair)
		}
		for _, name := range slices.Sorted(maps.Keys(all[ref])) {
			if all[cand][name] == nil {
				continue
			}
			var pct, ns, bytes, alloc []float64
			slower, faster := 0, 0
			for i, v := range all[ref][name] {
				x := all[cand][name][i]
				pct = append(pct, (x.ns/v.ns-1)*100)
				ns = append(ns, x.ns-v.ns)
				bytes = append(bytes, x.bytes-v.bytes)
				alloc = append(alloc, x.alloc-v.alloc)
				if x.ns > v.ns {
					slower++
				} else if x.ns < v.ns {
					faster++
				}
			}
			lo, med, hi := quantiles(pct)
			nlo, n, nhi := quantiles(ns)
			_, b, _ := quantiles(bytes)
			_, a, _ := quantiles(alloc)
			fmt.Fprintf(w, "%s\t%s\t%d\t%.6f\t%.6f\t%.6f\t%.3f\t%.1f\t%.1f\t%d\t%d\t%.3f\t%.3f\n", pair, name, len(ns), lo, med, hi, n, b, a, slower, faster, nlo, nhi)
		}
	}
}
