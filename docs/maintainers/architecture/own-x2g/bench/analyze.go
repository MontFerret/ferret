// Adapted from OWN.X2f's paired analyzer. Each difference keeps the two
// observations from the same round together until the final aggregation.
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

// The analyzer owns an independent row inventory. A missing workload cannot
// silently turn into a smaller intersection of successful observations.
func inventory(id, row string) []string {
	if row != "all" {
		return []string{row}
	}

	switch id {
	case "N-X", "N-G":
		return strings.Fields("VM/nested17 Count/scan8 Count/borrow8 Reverse/host2")
	case "R":
		return strings.Fields("VM/constant VM/nested17 Engine/reuse Engine/fresh Count/scan8 Count/borrow8 Reverse/host2 Cursor/eagerFirst")
	default:
		return strings.Fields("VM/constant VM/fixed1 VM/fixed128 VM/get1 VM/get128 VM/native8 VM/nested17 Engine/reuse Engine/fresh " +
			"Count/scan8 Count/measured8 Count/borrow8 Reverse/host2 Reverse/native2 " +
			"Cursor/eagerFirst Cursor/never Cursor/lazyFirst Cursor/lazy8 Cursor/lazy128 Destination/success Destination/failure")
	}
}

func parse(r io.Reader) series {
	all := make(series)
	identities := make(map[string]string)

	var ids []string
	var row, duration, active string
	var completed, round int
	var invoked bool

	s := bufio.NewScanner(r)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 {
			continue
		}

		switch fields[0] {
		case "campaign":
			if len(fields) != 5 || ids != nil || fields[4] != strconv.Itoa(rounds) {
				panic("invalid campaign header")
			}

			row, duration = fields[1], fields[3]
			ids = selection(row, fields[2], duration)
		case "binary":
			if len(fields) != 3 || len(fields[2]) != 64 || identities[fields[1]] != "" || !slices.Contains(ids, fields[1]) {
				panic("invalid binary identity " + s.Text())
			}

			_, err := hex.DecodeString(fields[2])
			must(err)
			identities[fields[1]] = fields[2]
		case "round":
			if len(ids) == 0 || len(identities) != len(ids) || identities["G"] != identities["dup"] {
				panic("missing identities or invalid duplicate")
			}

			round = completed/len(ids) + 1
			slot := completed % len(ids)
			if active != "" || round > rounds || len(fields) != 6 || fields[1] != strconv.Itoa(round) || fields[2] != "arm" || fields[3] != strconv.Itoa(slot+1) || order(round, ids)[slot] != fields[4] {
				panic("invalid run order " + s.Text())
			}

			active, invoked = fields[4], false
			if all[active] == nil {
				all[active] = make(map[string][]sample)
			}
		case "exec":
			suffix := "/" + executable("", active) + " " + strings.Join(options(duration, selector(active, row)), " ")
			if active == "" || invoked || !strings.HasSuffix(s.Text(), suffix) {
				panic("unexpected command " + s.Text())
			}

			invoked = true
		case "PASS":
			if active == "" || !invoked {
				panic("unexpected PASS")
			}

			for _, name := range inventory(active, row) {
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

			if active == "" || !invoked || len(fields) != 8 || fields[3] != "ns/op" || fields[5] != "B/op" || fields[7] != "allocs/op" || !strings.HasSuffix(fields[0], "-2") || number(fields[2]) <= 0 {
				panic("invalid sample " + s.Text())
			}

			n, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil || n == 0 {
				panic("invalid iteration count " + s.Text())
			}

			name := strings.TrimSuffix(strings.TrimPrefix(fields[0], "Benchmark"), "-2")
			if !slices.Contains(inventory(active, row), name) || len(all[active][name]) != round-1 {
				panic("unexpected or duplicate sample " + s.Text())
			}

			item := sample{number(fields[2]), number(fields[4]), number(fields[6])}
			all[active][name] = append(all[active][name], item)
		}
	}

	must(s.Err())

	if ids == nil || completed != rounds*len(ids) {
		panic("incomplete rounds")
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
	pairs := [][2]string{{"G", "X"}, {"G", "dup"}, {"R", "X"}, {"G", "R"}, {"X", "N-X"}, {"G", "N-G"}, {"N-G", "N-X"}}
	for _, pair := range pairs {
		id, ref := pair[0], pair[1]
		for _, name := range slices.Sorted(maps.Keys(all[ref])) {
			x, ok := all[id][name]
			if !ok {
				continue
			}

			var pct, ns, bytes, alloc []float64
			slower := 0

			for i, v := range all[ref][name] {
				pct = append(pct, (x[i].ns/v.ns-1)*100)
				ns = append(ns, x[i].ns-v.ns)
				bytes = append(bytes, x[i].bytes-v.bytes)
				alloc = append(alloc, x[i].alloc-v.alloc)

				if x[i].ns > v.ns {
					slower++
				}
			}

			lo, med, hi := quantiles(pct)
			_, n, _ := quantiles(ns)
			_, b, _ := quantiles(bytes)
			_, a, _ := quantiles(alloc)
			fmt.Fprintf(w, "%s/%s\t%s\t%d\t%.2f\t%.2f\t%.2f\t%.3f\t%.1f\t%.1f\t%d\n", id, ref, name, len(ns), lo, med, hi, n, b, a, slower)
		}
	}

	// Premium estimates can cross zero. Report a signed absolute difference
	// with its spread instead of dividing by a noisy or zero premium.
	if all["N-X"] == nil {
		return
	}

	fmt.Fprintln(w, "\npremium_change\tworkload\tn\tdelta_ns_p25\tdelta_ns_median\tdelta_ns_p75\tdelta_B\tdelta_allocs\thigher")

	for _, name := range slices.Sorted(maps.Keys(all["N-X"])) {
		var ns, bytes, alloc []float64
		higher := 0

		for i, nx := range all["N-X"][name] {
			g, ng, x := all["G"][name][i], all["N-G"][name][i], all["X"][name][i]
			d := (g.ns - ng.ns) - (x.ns - nx.ns)
			ns = append(ns, d)
			bytes = append(bytes, (g.bytes-ng.bytes)-(x.bytes-nx.bytes))
			alloc = append(alloc, (g.alloc-ng.alloc)-(x.alloc-nx.alloc))

			if d > 0 {
				higher++
			}
		}

		lo, med, hi := quantiles(ns)
		_, b, _ := quantiles(bytes)
		_, a, _ := quantiles(alloc)
		fmt.Fprintf(w, "(G-NG)-(X-NX)\t%s\t%d\t%.3f\t%.3f\t%.3f\t%.1f\t%.1f\t%d\n", name, len(ns), lo, med, hi, b, a, higher)
	}
}
