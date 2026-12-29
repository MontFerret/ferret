// Command regress compares two go test -json runs of the same selection by
// case identity, outcome and failure cause. Equal totals are not accepted
// as evidence: every case must match, and each difference is listed.
//
// Usage: go run ./cmd/regress [-added] REFERENCE.jsonl[.gz] CANDIDATE.jsonl[.gz]
//
// With -added, a case that only the candidate has is listed and accepted if
// it passed. Nothing else is relaxed: every reference case must still match.
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

type (
	event struct{ Action, Package, Test, Output string }
	run   struct {
		outcome map[string]string
		output  map[string]*strings.Builder
		parents map[string]bool
		build   []string
	}
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func open(path string) run {
	f, e := os.Open(path)
	must(e)
	defer f.Close()
	var input io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		z, e := gzip.NewReader(f)
		must(e)
		defer z.Close()
		input = z
	}
	return load(input)
}

func load(input io.Reader) run {
	s := bufio.NewScanner(input)
	s.Buffer(nil, 64<<20)
	r := run{map[string]string{}, map[string]*strings.Builder{}, map[string]bool{}, nil}
	for s.Scan() {
		var v event
		if json.Unmarshal(s.Bytes(), &v) != nil {
			// A compiler failure is reported outside the JSON stream.
			r.build = append(r.build, s.Text())
			continue
		}
		p := strings.TrimPrefix(v.Package, "github.com/MontFerret/ferret/v2/")
		if v.Test == "" {
			if v.Action == "build-fail" {
				r.build = append(r.build, p)
			}
			continue
		}
		key := p + " " + v.Test
		switch v.Action {
		case "run":
			r.outcome[key] = "incomplete"
			// As in X2f's inventory, a leaf has no observed descendants.
			for i := strings.LastIndex(v.Test, "/"); i >= 0; i = strings.LastIndex(v.Test[:i], "/") {
				r.parents[p+" "+v.Test[:i]] = true
			}
		case "pass", "fail", "skip":
			r.outcome[key] = v.Action
		case "output":
			if r.output[key] == nil {
				r.output[key] = new(strings.Builder)
			}
			r.output[key].WriteString(v.Output)
		}
	}
	must(s.Err())
	return r
}

var noise = []*regexp.Regexp{
	regexp.MustCompile(`\(\d+\.\d+s\)`),             // durations
	regexp.MustCompile(`0x[0-9a-f]+`),               // addresses
	regexp.MustCompile(`\S*/(X|G|R|M|MG|B0)/pkg/`),  // export roots
	regexp.MustCompile(`\S*/(X|G|R|M|MG|B0)/test/`), // export roots
	regexp.MustCompile(`goroutine \d+`),
	regexp.MustCompile(`\+0x[0-9a-f]+`),
}

// cause is the failure text with run-specific noise removed.
func (r run) cause(key string) string {
	b := r.output[key]
	if b == nil {
		return ""
	}
	s := b.String()
	for _, re := range noise {
		s = re.ReplaceAllString(s, "~")
	}
	return s
}

func (r run) counts() string {
	var top, leaf [4]int // pass fail skip incomplete
	index := map[string]int{"pass": 0, "fail": 1, "skip": 2, "incomplete": 3}
	for key, outcome := range r.outcome {
		i := index[outcome]
		if !strings.Contains(strings.SplitN(key, " ", 2)[1], "/") {
			top[i]++
		}
		if !r.parents[key] {
			leaf[i]++
		}
	}
	return fmt.Sprintf("top pass/fail/skip/incomplete %d/%d/%d/%d\tleaf %d/%d/%d/%d", top[0], top[1], top[2], top[3], leaf[0], leaf[1], leaf[2], leaf[3])
}

func main() {
	args := os.Args[1:]
	added := len(args) > 0 && args[0] == "-added"
	if added {
		args = args[1:]
	}
	if len(args) != 2 {
		panic("usage: go run ./cmd/regress [-added] REFERENCE CANDIDATE")
	}
	if !compare(os.Stdout, open(args[0]), open(args[1]), added) {
		os.Exit(1)
	}
}

// compare reports whether the two runs agree on every case.
func compare(w io.Writer, ref, cand run, added bool) bool {
	fmt.Fprintf(w, "reference\t%s\n", ref.counts())
	fmt.Fprintf(w, "candidate\t%s\n", cand.counts())
	fmt.Fprintf(w, "build failures\t%d\t%d\n", len(ref.build), len(cand.build))
	differences, same, extra := 0, 0, 0
	keys := map[string]bool{}
	for k := range maps.Keys(ref.outcome) {
		keys[k] = true
	}
	for k := range maps.Keys(cand.outcome) {
		keys[k] = true
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		a, inRef := ref.outcome[k]
		b, inCand := cand.outcome[k]
		switch {
		case !inCand:
			fmt.Fprintf(w, "only-reference\t%s\t%s\n", a, k)
		case !inRef && added && b == "pass":
			fmt.Fprintf(w, "added\tpass\t%s\n", k)
			extra++
			continue
		case !inRef:
			fmt.Fprintf(w, "only-candidate\t%s\t%s\n", b, k)
		case a != b:
			fmt.Fprintf(w, "outcome\t%s -> %s\t%s\n", a, b, k)
		case a == "fail" && !ref.parents[k] && ref.cause(k) != cand.cause(k):
			fmt.Fprintf(w, "cause\tfail\t%s\n--- reference\n%s--- candidate\n%s", k, ref.cause(k), cand.cause(k))
		default:
			same++
			continue
		}
		differences++
	}
	fmt.Fprintf(w, "identical cases\t%d\nadded passing cases\t%d\ndifferences\t%d\n", same, extra, differences)
	return differences == 0 && len(ref.build) == 0 && len(cand.build) == 0
}
