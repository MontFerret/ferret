// Command pairs checks the matched untimed controls, freezes a schedule,
// invokes each binary once per round and reduces complete paired rounds.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func assert(ok bool, detail ...any) {
	if !ok {
		panic(fmt.Sprint(detail...))
	}
}
func read(name string) []byte { b, e := os.ReadFile(name); must(e); return b }
func number(x string) int     { n, e := strconv.Atoi(x); must(e); return n }

const rounds = 16

var arms = []string{"P", "G", "dup=G", "NG"}
var rows = []string{"fixedRaw", "fixed", "native1000", "scan1", "scan100", "scan1000"}
var order = [][]string{
	{"P", "G", "NG", "dup=G"},
	{"dup=G", "NG", "G", "P"},
	{"G", "dup=G", "P", "NG"},
	{"NG", "P", "dup=G", "G"},
}
var options = []string{"-test.run=^$", "-test.bench=^BenchmarkJ$", "-test.benchtime=100ms", "-test.benchmem", "-test.cpu=2", "-test.count=1", "-test.timeout=35s"}

func controls(dir string, w io.Writer) {
	// Match the test's complete output and per-row physical observation across builds.
	records := map[string]string{}
	observed := map[string]bool{}
	var arm, row string
	for _, line := range strings.Split(string(read(filepath.Join(dir, "audit.log"))), "\n") {
		if strings.HasPrefix(line, "audit ") {
			f := strings.Fields(line)
			arm, row = f[1], f[2]
		}
		if _, s, ok := strings.Cut(line, "MATCH "); ok {
			assert(strings.HasPrefix(s, row+" "), "wrong row")
			assert(!observed[arm+"/"+row], "duplicate audit")
			observed[arm+"/"+row] = true
			if old, found := records[row]; found {
				assert(old == s, "unequal audit ", row)
			}
			records[row] = s
		}
	}
	// First basic block of each function in the frozen sources. BeginResult
	// calls Begin, so subtract once before reporting execution-only roots.
	gz, e := gzip.NewReader(bytes.NewReader(read(filepath.Join(dir, "coverage.txt.gz"))))
	must(e)
	defer gz.Close()
	profile := map[string]map[string]int{}
	var active map[string]int
	sc := bufio.NewScanner(gz)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasSuffix(line, ".out") {
			active = map[string]int{}
			profile[line] = active
			continue
		}
		f := strings.Fields(line)
		unit, _, ok := strings.Cut(f[0], ".2,")
		if ok {
			active[strings.TrimPrefix(unit, "github.com/MontFerret/ferret/v2/pkg/")] = number(f[2])
		}
	}
	must(sc.Err())
	for _, id := range []string{"P", "G", "NG"} {
		for i, r := range rows {
			assert(observed[id+"/"+r], "missing audit ", id, r)
			counts := profile[id+"-"+r+".out"]
			get := func(k string) int { v, ok := counts[k]; assert(ok, "missing ", id, r, k); return v }
			calls := get("stdlib/collections/count.go:20")
			expected := []int{0, 0, 1000, 1, 100, 1000}[i]
			assert(calls == expected, "COUNT mismatch ", id, r)
			var runs, closes, conversions, roots, converted, opens int
			wantConversions := 1
			if i == 0 {
				wantConversions = 0
			}
			if id == "P" {
				runs = get("vm/vm.go:73")
				closes = get("vm/result.go:134")
				conversions = get("vm/result.go:53")
			} else {
				runs = get("vm/vm.go:76")
				closes = get("vm/result.go:39")
				conversions = get("vm/result.go:105")
				converted = get("internal/lifetime/boundary.go:116")
				roots = get("internal/lifetime/boundary.go:105") - converted
				opens = get("internal/lifetime/boundary.go:151")
				wantOpens := 0
				if id == "G" && strings.HasPrefix(r, "scan") {
					wantOpens = expected
				}
				assert(roots == 1 && converted == wantConversions && opens == wantOpens, "unexpected roots/scopes ", id, r, roots, converted, opens)
			}
			assert(runs == 1 && closes == 1 && conversions == wantConversions, "terminal mismatch ", id, r)
			fmt.Fprintf(w, "%s %s Run=%d Close=%d conversions=%d COUNT=%d executionRoots=%d conversionRoots=%d helperOpen=%d\n", id, r, runs, closes, conversions, calls, roots, converted, opens)
		}
	}
	for _, r := range rows {
		fmt.Fprintln(w, records[r])
	}
}

func binary(dir, id string) string {
	if id == "dup=G" {
		id = "G"
	}
	return filepath.Join(dir, "bin-"+id, "timed.test")
}
func manifest(dir, evidence string) []byte {
	var w bytes.Buffer
	fmt.Fprintln(&w, "One serial campaign. 16 rounds. All six rows in listed order within each process.")
	fmt.Fprintln(&w, "Flag G/P only with paired median >=5% and >=12 slower pairs for BOTH G invocations. Report duplicate drift.")
	fmt.Fprintln(&w, "Time, bytes and allocations are per query. Quartiles use medians of sorted halves.")
	fmt.Fprintln(&w, "go test -c -trimpath -buildvcs=false -mod=readonly -o timed.test .")
	fmt.Fprintln(&w, strings.Join(options, " "))
	for _, k := range []string{"GOMAXPROCS", "GOGC", "GOMEMLIMIT", "GOFLAGS", "GOWORK", "GOTOOLCHAIN", "CGO_ENABLED", "GOPROXY", "GODEBUG"} {
		fmt.Fprintf(&w, "%s=%s\n", k, os.Getenv(k))
	}
	for _, f := range []string{"host.txt", "build.log", "audit.log", "coverage.txt.gz", "protocol.md"} {
		b := read(filepath.Join(evidence, f))
		fmt.Fprintf(&w, "%x %s\n", sha256.Sum256(b), f)
		if f == "host.txt" {
			w.Write(b)
		}
	}
	for _, f := range []string{"testdata/cost/bench_test.go", "testdata/cost/audit_test.go", "testdata/cost/timed_test.go", "cmd/pairs/main.go", "cmd/pairs/report.go"} {
		fmt.Fprintf(&w, "%x %s\n", sha256.Sum256(read(f)), f)
	}
	controls(evidence, &w)
	for _, id := range arms {
		fmt.Fprintf(&w, "binary %s %x\n", id, sha256.Sum256(read(binary(dir, id))))
	}
	for i := range rounds {
		fmt.Fprintln(&w, "round", i+1, strings.Join(order[i%len(order)], " "))
	}
	return w.Bytes()
}

func sample(dir, evidence string) {
	frozen := read(filepath.Join(evidence, "freeze.txt"))
	assert(bytes.Equal(frozen, manifest(dir, evidence)), "freeze mismatch")
	f, e := os.OpenFile(filepath.Join(evidence, "raw.txt"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	must(e)
	defer f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	fmt.Fprintf(f, "freeze %x\n", sha256.Sum256(frozen))
	for i := range rounds {
		for _, id := range order[i%len(order)] {
			fmt.Fprintln(f, "start", i+1, id, time.Now().UTC().Format(time.RFC3339Nano))
			invocation, stop := context.WithTimeout(ctx, 42*time.Second)
			cmd := exec.CommandContext(invocation, binary(dir, id), options...)
			cmd.Dir = filepath.Dir(cmd.Path)
			cmd.Stdout, cmd.Stderr = f, f
			e = cmd.Run()
			stop()
			fmt.Fprintln(f, "end", i+1, id, time.Now().UTC().Format(time.RFC3339Nano), e)
			must(f.Sync())
			must(e)
		}
	}
}

func main() {
	switch os.Args[1] {
	case "check":
		controls(os.Args[2], os.Stdout)
	case "freeze":
		_, e := os.Stdout.Write(manifest(os.Args[2], os.Args[3]))
		must(e)
	case "sample":
		sample(os.Args[2], os.Args[3])
	case "report":
		report(os.Args[2], os.Args[3])
	default:
		panic("check EVIDENCE | freeze DIR EVIDENCE | sample DIR EVIDENCE | report EVIDENCE OUT")
	}
}
