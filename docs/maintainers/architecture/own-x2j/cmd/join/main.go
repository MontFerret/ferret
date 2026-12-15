package main

import (
	"compress/gzip"
	"encoding/csv"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func read(path string) [][]string {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	c := csv.NewReader(f)
	c.Comma = '\t'
	c.FieldsPerRecord = -1
	c.LazyQuotes = true // Historical TSV has literal quotes inside FQL test names.
	rows, err := c.ReadAll()
	must(err)
	return rows
}

func save(path string, rows [][]string) {
	f, err := os.Create(path)
	must(err)
	defer func() { must(f.Close()) }()
	c := csv.NewWriter(f)
	if strings.HasSuffix(path, ".gz") {
		z := gzip.NewWriter(f)
		defer func() { must(z.Close()) }()
		c = csv.NewWriter(z)
	}
	c.Comma = '\t'
	must(c.WriteAll(rows))
}

func status(r run, k string) string {
	if v := r.tests[k]; v != "" {
		return v
	}
	return "absent"
}

func verify(hist string, b, x, m run) [][]string {
	rows := read("seed.tsv")
	want := map[string][]string{}
	for _, r := range read(filepath.Join(hist, "G/inventory.tsv")) {
		if len(r) != 6 || r[3] != "fail" && r[5] != "not reached: failed parent" {
			continue
		}
		for j := 2; j <= 4; j++ {
			if r[j] == "" {
				r[j] = "absent"
			}
		}
		if r[3] == "absent" {
			r[3] = "not-reached"
		}
		if want[r[0]] != nil {
			panic("duplicate inventory key")
		}
		want[r[0]] = r
	}
	if len(want) != 341 || len(rows) != 342 {
		panic("seed count")
	}
	for _, r := range rows[1:] {
		k := r[0]
		if len(r) != 12 || !slices.Equal(r[:6], want[k]) {
			panic("inventory mismatch " + k)
		}
		delete(want, k)
		for j, v := range []run{b, x, m} {
			s := status(v, k)
			if j == 1 && s == "absent" {
				s = "not-reached"
			}
			if s != r[j+2] {
				panic("event mismatch " + k)
			}
		}
	}
	for k, t := range x.tests {
		if t == "fail" && !slices.ContainsFunc(rows, func(row []string) bool { return row[0] == k }) {
			panic("missing failure " + k)
		}
	}
	fmt.Println("341 unique seed keys and first six columns agree with inventory and B0, G and targeted MG terminals")
	return rows
}

func summary(r run) {
	tally := map[string]int{}
	for k, t := range r.tests {
		_, name, _ := strings.Cut(k, " ")
		tally["all "+t]++
		if !strings.Contains(name, "/") {
			tally["top "+t]++
		}
		if !r.parents[k] {
			tally["leaf "+t]++
		}
		if t == "fail" {
			tally["role "+role(r, k)]++
		}
	}
	fmt.Println(r.id, "tests", len(r.tests), "packages", len(r.packages), r.packages, "counts", tally)
}

func main() {
	if len(os.Args) != 3 {
		panic("join <X2i evidence/qualification> <output directory> (from X2j module)")
	}
	hist, out := os.Args[1], os.Args[2]
	must(os.MkdirAll(out, 0755))
	b := load("B0", hist+"/B0.jsonl.gz")
	x := load("historical_G", hist+"/G/X.jsonl.gz")
	m := load("targeted_MG", hist+"/G/M.jsonl.gz")
	g := load("fresh_G", "evidence/baseline/G.jsonl.gz")
	mg := load("full_MG", "evidence/baseline/MG.jsonl.gz")
	seed := verify(hist, b, x, m)
	runs := []run{b, x, m, g, mg}
	pairs := [][2]run{{x, g}, {g, mg}, {m, mg}}
	if _, err := os.Stat("evidence/migration/J.jsonl.gz"); err == nil {
		j := load("J", "evidence/migration/J.jsonl.gz")
		runs = append(runs, j)
		pairs = append(pairs, [2]run{mg, j}, [2]run{g, j})
	} else if !os.IsNotExist(err) {
		panic(err)
	}
	all := map[string]bool{}
	head := []string{"case"}
	failures := [][]string{{"tree", "case", "role", "normalized_output"}}
	for _, v := range runs {
		if v.id != "targeted_MG" && !slices.Equal(slices.Sorted(maps.Keys(v.packages)), slices.Sorted(maps.Keys(b.packages))) {
			panic("selection differs " + v.id)
		}
		summary(v)
		head = append(head, v.id)
		for _, k := range slices.Sorted(maps.Keys(v.tests)) {
			all[k] = true
			if v.tests[k] == "fail" {
				failures = append(failures, []string{v.id, k, role(v, k), v.failures[k]})
			}
		}
	}
	save(out+"/failures.tsv.gz", failures)
	for _, pair := range pairs {
		head = append(head, pair[0].id+"->"+pair[1].id)
	}
	cases := [][]string{head}
	for _, k := range slices.Sorted(maps.Keys(all)) {
		row := []string{k}
		for _, v := range runs {
			row = append(row, status(v, k))
		}
		for _, pair := range pairs {
			row = append(row, delta(pair[0], pair[1], k))
		}
		cases = append(cases, row)
	}
	save(out+"/universe.tsv.gz", cases)
	changes := [][]string{{"comparison", "case", "change", "before", "after", "original_seed"}}
	seeds := map[string]bool{}
	for _, r := range seed[1:] {
		seeds[r[0]] = true
	}
	for _, pair := range pairs {
		a, z := pair[0], pair[1]
		t := map[string]int{}
		for _, k := range slices.Sorted(maps.Keys(all)) {
			if a.tests[k] == "" && z.tests[k] == "" {
				continue
			}
			what := delta(a, z, k)
			t[what]++
			if !strings.HasPrefix(what, "same-") && (a.id != "targeted_MG" || a.tests[k] != "") {
				changes = append(changes, []string{a.id + "->" + z.id, k, what, a.failures[k], z.failures[k], fmt.Sprint(seeds[k])})
			}
		}
		fmt.Println(a.id, "->", z.id, t)
	}
	save(out+"/changes.tsv", changes)
	seed[0] = append(seed[0], "G_role", "full_MG_role", "G_to_MG", "MG_to_J")
	groups := map[string]int{}
	for _, r := range seed[1:] {
		k := r[0]
		if r[3] == "fail" && strings.HasSuffix(r[1], "+leaf") {
			groups[r[5]+" -> "+status(mg, k)]++
		}
	}
	fmt.Println("historical failing leaves by provisional label and full MG outcome", groups)
	for i, r := range seed[1:] {
		k := r[0]
		r[6], r[7], r[8] = status(g, k), status(mg, k), "untested"
		change := "-"
		last := mg
		if len(runs) == 6 {
			last = runs[5]
			r[8] = status(last, k)
			change = delta(mg, last, k)
		}
		r[9], r[10], r[11] = assess(g, mg, last, k)
		seed[i+1] = append(r, role(g, k), role(mg, k), delta(g, mg, k), change)
	}
	save(out+"/cases.tsv", seed)
}

func assess(g, mg, last run, k string) (string, string, string) {
	switch {
	case last.tests[k] == "":
		return "insufficient evidence", "universe.tsv.gz", "missing terminal"
	case last.tests[k] == "skip":
		return "insufficient evidence", "universe.tsv.gz", "skipped"
	case g.tests[k] == "" && last.tests[k] == "pass":
		return "newly reached", "universe.tsv.gz", "preserve explicit child coverage"
	case last.tests[k] == "pass" && mg.tests[k] != "pass":
		return "recovered on J", "changes.tsv", "check author steps"
	case last.tests[k] == "pass" && g.tests[k] == "fail":
		return "recovered on full MG", "changes.tsv", "preserve migrated assertion"
	case role(last, k) == "propagated":
		return "propagated", "failures.tsv.gz", "see failed descendants"
	case role(last, k) == "own-parent":
		return "independent assertion", "failures.tsv.gz", "inspect postcondition"
	default:
		return "unverified cause", "failures.tsv.gz", "resolve individually before cutover"
	}
}
