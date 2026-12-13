// Command x2d rebuilds the OWN.X2d experimental builds from the committed
// patches and reruns the evidence. It never touches the repository's
// production sources: every build is a disposable tree exported from the
// pinned baseline revision.
//
// Run it from the experiments directory:
//
//	go run ./cmd/x2d all
//	go run ./cmd/x2d tree | test | regress | bench | summarize | api | counters | retain | profile
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	baseline = "e11ab2346763e0e873b0bea35af2b45122571aee" // reconstruction baseline
	oracle   = "e48730424a7c1466c81b4fb34c826180b9c65be3" // alpha.64, the released API

	module = "github.com/MontFerret/ferret/v2"
)

type build struct {
	name     string
	patch    string // cumulative patch against the baseline; empty for B0
	managed  bool   // has pkg/own and the SDK helpers
	stripped bool   // legacy tracker removed: white-box tracker tests excluded
}

var builds = []build{
	{name: "b0"},
	{name: "b1", patch: "b1.patch", managed: true},
	{name: "b2", patch: "b2.patch", managed: true},
	{name: "b3", patch: "b3.patch", stripped: true},
	{name: "b4", patch: "b4.patch", managed: true, stripped: true},
}

// config is one measured configuration: a build and a scope representation.
type config struct {
	name  string
	build string
	scope string // OWNX2D_SCOPE; empty selects the candidate (S3)
	set   string // benchmark filter
}

const (
	allBenchmarks = "."
	// go test splits a filter at each slash and matches one level with each
	// part, so the alternatives of one level stay inside one part.
	scopeBenchmarks = `^Benchmark(VM|Acq)$/^(short-host|host-|nested-|count-|to-array|reverse-|native-short|native-iteration|sort-|collect-|object-literal|loop-result|published-|private-|destination-)`
)

var configs = []config{
	{name: "b0", build: "b0", set: allBenchmarks},
	{name: "b0x", build: "b0", set: allBenchmarks}, // the same binary again: the noise floor
	{name: "b1", build: "b1", set: allBenchmarks},
	{name: "b2", build: "b2", set: allBenchmarks},
	{name: "b3", build: "b3", set: allBenchmarks},
	{name: "b4", build: "b4", set: allBenchmarks},
	{name: "b2-s0", build: "b2", scope: "s0", set: scopeBenchmarks},
	{name: "b2-s1", build: "b2", scope: "s1", set: scopeBenchmarks},
	{name: "b2-s2", build: "b2", scope: "s2", set: scopeBenchmarks},
	{name: "b4-s0", build: "b4", scope: "s0", set: scopeBenchmarks},
	{name: "b4-s1", build: "b4", scope: "s1", set: scopeBenchmarks},
	{name: "b4-s2", build: "b4", scope: "s2", set: scopeBenchmarks},
}

var comparisons = [][2]string{
	{"b0", "b0x"}, {"b0", "b1"}, {"b1", "b2"}, {"b0", "b3"}, {"b3", "b4"}, {"b0", "b4"}, {"b2", "b4"},
	{"b2", "b2-s0"}, {"b2", "b2-s1"}, {"b2", "b2-s2"},
	{"b4", "b4-s0"}, {"b4", "b4-s1"}, {"b4", "b4-s2"},
}

type env struct {
	exp, repo, work, evidence string
	rounds                    int
	benchtime                 string
	cpu                       string
}

func main() {
	e := env{}

	flag.StringVar(&e.work, "work", filepath.Join(os.TempDir(), "ownx2d"), "directory for disposable trees and binaries")
	flag.IntVar(&e.rounds, "rounds", 16, "interleaved benchmark rounds")
	flag.StringVar(&e.benchtime, "benchtime", "150ms", "benchmark time per sample")
	flag.StringVar(&e.cpu, "cpu", "2", "GOMAXPROCS for the program benchmarks")
	flag.Parse()

	if err := e.run(flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "x2d:", err)
		os.Exit(1)
	}
}

func (e *env) run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: x2d [flags] all|tree|test|regress|bench|summarize|api|counters|retain|profile")
	}

	exp, err := os.Getwd()
	if err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(exp, "patches", "b4.patch")); err != nil {
		return errors.New("run from the experiments directory")
	}

	top, err := output(exp, nil, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}

	e.exp, e.repo, e.evidence = exp, strings.TrimSpace(top), filepath.Join(exp, "evidence")

	steps := map[string]func() error{
		"tree": e.trees, "test": e.test, "regress": e.regress, "bench": e.bench, "summarize": e.summarize,
		"api": e.api, "counters": e.counters, "retain": e.retain, "profile": e.profile,
	}

	if args[0] == "all" {
		args = []string{"tree", "api", "test", "retain", "counters", "regress", "bench", "summarize", "profile"}
	}

	for _, name := range args {
		step, ok := steps[name]
		if !ok {
			return fmt.Errorf("unknown command %q", name)
		}

		fmt.Fprintln(os.Stderr, "==", name)

		if err := step(); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	return nil
}

func (e *env) tree(name string) string    { return filepath.Join(e.work, "trees", name) }
func (e *env) modfile(name string) string { return filepath.Join(e.work, "mods", name+".mod") }

func (b build) tags(extra ...string) string {
	var tags []string

	if b.managed {
		tags = append(tags, "ownx2d_managed")
	}

	if b.stripped {
		tags = append(tags, "ownx2d_stripped")
	}

	return strings.Join(append(tags, extra...), ",")
}

func goEnv(extra ...string) []string {
	return append([]string{"GOWORK=off", "GOFLAGS=-mod=mod"}, extra...)
}

// trees exports the baseline once per build, applies the build's cumulative
// patch, installs the protocol package, and writes the build's modfile.
func (e *env) trees() error {
	if err := os.MkdirAll(filepath.Join(e.work, "mods"), 0o755); err != nil {
		return err
	}

	var report strings.Builder

	export := func(rev, dir string) error {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}

		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}

		archive := exec.Command("git", "-C", e.repo, "archive", rev)
		untar := exec.Command("tar", "-x", "-C", dir)

		pipe, err := archive.StdoutPipe()
		if err != nil {
			return err
		}

		untar.Stdin = pipe

		if err := untar.Start(); err != nil {
			return err
		}

		if err := archive.Run(); err != nil {
			return fmt.Errorf("git archive %s: %w", rev, err)
		}

		return untar.Wait()
	}

	if err := export(oracle, e.tree("alpha64")); err != nil {
		return err
	}

	gomod, err := os.ReadFile(filepath.Join(e.exp, "go.mod"))
	if err != nil {
		return err
	}

	gosum, err := os.ReadFile(filepath.Join(e.exp, "go.sum"))
	if err != nil {
		return err
	}

	for _, b := range builds {
		dir := e.tree(b.name)

		if err := export(baseline, dir); err != nil {
			return err
		}

		if b.patch != "" {
			patch := filepath.Join(e.exp, "patches", b.patch)

			if out, err := output(dir, nil, "git", "apply", "--whitespace=nowarn", patch); err != nil {
				return fmt.Errorf("apply %s: %w\n%s", b.patch, err, out)
			}
		}

		if b.managed {
			if err := installProtocol(filepath.Join(e.exp, "own"), filepath.Join(dir, "pkg", "own")); err != nil {
				return err
			}
		}

		mod := fmt.Sprintf("%s\nreplace %s => %s\n", gomod, module, dir)

		if err := os.WriteFile(e.modfile(b.name), []byte(mod), 0o644); err != nil {
			return err
		}

		if err := os.WriteFile(strings.TrimSuffix(e.modfile(b.name), ".mod")+".sum", gosum, 0o644); err != nil {
			return err
		}

		if out, err := output(dir, goEnv(), "go", "build", "./..."); err != nil {
			return fmt.Errorf("build %s: %w\n%s", b.name, err, out)
		}

		sum, files, err := hashTree(dir)
		if err != nil {
			return err
		}

		fmt.Fprintf(&report, "%s  %s  files=%d  patch=%s\n", b.name, sum, files, orDash(b.patch))
	}

	header := fmt.Sprintf("baseline %s\noracle   %s\n\n", baseline, oracle)

	return e.write("trees.txt", header+report.String())
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}

	return s
}

func installProtocol(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}

		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			return err
		}
	}

	return nil
}

func hashTree(dir string) (string, int, error) {
	var paths []string

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			paths = append(paths, path)
		}

		return err
	})
	if err != nil {
		return "", 0, err
	}

	sort.Strings(paths)

	total := sha256.New()

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", 0, err
		}

		rel, _ := filepath.Rel(dir, path)
		fmt.Fprintf(total, "%s %x\n", rel, sha256.Sum256(data))
	}

	return fmt.Sprintf("%x", total.Sum(nil)), len(paths), nil
}

// test runs the protocol tests and, on every managed build, the VM-level
// qualification scenarios under the race detector. Control builds are
// expected to fail some scenarios; the output is evidence either way.
func (e *env) test() error {
	out, err := output(e.exp, goEnv(), "go", "test", "-race", "-count=1", "-v", "./own")
	if werr := e.write("own-tests.txt", verdict(out, err)); werr != nil {
		return werr
	}

	if err != nil {
		return fmt.Errorf("protocol tests failed: %w", err)
	}

	for _, b := range builds {
		if !b.managed {
			continue
		}

		out, err := output(e.exp, goEnv(), "go", "test", "-race", "-count=1", "-v",
			"-modfile="+e.modfile(b.name), "-tags", b.tags(), "./qual")

		if werr := e.write("qual-"+b.name+".txt", verdict(compactVerbose(out), err)); werr != nil {
			return werr
		}

		if b.name == "b4" && err != nil {
			return fmt.Errorf("qualification failed on the candidate build: %w", err)
		}
	}

	// The same scenarios on the candidate in every scope representation. The
	// default run above is s3. The scenarios must pass in s2, s1 and s0, and
	// "off" is the negative control: without scopes they must fail.
	candidate := builds[len(builds)-1]

	for _, mode := range []string{"s2", "s1", "s0", "off"} {
		out, err := output(e.exp, append(goEnv(), "OWNX2D_SCOPE="+mode), "go", "test", "-race", "-count=1", "-v",
			"-modfile="+e.modfile(candidate.name), "-tags", candidate.tags(), "./qual")

		if werr := e.write("qual-"+candidate.name+"-"+mode+".txt", verdict(compactVerbose(out), err)); werr != nil {
			return werr
		}

		switch {
		case mode == "off" && err == nil:
			return errors.New("negative control: the scenarios passed with scopes switched off")
		case mode != "off" && err != nil:
			return fmt.Errorf("qualification failed on the candidate build in mode %s: %w", mode, err)
		}
	}

	return e.summarizeTests()
}

// summarizeTests counts the top-level results of every test evidence file.
func (e *env) summarizeTests() error {
	files, err := filepath.Glob(filepath.Join(e.exp, "evidence", "qual-*.txt"))
	if err != nil {
		return err
	}

	sort.Strings(files)
	files = append([]string{filepath.Join(e.exp, "evidence", "own-tests.txt")}, files...)

	var summary strings.Builder

	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}

		var passed, failed []string

		for _, line := range strings.Split(string(data), "\n") {
			switch {
			case strings.HasPrefix(line, "--- PASS: "):
				passed = append(passed, strings.Fields(line)[2])
			case strings.HasPrefix(line, "--- FAIL: "):
				failed = append(failed, strings.Fields(line)[2])
			}
		}

		fmt.Fprintf(&summary, "%s: top-level tests passed=%d failed=%d\n", filepath.Base(file), len(passed), len(failed))

		for _, name := range failed {
			fmt.Fprintf(&summary, "    FAIL %s\n", name)
		}
	}

	return e.write("tests-summary.txt", summary.String())
}

func verdict(out string, err error) string {
	if err != nil {
		return out + "\nexit: " + err.Error() + "\n"
	}

	return out + "\nexit: 0\n"
}

// compactVerbose drops the RUN/PAUSE/CONT chatter of go test -v and keeps
// results and messages.
func compactVerbose(out string) string {
	var kept []string

	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "=== ") {
			continue
		}

		kept = append(kept, line)
	}

	return strings.Join(kept, "\n")
}

var failLine = regexp.MustCompile(`^(--- FAIL: \S+|FAIL\s+\S+|ok\s+\S+)`)

// regress runs the baseline's own test suite, unchanged, on every build.
func (e *env) regress() error {
	var summary strings.Builder

	for _, b := range builds {
		flags := "-mod=mod"
		if b.stripped {
			flags += " -tags=ownx2d_stripped"
		}

		out, err := output(e.tree(b.name), []string{"GOWORK=off", "GOFLAGS=" + flags}, "go", "test", "-count=1", "./...")

		if werr := e.write("regress-"+b.name+".txt", verdict(out, err)); werr != nil {
			return werr
		}

		var ok, failed int

		var tests []string

		for _, line := range strings.Split(out, "\n") {
			m := failLine.FindString(line)

			switch {
			case strings.HasPrefix(m, "ok"):
				ok++
			case strings.HasPrefix(m, "FAIL"):
				failed++
			case strings.HasPrefix(m, "--- FAIL"):
				tests = append(tests, strings.TrimPrefix(m, "--- FAIL: "))
			}
		}

		fmt.Fprintf(&summary, "%s: packages ok=%d failed=%d, failing top-level tests=%d\n", b.name, ok, failed, len(tests))

		for _, name := range tests {
			fmt.Fprintf(&summary, "    %s\n", name)
		}
	}

	return e.write("regress-summary.txt", summary.String())
}

func (e *env) binary(b build, pkg string, extraTags ...string) (string, error) {
	bin := filepath.Join(e.work, "bin", pkg+"-"+b.name+strings.Join(extraTags, "-"))

	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		return "", err
	}

	args := []string{"test", "-c", "-o", bin, "-modfile=" + e.modfile(b.name)}
	if tags := b.tags(extraTags...); tags != "" {
		args = append(args, "-tags", tags)
	}

	if out, err := output(e.exp, goEnv(), "go", append(args, "./"+pkg)...); err != nil {
		return "", fmt.Errorf("build %s for %s: %w\n%s", pkg, b.name, err, out)
	}

	return bin, nil
}

func findBuild(name string) build {
	for _, b := range builds {
		if b.name == name {
			return b
		}
	}

	panic("unknown build " + name)
}

// bench measures every configuration in interleaved fresh-process rounds:
// one prebuilt binary per build, the order rotated and alternately reversed.
func (e *env) bench() error {
	raw := filepath.Join(e.evidence, "bench", "raw")

	if err := os.RemoveAll(raw); err != nil {
		return err
	}

	if err := os.MkdirAll(raw, 0o755); err != nil {
		return err
	}

	bins := map[string]string{}

	for _, b := range builds {
		bin, err := e.binary(b, "bench")
		if err != nil {
			return err
		}

		bins[b.name] = bin
	}

	micro := filepath.Join(e.work, "bin", "own-micro")
	if out, err := output(e.exp, goEnv(), "go", "test", "-c", "-o", micro, "./own"); err != nil {
		return fmt.Errorf("build micro: %w\n%s", err, out)
	}

	for round := 0; round < e.rounds; round++ {
		order := make([]config, len(configs))

		for i := range configs {
			order[i] = configs[(i+round)%len(configs)]
		}

		if round%2 == 1 {
			for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
				order[i], order[j] = order[j], order[i]
			}
		}

		for _, c := range order {
			out, err := output(e.exp, []string{"OWNX2D_SCOPE=" + c.scope}, bins[c.build],
				"-test.run", "^$", "-test.bench", c.set, "-test.benchtime", e.benchtime,
				"-test.cpu", e.cpu, "-test.benchmem")
			if err != nil {
				return fmt.Errorf("%s round %d: %w\n%s", c.name, round, err, out)
			}

			if err := appendFile(filepath.Join(raw, c.name+".txt"), out); err != nil {
				return err
			}
		}

		out, err := output(e.exp, nil, micro, "-test.run", "^$", "-test.bench", ".",
			"-test.benchtime", e.benchtime, "-test.cpu", "1,2", "-test.benchmem")
		if err != nil {
			return fmt.Errorf("micro round %d: %w\n%s", round, err, out)
		}

		if err := appendFile(filepath.Join(raw, "micro.txt"), out); err != nil {
			return err
		}

		// The machine's load beside the samples, where the platform has a
		// command for it. The noise floor is B0 against B0x; this only shows
		// what else was running.
		if load, err := output(e.exp, nil, "uptime"); err == nil {
			// Only the load averages; the rest of the line describes the
			// machine, not the run.
			load = strings.TrimSpace(load)
			if i := strings.Index(load, "load average"); i >= 0 {
				load = load[i:]
			}

			line := fmt.Sprintf("round %d: %s\n", round+1, load)

			if err := appendFile(filepath.Join(raw, "load.txt"), line); err != nil {
				return err
			}
		}

		fmt.Fprintf(os.Stderr, "round %d/%d\n", round+1, e.rounds)
	}

	return nil
}

func appendFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	defer f.Close()

	_, err = io.WriteString(f, text)

	return err
}

type sample struct{ ns, bytes, allocs float64 }

var benchLine = regexp.MustCompile(`^(Benchmark\S+?)(-\d+)?\s+\d+\s+([\d.]+) ns/op(.*)$`)

func parse(path string) (map[string][]sample, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}

	samples := map[string][]sample{}

	var order []string

	for _, line := range strings.Split(string(data), "\n") {
		m := benchLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		name := strings.TrimPrefix(m[1], "Benchmark")
		if strings.HasSuffix(path, "micro.txt") {
			// The micro-benchmarks run at one and two processors, and go
			// test prints no suffix at one. Any other trailing number is
			// part of the benchmark's own name.
			cpu := "1"

			switch m[2] {
			case "-2":
				cpu = "2"
			default:
				name += m[2]
			}

			name += "/cpu=" + cpu
		}

		s := sample{}
		s.ns, _ = strconv.ParseFloat(m[3], 64)

		fields := strings.Fields(m[4])
		for i := 0; i+1 < len(fields); i += 2 {
			v, _ := strconv.ParseFloat(fields[i], 64)

			switch fields[i+1] {
			case "B/op":
				s.bytes = v
			case "allocs/op":
				s.allocs = v
			}
		}

		if _, seen := samples[name]; !seen {
			order = append(order, name)
		}

		samples[name] = append(samples[name], s)
	}

	return samples, order, nil
}

func median(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)

	n := len(sorted)
	if n == 0 {
		return 0
	}

	if n%2 == 1 {
		return sorted[n/2]
	}

	return (sorted[n/2-1] + sorted[n/2]) / 2
}

type stat struct {
	ns, lo, hi, bytes, allocs float64
	n                         int
}

func summarizeSamples(samples []sample) stat {
	ns := make([]float64, len(samples))
	bytes := make([]float64, len(samples))
	allocs := make([]float64, len(samples))

	for i, s := range samples {
		ns[i], bytes[i], allocs[i] = s.ns, s.bytes, s.allocs
	}

	sort.Float64s(ns)

	return stat{ns: median(ns), lo: ns[0], hi: ns[len(ns)-1], bytes: median(bytes), allocs: median(allocs), n: len(ns)}
}

// summarize turns the raw samples into medians and pairwise comparisons.
func (e *env) summarize() error {
	raw := filepath.Join(e.evidence, "bench", "raw")
	stats := map[string]map[string]stat{}
	orders := map[string][]string{}

	names := []string{"micro"}
	for _, c := range configs {
		names = append(names, c.name)
	}

	for _, name := range names {
		samples, order, err := parse(filepath.Join(raw, name+".txt"))
		if err != nil {
			return err
		}

		stats[name], orders[name] = map[string]stat{}, order

		for bench, s := range samples {
			stats[name][bench] = summarizeSamples(s)
		}
	}

	var medians strings.Builder

	medians.WriteString("config\tbenchmark\tsamples\tmedian_ns\tmin_ns\tmax_ns\tB/op\tallocs/op\n")

	for _, name := range names {
		for _, bench := range orders[name] {
			s := stats[name][bench]
			fmt.Fprintf(&medians, "%s\t%s\t%d\t%.1f\t%.1f\t%.1f\t%.0f\t%.0f\n", name, bench, s.n, s.ns, s.lo, s.hi, s.bytes, s.allocs)
		}
	}

	if err := e.write(filepath.Join("bench", "medians.tsv"), medians.String()); err != nil {
		return err
	}

	// The toolchain and platform that produced the summaries, as go reports
	// them. The samples themselves carry goos, goarch and cpu lines.
	if version, err := output(e.exp, goEnv(), "go", "version"); err == nil {
		if err := e.write(filepath.Join("bench", "environment.txt"), version); err != nil {
			return err
		}
	}

	_, haveBenchstat := exec.LookPath("benchstat")

	for _, pair := range comparisons {
		a, b := pair[0], pair[1]

		var table strings.Builder

		// Two estimators side by side. The median of the rounds, and the
		// fastest round, which is the steadier one when other work on the
		// machine can only slow a sample down.
		fmt.Fprintf(&table, "benchmark\t%s_ns\t%s_ns\tdelta_ns\tdelta_%%\t%s_min_ns\t%s_min_ns\tmin_delta_ns\tmin_delta_%%\t%s_B\t%s_B\tdelta_B\t%s_allocs\t%s_allocs\tdelta_allocs\n", a, b, a, b, a, b, a, b)

		for _, bench := range orders[b] {
			sa, ok := stats[a][bench]
			if !ok {
				continue
			}

			sb := stats[b][bench]

			fmt.Fprintf(&table, "%s\t%.1f\t%.1f\t%+.1f\t%+.2f\t%.1f\t%.1f\t%+.1f\t%+.2f\t%.0f\t%.0f\t%+.0f\t%.0f\t%.0f\t%+.0f\n",
				bench, sa.ns, sb.ns, sb.ns-sa.ns, 100*(sb.ns-sa.ns)/sa.ns,
				sa.lo, sb.lo, sb.lo-sa.lo, 100*(sb.lo-sa.lo)/sa.lo,
				sa.bytes, sb.bytes, sb.bytes-sa.bytes, sa.allocs, sb.allocs, sb.allocs-sa.allocs)
		}

		if err := e.write(filepath.Join("bench", "compare-"+a+"-"+b+".tsv"), table.String()); err != nil {
			return err
		}

		if haveBenchstat == nil {
			out, err := output(raw, nil, "benchstat", a+".txt", b+".txt")
			if err == nil {
				if err := e.write(filepath.Join("bench", "benchstat-"+a+"-"+b+".txt"), out); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

var docPackages = []string{"pkg/runtime", "pkg/sdk", "pkg/vm"}

// api compares the exported surface of the public packages as go doc prints
// it: every declaration, signature and interface method set.
func (e *env) api() error {
	surface := func(tree string) (map[string]map[string]int, error) {
		out := map[string]map[string]int{}

		for _, pkg := range docPackages {
			text, err := output(e.tree(tree), goEnv(), "go", "doc", "-all", "./"+pkg)
			if err != nil {
				return nil, fmt.Errorf("go doc %s in %s: %w\n%s", pkg, tree, err, text)
			}

			out[pkg] = declarations(text)
		}

		return out, nil
	}

	var report strings.Builder

	diff := func(from, to string) error {
		a, err := surface(from)
		if err != nil {
			return err
		}

		b, err := surface(to)
		if err != nil {
			return err
		}

		fmt.Fprintf(&report, "## %s -> %s\n\n", from, to)

		for _, pkg := range docPackages {
			removed, added := subtract(a[pkg], b[pkg]), subtract(b[pkg], a[pkg])

			fmt.Fprintf(&report, "%s: removed or changed %d, added %d\n", pkg, len(removed), len(added))

			for _, line := range removed {
				fmt.Fprintf(&report, "  - %s\n", line)
			}

			for _, line := range added {
				fmt.Fprintf(&report, "  + %s\n", line)
			}
		}

		report.WriteString("\n")

		return nil
	}

	report.WriteString("Exported declarations of pkg/runtime, pkg/sdk and pkg/vm as `go doc -all` prints them\n")
	report.WriteString("(code lines only; comments are ignored). A changed declaration shows as one removal and one addition.\n")
	report.WriteString("The counts are lines: the opening and closing line of a new declaration block count as two.\n\n")

	for _, pair := range [][2]string{{"alpha64", "b0"}, {"b0", "b1"}, {"b0", "b4"}, {"alpha64", "b4"}} {
		if err := diff(pair[0], pair[1]); err != nil {
			return err
		}
	}

	// The candidate also adds one package, which the released surface does
	// not have. In the prototype it is importable as pkg/own.
	text, err := output(e.tree("b4"), goEnv(), "go", "doc", "-all", "./pkg/own")
	if err != nil {
		return fmt.Errorf("go doc pkg/own: %w\n%s", err, text)
	}

	added := make([]string, 0, 64)
	for line := range declarations(text) {
		added = append(added, line)
	}

	sort.Strings(added)

	fmt.Fprintf(&report, "## new package pkg/own in b4: %d declaration lines\n\n", len(added))

	for _, line := range added {
		fmt.Fprintf(&report, "  + %s\n", line)
	}

	return e.write("apidiff.txt", report.String())
}

// declarations extracts the code lines of go doc -all output as a multiset.
func declarations(doc string) map[string]int {
	set := map[string]int{}

	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimSpace(line)

		// Prose is indented by four spaces; declarations start at column
		// zero or are indented by a tab inside a type or const block.
		if trimmed == "" || strings.HasPrefix(line, "    ") || strings.HasPrefix(trimmed, "//") {
			continue
		}

		if isHeading(trimmed) {
			continue
		}

		if i := strings.Index(trimmed, " //"); i >= 0 {
			trimmed = strings.TrimSpace(trimmed[:i])
		}

		set[trimmed]++
	}

	return set
}

func isHeading(line string) bool {
	switch line {
	case "CONSTANTS", "VARIABLES", "FUNCTIONS", "TYPES":
		return true
	}

	return strings.HasPrefix(line, "package ")
}

func subtract(a, b map[string]int) []string {
	var out []string

	for line, n := range a {
		for i := b[line]; i < n; i++ {
			out = append(out, line)
		}
	}

	sort.Strings(out)

	return out
}

// counters runs the instrumented candidate build and reports how often
// ownership code looked an authority up or took the ledger lock per execution.
func (e *env) counters() error {
	b := findBuild("b4")

	out, err := output(e.exp, goEnv(), "go", "test", "-count=1", "-v", "-run", "TestOwnershipWorkPerExecution",
		"-modfile="+e.modfile(b.name), "-tags", b.tags("ownx2d_count"), "./bench")
	if werr := e.write("counters.txt", verdict(compactVerbose(out), err)); werr != nil {
		return werr
	}

	return err
}

// retain runs the retention, churn and representation probes of the protocol.
func (e *env) retain() error {
	out, err := output(e.exp, goEnv(), "go", "test", "-count=1", "-v", "-run",
		"Retain|Churn|RepresentationSizes|AllocationBudget", "./own")
	if werr := e.write("retention.txt", verdict(compactVerbose(out), err)); werr != nil {
		return werr
	}

	return err
}

// profile samples ordinary dispatch on the baseline and on the candidate and
// lists every sampled frame that belongs to the ownership package.
func (e *env) profile() error {
	var report strings.Builder

	report.WriteString("CPU profiles of ordinary dispatch workloads. For each build: total samples, then every\n")
	report.WriteString("sampled function of the ownership package (flat and cumulative), if any.\n\n")

	for _, name := range []string{"b0", "b4"} {
		b := findBuild(name)

		bin, err := e.binary(b, "bench")
		if err != nil {
			return err
		}

		for _, bench := range []string{"VM/native-fixed1-128", "VM/getter-128", "VM/capability-index-128", "VM/const"} {
			prof := filepath.Join(e.work, "bin", "cpu-"+name+".prof")

			if out, err := output(e.exp, nil, bin, "-test.run", "^$", "-test.bench", "^Benchmark"+bench+"$",
				"-test.benchtime", "3s", "-test.cpu", e.cpu, "-test.cpuprofile", prof); err != nil {
				return fmt.Errorf("profile %s: %w\n%s", name, err, out)
			}

			top, err := output(e.exp, nil, "go", "tool", "pprof", "-top", "-nodecount=400", bin, prof)
			if err != nil {
				return fmt.Errorf("pprof: %w\n%s", err, top)
			}

			fmt.Fprintf(&report, "## %s %s\n", name, bench)

			for _, line := range strings.Split(top, "\n") {
				if strings.Contains(line, "Total samples") || strings.Contains(line, "Showing nodes") {
					fmt.Fprintf(&report, "%s\n", strings.TrimSpace(line))
				}

				if strings.Contains(line, "/pkg/own.") {
					fmt.Fprintf(&report, "%s\n", line)
				}
			}

			report.WriteString("\n")
		}
	}

	return e.write("profile.txt", report.String())
}

func (e *env) write(name, text string) error {
	path := filepath.Join(e.evidence, name)

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	// Disposable paths are machine-specific noise in committed evidence.
	text = strings.ReplaceAll(text, e.work, "$WORK")
	text = strings.ReplaceAll(text, e.repo, "$REPO")

	return os.WriteFile(path, []byte(text), 0o644)
}

func output(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)

	var buf bytes.Buffer

	cmd.Stdout, cmd.Stderr = &buf, &buf

	err := cmd.Run()

	return buf.String(), err
}
