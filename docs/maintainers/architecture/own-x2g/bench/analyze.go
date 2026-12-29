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
	// A layout names the arms of one campaign and the rows each must report.
	layout struct {
		arms []string
		rows func(string) []string
		same [][2]string // arms that must share one executable identity
	}
)

// linked is the fixture inventory compiled into an arm, as in X2f. A
// missing workload cannot silently become a smaller intersection.
func linked(id string) []string {
	rows := strings.Fields("VM/constant VM/fixed1 VM/fixed128 VM/get1 VM/get128 VM/native8 VM/nested17 Engine/reuse Engine/fresh")
	switch base(id) {
	case "B0":
	case "NX", "NG":
		rows = append(rows, "Count/scan8", "Count/measured8", "Count/borrow8", "Reverse/host2", "Reverse/native2")
	default:
		rows = append(rows, "Count/scan8", "Count/measured8", "Count/borrow8", "Reverse/host2", "Reverse/native2",
			"Cursor/eagerFirst", "Cursor/never", "Cursor/lazyFirst", "Cursor/lazy8", "Cursor/lazy128", "Destination/success", "Destination/failure")
	}
	return rows
}

// inventory is what a campaign times. B0 is limited to the fixed and
// whole-run rows that have a legacy counterpart worth a fresh comparison.
func inventory(id string) []string {
	if base(id) == "B0" {
		return strings.Fields("VM/constant Engine/reuse Engine/fresh")
	}
	return linked(id)
}

// x2f is the pinned X2f campaign shape, kept so its committed samples can be
// replayed through this analyzer.
func x2f() layout {
	return layout{
		arms: []string{"X", "F", "N", "B0", "dup"},
		rows: func(id string) []string {
			rows := strings.Fields("VM/constant VM/fixed1 VM/fixed128 VM/get1 VM/get128 VM/native8 VM/nested17 Engine/reuse Engine/fresh")
			if id != "B0" {
				rows = append(rows, "Count/scan8", "Count/measured8", "Count/borrow8", "Reverse/host2", "Reverse/native2")
			}
			if id != "B0" && id != "N" {
				rows = append(rows, "Cursor/eagerFirst", "Cursor/never", "Cursor/lazyFirst", "Cursor/lazy8", "Cursor/lazy128", "Destination/success", "Destination/failure")
			}
			return rows
		},
		same: [][2]string{{"X", "dup"}},
	}
}

func parse(r io.Reader, l layout) (series, layout) {
	all := make(series)
	identities := make(map[string]string)
	active, focus := "", ""
	completed, round := 0, 0
	declared := false
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	started := func() bool { return completed != 0 || active != "" || len(identities) != 0 }
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "focus":
			if started() || focus != "" || len(fields) < 2 {
				panic("unexpected focus header")
			}
			focus = fields[1]
			if len(fields) == 3 { // X2f form: focus ROW REF
				l.arms = []string{"X", fields[2], "dup"}
			}
			row := focus
			l.rows = func(string) []string { return []string{row} }
		case "arms":
			if started() || declared || len(fields) < 3 {
				panic("unexpected arms header")
			}
			declared = true
			l.arms, l.same = fields[1:], nil
			if focus == "" {
				l.rows = inventory
			}
			for _, id := range l.arms {
				if of, ok := strings.CutPrefix(id, "dup="); ok {
					l.same = append(l.same, [2]string{of, id})
				}
				if focus != "" && !slices.Contains(inventory(id), focus) {
					panic("focused workload missing from " + id)
				}
			}
		case "binary":
			if len(fields) != 3 || len(fields[2]) != 64 || identities[fields[1]] != "" || !slices.Contains(l.arms, fields[1]) {
				panic("invalid binary identity " + s.Text())
			}
			identities[fields[1]] = fields[2]
		case "round":
			round = completed/len(l.arms) + 1
			slot := completed % len(l.arms)
			if active != "" || round > rounds || len(fields) != 6 || fields[1] != strconv.Itoa(round) || fields[2] != "arm" || fields[3] != strconv.Itoa(slot+1) || order(round, l.arms)[slot] != fields[4] {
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
			for _, name := range l.rows(active) {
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
			if !slices.Contains(l.rows(active), name) || len(all[active][name]) != round-1 {
				panic("unexpected or duplicate sample " + s.Text())
			}
			item := sample{number(fields[2]), number(fields[4]), number(fields[6])}
			all[active][name] = append(all[active][name], item)
		}
	}
	must(s.Err())
	if completed != rounds*len(l.arms) || len(identities) != len(l.arms) {
		panic("incomplete rounds")
	}
	for _, pair := range l.same {
		if identities[pair[0]] == "" || identities[pair[0]] != identities[pair[1]] {
			panic("invalid duplicate " + pair[1])
		}
	}
	// Distinct arms must be distinct executables, or a comparison is vacuous.
	for i, a := range l.arms {
		for _, b := range l.arms[i+1:] {
			if identities[a] == identities[b] && !slices.Contains(l.same, [2]string{a, b}) {
				panic("arms " + a + " and " + b + " share one executable")
			}
		}
	}
	return all, l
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

// analyze prints arm summaries and then each requested CANDIDATE/REFERENCE
// comparison, paired within rounds before any median is taken. With no
// pairs it compares the first arm with every other, as X2f did.
func analyze(r io.Reader, w io.Writer, pairs []string) {
	summarize(r, w, pairs, layout{rows: inventory})
}

func summarize(r io.Reader, w io.Writer, pairs []string, l layout) {
	all, l := parse(r, l)
	if len(pairs) == 0 {
		for _, ref := range l.arms[1:] {
			pairs = append(pairs, l.arms[0]+"/"+ref)
		}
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
	fmt.Fprintln(w, "\ncomparison\tworkload\tn\tpct_p25\tpct_median\tpct_p75\tdelta_ns\tdelta_B\tdelta_allocs\tslower")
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
			slower := 0
			for i, v := range all[ref][name] {
				x := all[cand][name][i]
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
			fmt.Fprintf(w, "%s\t%s\t%d\t%.2f\t%.2f\t%.2f\t%.3f\t%.1f\t%.1f\t%d\n", pair, name, len(ns), lo, med, hi, n, b, a, slower)
		}
	}
}
