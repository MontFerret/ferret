package main

import (
	"bufio"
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

// The analyzer owns an independent row inventory. A missing workload cannot
// silently turn into a smaller intersection of successful observations.
func inventory(id string) []string {
	rows := strings.Fields("VM/constant VM/fixed1 VM/fixed128 VM/get1 VM/get128 VM/native8 VM/nested17 Engine/reuse Engine/fresh")
	if id != "B0" {
		rows = append(rows, "Count/scan8", "Count/measured8", "Count/borrow8", "Reverse/host2", "Reverse/native2")
	}
	if id != "B0" && id != "N" {
		rows = append(rows, "Cursor/eagerFirst", "Cursor/never", "Cursor/lazyFirst", "Cursor/lazy8", "Cursor/lazy128", "Destination/success", "Destination/failure")
	}
	return rows
}

func parse(r io.Reader) series {
	all := make(series)
	ids, rows := arms, inventory
	identities := make(map[string]string)
	active := ""
	completed := 0
	round := 0
	s := bufio.NewScanner(r)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "focus":
			if len(fields) != 3 || completed != 0 || active != "" || len(identities) != 0 || len(ids) != len(arms) {
				panic("unexpected focus header")
			}
			row := fields[1]
			ids = focused(row, fields[2])
			rows = func(string) []string { return []string{row} }
		case "binary":
			if len(fields) != 3 || len(fields[2]) != 64 || identities[fields[1]] != "" || !slices.Contains(ids, fields[1]) {
				panic("invalid binary identity " + s.Text())
			}
			identities[fields[1]] = fields[2]
		case "round":
			round = completed/len(ids) + 1
			slot := completed % len(ids)
			if active != "" || round > rounds || len(fields) != 6 || fields[1] != strconv.Itoa(round) || fields[2] != "arm" || fields[3] != strconv.Itoa(slot+1) || order(round, ids)[slot] != fields[4] {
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
			for _, name := range rows(active) {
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
			if !slices.Contains(rows(active), name) || len(all[active][name]) != round-1 {
				panic("unexpected or duplicate sample " + s.Text())
			}
			item := sample{number(fields[2]), number(fields[4]), number(fields[6])}
			all[active][name] = append(all[active][name], item)
		}
	}
	must(s.Err())
	if completed != rounds*len(ids) || len(identities) != len(ids) || identities["X"] != identities["dup"] {
		panic("incomplete rounds or invalid duplicate")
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

func analyze(r io.Reader, w io.Writer) {
	all := parse(r)
	fmt.Fprintln(w, "arm\tworkload\tn\tns_p25\tns_median\tns_p75\tB_median\tallocs_median")
	for _, id := range arms {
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
	fmt.Fprintln(w, "\ncomparison\tworkload\tn\tpct_p25\tpct_median\tpct_p75\tdelta_ns\tdelta_B\tdelta_allocs\tslower")
	for _, ref := range arms[1:] {
		for _, name := range slices.Sorted(maps.Keys(all[ref])) {
			var pct, ns, bytes, alloc []float64
			slower := 0
			for i, v := range all[ref][name] {
				x := all["X"][name][i]
				pct = append(pct, (x.ns/v.ns-1)*100)
				ns = append(ns, x.ns-v.ns)
				bytes = append(bytes, x.bytes-v.bytes)
				alloc = append(alloc, x.alloc-v.alloc)
				if x.ns > v.ns {
					slower++
				}
			}
			lo, med, hi := quantiles(pct)
			_, n, _ := quantiles(ns)
			_, b, _ := quantiles(bytes)
			_, a, _ := quantiles(alloc)
			fmt.Fprintf(w, "X/%s\t%s\t%d\t%.2f\t%.2f\t%.2f\t%.3f\t%.1f\t%.1f\t%d\n", ref, name, len(ns), lo, med, hi, n, b, a, slower)
		}
	}
}
