// Command ownx2c reproduces the OWN.X2c evidence. Run it from the experiment
// module root:
//
//	go run ./cmd/ownx2c all
//
// It exports the frozen baseline revision into a scratch directory outside the
// repository, applies the research patch, and runs the tests, the API oracle,
// the baseline regression suites, the benchmarks and the retention probes.
// Nothing in the repository is modified except the files under evidence/.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	baseline = "e11ab2346763e0e873b0bea35af2b45122571aee"
	module   = "github.com/MontFerret/ferret/v2"
)

var (
	work      = flag.String("work", "", "scratch directory outside any git repository (default: a new temporary directory)")
	out       = flag.String("out", "evidence", "directory for evidence files")
	rounds    = flag.Int("rounds", 16, "paired benchmark rounds")
	from      = flag.Int("from", 0, "first round to run; a later value resumes and appends to the recorded samples")
	until     = flag.Int("until", 0, "run rounds below this index (default: all)")
	benchtime = flag.String("benchtime", "150ms", "benchmark time per sample")
	samples   = flag.Int("samples", 5, "fresh processes per retention mode")
	filter    = flag.String("filter", "", "benchmark name pattern for every cohort (default: each cohort's own)")
	label     = flag.String("label", "", "prefix for the benchmark evidence files of a supplementary run")
)

var regressPackages = []string{
	"./pkg/vm/...", "./pkg/runtime/...", "./pkg/sdk/...", "./pkg/engine/...", "./pkg/stdlib/...", "./test/integration/vm/...",
}

var retentionModes = []string{
	"execution-contexts", "scope-contexts-b1", "capture-handles-b2", "settled-grants",
	"invocation-views-c1", "invocation-views-c2-one-per-chunk",
	"parent-8mib-context", "parent-8mib-grant", "parent-8mib-scope-handle-b1", "parent-8mib-capture-handle-b2",
	"live-ledger",
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: ownx2c [flags] setup|test|apidiff|regress|bench|retention|all")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	if *work == "" {
		dir, err := os.MkdirTemp("", "ownx2c-")
		check(err)

		*work = dir
	}

	abs, err := filepath.Abs(*work)
	check(err)

	*work = abs

	check(os.MkdirAll(*work, 0o755))
	check(os.MkdirAll(*out, 0o755))
	fmt.Println("scratch:", *work)

	steps := map[string]func(){
		"setup": setup, "test": test, "apidiff": apidiff, "regress": regress, "bench": bench, "retention": retention,
	}

	if flag.Arg(0) == "all" {
		for _, name := range []string{"setup", "test", "apidiff", "regress", "retention", "bench"} {
			fmt.Println("==", name)
			steps[name]()
		}

		// Supplementary run: the same programs through the public engine path.
		fmt.Println("== bench (engine path)")

		*label, *filter, *from, *until = "engine", "Engine", 0, 0
		bench()

		return
	}

	step, ok := steps[flag.Arg(0)]
	if !ok {
		flag.Usage()
		os.Exit(2)
	}

	if flag.Arg(0) != "setup" {
		if _, err := os.Stat(filepath.Join(*work, "patched.mod")); err != nil {
			setup()
		}
	}

	step()
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ownx2c:", err)
		os.Exit(1)
	}
}

// goEnv is the environment of every measured or tested go command.
func goEnv(extra ...string) []string {
	env := append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod")

	return append(env, extra...)
}

func run(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env

	var buf bytes.Buffer

	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()

	return buf.String(), err
}

func must(dir string, env []string, name string, args ...string) string {
	text, err := run(dir, env, name, args...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %s: %v\n%s", name, strings.Join(args, " "), err, text)
		os.Exit(1)
	}

	return text
}

// write records one evidence file without trailing whitespace, so that the
// committed outputs pass git's whitespace check.
func write(name, text string) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}

	text = strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"

	check(os.WriteFile(filepath.Join(*out, name), []byte(text), 0o644))
	fmt.Println("wrote", filepath.Join(*out, name))
}

func patchedArgs() []string {
	return []string{"-tags", "ownx2c_patched", "-modfile", filepath.Join(*work, "patched.mod")}
}

// setup exports the baseline twice, applies the patch to one copy and writes
// the module file that points the experiments at it.
func setup() {
	here, err := os.Getwd()
	check(err)

	// git archive is relative to the directory it runs in.
	top := strings.TrimSpace(must(here, os.Environ(), "git", "rev-parse", "--show-toplevel"))
	tarball := filepath.Join(*work, "baseline.tar")
	must(top, os.Environ(), "git", "archive", "--format=tar", "-o", tarball, baseline)

	for _, name := range []string{"base", "patched"} {
		dir := filepath.Join(*work, name)
		check(os.RemoveAll(dir))
		check(os.MkdirAll(dir, 0o755))
		must(dir, os.Environ(), "tar", "-xf", tarball)
	}

	patched := filepath.Join(*work, "patched")
	must(patched, os.Environ(), "git", "apply", "-p1", filepath.Join(here, "patches", "baseline.patch"))

	// The owner core is not duplicated in the patch: the same sources serve
	// the experiment module and the patched export.
	check(os.MkdirAll(filepath.Join(patched, "pkg", "own"), 0o755))

	sources, err := filepath.Glob(filepath.Join(here, "own", "*.go"))
	check(err)

	for _, src := range sources {
		if strings.HasSuffix(src, "_test.go") {
			continue
		}

		data, err := os.ReadFile(src)
		check(err)
		check(os.WriteFile(filepath.Join(patched, "pkg", "own", filepath.Base(src)), data, 0o644))
	}

	mod, err := os.ReadFile("go.mod")
	check(err)

	replace := fmt.Sprintf("\nreplace %s => %s\n", module, patched)
	check(os.WriteFile(filepath.Join(*work, "patched.mod"), append(mod, replace...), 0o644))

	sum, err := os.ReadFile("go.sum")
	check(err)
	check(os.WriteFile(filepath.Join(*work, "patched.sum"), sum, 0o644))

	must(patched, goEnv(), "go", "build", "./...")
	fmt.Println("baseline", baseline, "exported and patched")
}

// test runs the experiment module on the unmodified baseline and the patched
// scenarios with both traversal variants, all under the race detector.
func test() {
	var log strings.Builder

	step := func(title string, env []string, args ...string) {
		text := must(".", env, "go", args...)
		fmt.Fprintf(&log, "## %s\n$ go %s\n%s\n", title, strings.Join(args, " "), text)
	}

	step("unmodified baseline", goEnv(), "test", "-count=1", "-race", "./...")

	for _, traversal := range []string{"b2", "b1", "b1e"} {
		args := append([]string{"test", "-count=1", "-race"}, patchedArgs()...)
		step("patched baseline, traversal "+traversal, goEnv("OWNX2C_TRAVERSAL="+traversal), append(args, "./tier2/...")...)
	}

	write("tests.txt", scrub(log.String()))
}

// apidiff requires that the patch only adds to pkg/runtime and pkg/sdk.
func apidiff() {
	var log strings.Builder

	for _, pkg := range []string{"./pkg/runtime", "./pkg/sdk"} {
		before := must(filepath.Join(*work, "base"), goEnv(), "go", "doc", "-all", pkg)
		after := must(filepath.Join(*work, "patched"), goEnv(), "go", "doc", "-all", pkg)

		removed, added := lineDiff(before, after)
		fmt.Fprintf(&log, "## %s: %d lines removed, %d lines added\n", pkg, len(removed), len(added))

		for _, line := range removed {
			fmt.Fprintf(&log, "- %s\n", line)
		}

		for _, line := range added {
			if strings.HasPrefix(line, "func ") || strings.HasPrefix(line, "type ") || strings.HasPrefix(line, "var ") || strings.HasPrefix(strings.TrimSpace(line), "Err") {
				fmt.Fprintf(&log, "+ %s\n", line)
			}
		}

		if len(removed) != 0 {
			write("apidiff.txt", log.String())
			check(fmt.Errorf("%s: the patch removes or changes released declarations", pkg))
		}
	}

	write("apidiff.txt", log.String())
}

// lineDiff reports lines present on only one side, as multisets.
func lineDiff(before, after string) (removed, added []string) {
	count := map[string]int{}

	for _, line := range strings.Split(before, "\n") {
		count[line]++
	}

	for _, line := range strings.Split(after, "\n") {
		if count[line] > 0 {
			count[line]--

			continue
		}

		if strings.TrimSpace(line) != "" {
			added = append(added, line)
		}
	}

	for _, line := range strings.Split(before, "\n") {
		if count[line] > 0 && strings.TrimSpace(line) != "" {
			count[line]--
			removed = append(removed, line)
		}
	}

	return removed, added
}

// regress runs the baseline's own suites against the patched export.
func regress() {
	var log strings.Builder

	for _, name := range []string{"base", "patched"} {
		args := append([]string{"test", "-count=1"}, regressPackages...)
		text, err := run(filepath.Join(*work, name), goEnv(), "go", args...)

		fmt.Fprintf(&log, "## %s\n$ go %s\n", name, strings.Join(args, " "))

		failing := false

		for _, line := range strings.Split(text, "\n") {
			switch {
			case strings.HasPrefix(line, "ok"):
				fmt.Fprintln(&log, line)
			case strings.Contains(line, "FAIL"):
				failing = true

				fmt.Fprintln(&log, line)
			case failing && strings.HasPrefix(line, "        "):
				fmt.Fprintln(&log, line)
			}
		}

		fmt.Fprintf(&log, "result: %v\n\n", errText(err))

		// Failures are evidence, not a reason to stop: the write-up reports
		// which released expectation the patch does not meet.
		if err != nil {
			fmt.Printf("%s: baseline suites reported failures, see regress.txt\n", name)
		}
	}

	write("regress.txt", scrub(log.String()))
}

func errText(err error) string {
	if err == nil {
		return "pass"
	}

	return err.Error()
}

// scrub removes machine-specific timings and paths from logs.
func scrub(text string) string {
	text = strings.ReplaceAll(text, *work, "$WORK")

	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if strings.HasPrefix(line, "ok") {
			if fields := strings.Fields(line); len(fields) >= 2 {
				lines[i] = "ok  \t" + fields[1]
			}
		}
	}

	return strings.Join(lines, "\n")
}

// retention runs each mode in fresh processes.
func retention() {
	bin := filepath.Join(*work, "retain")
	must(".", goEnv(), "go", "build", "-o", bin, "./cmd/retain")

	var log strings.Builder

	for _, mode := range retentionModes {
		for i := 0; i < *samples; i++ {
			log.WriteString(must(".", goEnv("GOGC=100"), bin, "-mode", mode))
		}
	}

	write("retention.txt", log.String())
}

type cohort struct {
	name   string
	bin    string
	filter string
	env    []string
}

// bench follows the X2 comparison protocol: one prebuilt binary per variant,
// a fresh process per sample, interleaved rounds with rotation and reversal,
// and a duplicate control as the noise floor.
func bench() {
	base := filepath.Join(*work, "bench.base.test")
	patched := filepath.Join(*work, "bench.patched.test")

	must(".", goEnv(), "go", "test", "-c", "-o", base, "./bench")
	must(".", goEnv(), "go", append(append([]string{"test", "-c"}, patchedArgs()...), "-o", patched, "./bench")...)

	// The duplicate control exists to bound cross-binary noise, so it runs
	// only the programs that are compared across binaries. The engine-path
	// benchmarks are a separate labelled run.
	const primary = "^Benchmark(Program|Micro|Density|Ordinary)$"

	cohorts := []cohort{
		{"base", base, primary, nil},
		{"base-dup", base, "Program", nil},
		{"patched-b2", patched, primary, []string{"OWNX2C_TRAVERSAL=b2"}},
		{"patched-b1", patched, primary, []string{"OWNX2C_TRAVERSAL=b1"}},
		{"patched-b1e", patched, primary, []string{"OWNX2C_TRAVERSAL=b1e"}},
	}

	prefix := "bench-"
	if *label != "" {
		prefix = "bench-" + *label + "-"
	}

	if *filter != "" {
		for i := range cohorts {
			cohorts[i].filter = *filter
		}
	}

	logs := map[string]*strings.Builder{}

	for _, c := range cohorts {
		logs[c.name] = &strings.Builder{}

		if *from > 0 {
			earlier, err := os.ReadFile(filepath.Join(*out, prefix+c.name+".txt"))
			check(err)
			logs[c.name].Write(earlier)
		}
	}

	last := *rounds
	if *until > 0 && *until < last {
		last = *until
	}

	for round := *from; round < last; round++ {
		order := make([]cohort, len(cohorts))

		for i := range cohorts {
			order[i] = cohorts[(i+round)%len(cohorts)]
		}

		if round%2 == 1 {
			for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
				order[i], order[j] = order[j], order[i]
			}
		}

		for _, c := range order {
			env := goEnv(append([]string{"GOMAXPROCS=2", "GOGC=100"}, c.env...)...)
			logs[c.name].WriteString(must(".", env, c.bin, "-test.run", "^$", "-test.bench", c.filter, "-test.benchmem", "-test.benchtime", *benchtime, "-test.cpu", "2", "-test.count", "1"))
		}

		fmt.Printf("round %d/%d\n", round+1, *rounds)
	}

	medians := map[string]map[string][3]float64{}

	var names []string

	seen := map[string]bool{}

	for _, c := range cohorts {
		write(prefix+c.name+".txt", logs[c.name].String())

		medians[c.name] = summarize(logs[c.name].String())

		for name := range medians[c.name] {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}

	sort.Strings(names)

	var table strings.Builder

	fmt.Fprintf(&table, "medians of %d fresh-process samples (%s each), GOMAXPROCS=2 GOGC=100\n", last, *benchtime)
	fmt.Fprintf(&table, "ns/op | B/op | allocs/op per cohort; delta is the cohort's ns/op against base\n\n")
	fmt.Fprintf(&table, "%-52s %-26s %-34s %-34s %-34s %-34s\n", "benchmark", "base", "base-dup", "patched-b2", "patched-b1", "patched-b1e")

	for _, name := range names {
		ref, ok := medians["base"][name]

		fmt.Fprintf(&table, "%-52s", name)

		for _, c := range cohorts {
			m, present := medians[c.name][name]

			switch {
			case !present:
				fmt.Fprintf(&table, " %-33s", "-")
			case c.name == "base" || !ok:
				fmt.Fprintf(&table, " %-25s", fmt.Sprintf("%.1f | %.0f | %.0f", m[0], m[1], m[2]))
			default:
				fmt.Fprintf(&table, " %-33s", fmt.Sprintf("%.1f | %.0f | %.0f (%+.1f%%)", m[0], m[1], m[2], 100*(m[0]-ref[0])/ref[0]))
			}
		}

		table.WriteString("\n")
	}

	write(prefix+"medians.txt", table.String())

	if path, err := exec.LookPath("benchstat"); err == nil && *label == "" {
		for _, other := range []string{"base-dup", "patched-b2", "patched-b1", "patched-b1e"} {
			text, _ := run(*out, os.Environ(), path, "base=bench-base.txt", other+"=bench-"+other+".txt")
			write("benchstat-base-vs-"+other+".txt", text)
		}
	}
}

// summarize returns the median ns/op, B/op and allocs/op per benchmark.
func summarize(text string) map[string][3]float64 {
	samples := map[string][3][]float64{}

	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}

		name := strings.TrimPrefix(fields[0], "Benchmark")
		if i := strings.LastIndex(name, "-"); i > 0 {
			name = name[:i]
		}

		entry := samples[name]

		for i, col := range []int{2, 4, 6} {
			v, err := strconv.ParseFloat(fields[col], 64)
			if err == nil {
				entry[i] = append(entry[i], v)
			}
		}

		samples[name] = entry
	}

	result := map[string][3]float64{}

	for name, entry := range samples {
		var m [3]float64

		for i := range entry {
			values := entry[i]
			sort.Float64s(values)

			if n := len(values); n > 0 {
				m[i] = (values[(n-1)/2] + values[n/2]) / 2
			}
		}

		result[name] = m
	}

	return result
}
