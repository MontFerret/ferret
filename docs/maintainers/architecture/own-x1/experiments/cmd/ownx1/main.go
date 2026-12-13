// Command ownx1 reproduces the OWN.X1 experiments: it materialises one
// checkout of Ferret per implementation under comparison, applies the
// prototype patches, and runs the cleanup matrix and the benchmark suites
// against each of them.
//
// Run it from the experiments module:
//
//	go run ./cmd/ownx1 -work /tmp/ownx1 setup
//	go run ./cmd/ownx1 -work /tmp/ownx1 matrix
//	go run ./cmd/ownx1 -work /tmp/ownx1 ferret-tests
//	go run ./cmd/ownx1 -work /tmp/ownx1 -rounds 10 bench workloads
//	go run ./cmd/ownx1 -work /tmp/ownx1 -rounds 6 -benchtime 100ms bench ferret
//	go run ./cmd/ownx1 -work /tmp/ownx1 -rounds 10 bench micro
//	go run ./cmd/ownx1 -work /tmp/ownx1 profile
//	go run ./cmd/ownx1 gc
//	go run ./cmd/ownx1 env
//
// -impls selects the builds: i0 (baseline), p1, p2, pt and ptx (the
// transition build without and with registering host functions), and the
// diagnostic builds i0g and p2d.
//
// -bench restricts a benchmark suite to the names a regular expression
// matches, and -skip leaves out the names another one matches.
// -max-load makes the benchmark commands wait for a quiet machine
// and repeat any block of samples during which the one-minute load average
// rose above the given value.
//
// The work directory holds checkouts, module files and test binaries. It must
// lie outside the repository. Nothing in the repository is modified except
// the files written under -out.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// testMessage matches the first line a failing Go test logs: an indented
// "file_test.go:123: message".
var testMessage = regexp.MustCompile(`^\s+\S+_test\.go:\d+: `)

const (
	modulePath = "github.com/MontFerret/ferret/v2"

	// baseline is the last revision before the ownership series.
	baseline = "e11ab2346763e0e873b0bea35af2b45122571aee"

	// contemporary is the tip of main that the comparison was made against.
	// It was added after the independent assessment was committed.
	contemporary = "6c656a22056df37da4103596ba31510b4801c0f6"
)

type (
	implementation struct {
		name    string
		label   string
		rev     string
		tags    string
		patches []string
	}

	runner struct {
		expDir    string
		repoDir   string
		workDir   string
		outDir    string
		benchtime string
		filter    string
		skip      string
		impls     []implementation
		rounds    int
		maxLoad   float64
	}
)

var implementations = []implementation{
	{name: "i0", label: "I0 baseline " + baseline[:8], rev: baseline},
	{
		name:    "p1",
		label:   "P1 run scope, type-inferred registration",
		rev:     baseline,
		patches: []string{"p1-core.patch", "pruned-tests.patch"},
	},
	{
		name:    "p2",
		label:   "P2 run scope, acquisition-site registration",
		rev:     baseline,
		tags:    "ownx1_explicit",
		patches: []string{"p2-core.patch", "pruned-tests.patch", "p2-tests.patch"},
	},
	{
		// The transition build with host functions that do not register:
		// what an unmigrated module gets.
		name:    "pt",
		label:   "PT transition build, host functions rely on inference",
		rev:     baseline,
		patches: []string{"pt-core.patch", "pruned-tests.patch", "pt-tests.patch"},
	},
	{
		// The same build with host functions that register: what a migrated
		// module gets while inference is still on.
		name:    "ptx",
		label:   "PT transition build, host functions register",
		rev:     baseline,
		tags:    "ownx1_explicit",
		patches: []string{"pt-core.patch", "pruned-tests.patch", "pt-tests.patch"},
	},
	{
		// A diagnostic, not a candidate: P2 as it first was, where a
		// debugging session ran without a cleanup scope.
		name:    "p2d",
		label:   "P2 with the debugging-session defect put back",
		rev:     baseline,
		tags:    "ownx1_explicit",
		patches: []string{"p2-core.patch", "pruned-tests.patch", "p2-tests.patch", "p2-debug-defect.patch"},
	},
	{
		// A diagnostic, not a candidate: the baseline with the one change to
		// the return path that the prototypes also carry.
		name:    "i0g",
		label:   "I0 baseline with the empty-frame check",
		rev:     baseline,
		patches: []string{"i0-guard.patch"},
	},
	{
		// The contemporary implementation, unmodified. Host functions return
		// resources and register nothing, as on the baseline.
		name:  "i3",
		label: "I3 contemporary main " + contemporary[:8],
		rev:   contemporary,
		tags:  "ownx1_i3",
	},
	{
		// Added for the reconstruction report: P2 with the fixes that hold
		// under any model. The P2 patches are the ones of the first commit.
		name:    "rc",
		label:   "RC reconstruction candidate, P2 with model-independent fixes",
		rev:     baseline,
		tags:    "ownx1_explicit",
		patches: []string{"p2-core.patch", "pruned-tests.patch", "p2-tests.patch", "rc-fixes.patch"},
	},
	{
		// Added for the reconstruction report: the production part of P2
		// carried onto the contemporary revision. The tests of that revision
		// are not adapted, so only the experiments run against this build.
		name:    "p2m",
		label:   "P2m prototype P2 carried onto contemporary main",
		rev:     contemporary,
		tags:    "ownx1_i3,ownx1_explicit",
		patches: []string{"p2m-core.patch"},
	},
}

// ferretBenchPackages are the baseline's own benchmark packages.
var ferretBenchPackages = []string{
	"test/benchmarks",
	"pkg/vm",
	"pkg/engine",
	"pkg/engine/internal/session",
}

// ownershipBenchPackages hold the contemporary revision's own benchmarks of
// its ownership mechanism. They exist only at that revision.
var ownershipBenchPackages = []string{
	"pkg/internal/ownership",
	"pkg/internal/invocation",
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ownx1:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		r     runner
		names string
	)

	flag.StringVar(&r.workDir, "work", "", "scratch directory outside the repository (required except for env and gc)")
	flag.StringVar(&r.outDir, "out", "results", "directory for result files")
	flag.StringVar(&r.benchtime, "benchtime", "200ms", "benchmark time per sample")
	flag.StringVar(&r.filter, "bench", ".", "benchmark name filter")
	flag.StringVar(&r.skip, "skip", "", "benchmark names to leave out")
	flag.StringVar(&names, "impls", "i0,p1,p2", "implementations to use")
	flag.IntVar(&r.rounds, "rounds", 10, "interleaved rounds, one sample per benchmark each")
	flag.Float64Var(&r.maxLoad, "max-load", 0, "for bench: wait while the one-minute load average is above this, and repeat blocks during which it rose above it (0 = off)")
	flag.Parse()

	var err error

	if r.expDir, err = os.Getwd(); err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(r.expDir, "cmd", "ownx1")); err != nil {
		return errors.New("run from the experiments module directory")
	}

	top, err := output(r.expDir, nil, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}

	r.repoDir = strings.TrimSpace(top)

	if r.outDir, err = filepath.Abs(r.outDir); err != nil {
		return err
	}

	for _, name := range strings.Split(names, ",") {
		found := false

		for _, impl := range implementations {
			if impl.name == name {
				r.impls = append(r.impls, impl)
				found = true
			}
		}

		if !found {
			return fmt.Errorf("unknown implementation %q", name)
		}
	}

	command := flag.Arg(0)

	// These two do not build Ferret and need no scratch directory.
	switch command {
	case "env":
		return r.env()
	case "gc":
		if err := os.MkdirAll(r.outDir, 0o755); err != nil {
			return err
		}

		return r.gc()
	}

	if r.workDir == "" {
		return errors.New("-work is required")
	}

	if r.workDir, err = filepath.Abs(r.workDir); err != nil {
		return err
	}

	if rel, err := filepath.Rel(r.repoDir, r.workDir); err == nil && !strings.HasPrefix(rel, "..") {
		return errors.New("-work must lie outside the repository")
	}

	if err := os.MkdirAll(r.outDir, 0o755); err != nil {
		return err
	}

	switch command {
	case "setup":
		return r.setup()
	case "matrix":
		return r.matrix()
	case "ferret-tests":
		return r.ferretTests()
	case "bench":
		return r.bench(flag.Arg(1))
	case "retention":
		return r.retention()
	case "race":
		return r.race()
	case "profile":
		return r.profile()
	default:
		return fmt.Errorf("unknown command %q (setup, matrix, ferret-tests, retention, race, profile, gc, bench <workloads|ferret|micro|scope|ownership>, env)", command)
	}
}

func (r *runner) checkout(impl implementation) string {
	return filepath.Join(r.workDir, "src", impl.name)
}

func (r *runner) modfile(impl implementation) string {
	return filepath.Join(r.workDir, "mods", impl.name+".mod")
}

// setup exports each implementation's tree and applies its patches. The
// export is a plain directory with its own empty git repository, so the
// source repository gains no worktree, branch or index entry.
func (r *runner) setup() error {
	gomod, err := os.ReadFile(filepath.Join(r.expDir, "go.mod"))
	if err != nil {
		return err
	}

	gosum, err := os.ReadFile(filepath.Join(r.expDir, "go.sum"))
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Join(r.workDir, "mods"), 0o755); err != nil {
		return err
	}

	for _, impl := range r.impls {
		dir := r.checkout(impl)

		if err := os.RemoveAll(dir); err != nil {
			return err
		}

		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}

		archive := exec.Command("git", "-C", r.repoDir, "archive", "--format=tar", impl.rev)
		extract := exec.Command("tar", "-x", "-C", dir)

		pipe, err := archive.StdoutPipe()
		if err != nil {
			return err
		}

		extract.Stdin = pipe
		extract.Stderr = os.Stderr
		archive.Stderr = os.Stderr

		if err := extract.Start(); err != nil {
			return err
		}

		if err := archive.Run(); err != nil {
			return fmt.Errorf("git archive %s: %w", impl.rev, err)
		}

		if err := extract.Wait(); err != nil {
			return err
		}

		if _, err := output(dir, nil, "git", "init", "-q", "."); err != nil {
			return err
		}

		for _, patch := range impl.patches {
			path := filepath.Join(r.expDir, "patches", patch)
			if _, err := output(dir, nil, "git", "apply", "--whitespace=nowarn", path); err != nil {
				return fmt.Errorf("%s: %s: %w", impl.name, patch, err)
			}
		}

		mod := append(bytes.TrimRight(gomod, "\n"), []byte(fmt.Sprintf("\n\nreplace %s => %s\n", modulePath, dir))...)

		if err := os.WriteFile(r.modfile(impl), mod, 0o644); err != nil {
			return err
		}

		sum := strings.TrimSuffix(r.modfile(impl), ".mod") + ".sum"
		if err := os.WriteFile(sum, gosum, 0o644); err != nil {
			return err
		}

		if _, err := output(dir, nil, "go", "build", "./..."); err != nil {
			return fmt.Errorf("%s: build: %w", impl.name, err)
		}

		fmt.Printf("%-3s %s: %d patches applied, builds\n", impl.name, impl.label, len(impl.patches))
	}

	return nil
}

func (r *runner) experimentArgs(impl implementation, args ...string) []string {
	out := []string{"test", "-modfile=" + r.modfile(impl)}
	if impl.tags != "" {
		out = append(out, "-tags", impl.tags)
	}

	return append(out, args...)
}

// matrix runs the cleanup matrix against every implementation.
func (r *runner) matrix() error {
	for _, impl := range r.impls {
		env := []string{
			"OWNX1_IMPL=" + impl.label,
			"OWNX1_OUT=" + filepath.Join(r.outDir, "matrix-"+impl.name+".txt"),
			"OWNX1_DEBUG_OUT=" + filepath.Join(r.outDir, "matrix-debug-"+impl.name+".txt"),
		}

		args := r.experimentArgs(impl, "./matrix/", "-run", "TestMatrix|TestCloseOrder|TestCleanupLatency|TestIdentityReleaseHazard|TestContemporary|TestOperation", "-count=1", "-v")

		out, err := output(r.expDir, env, "go", args...)
		if err != nil {
			return fmt.Errorf("%s: %w", impl.name, err)
		}

		extra := filepath.Join(r.outDir, "matrix-extra-"+impl.name+".txt")
		if err := os.WriteFile(extra, []byte(extract(out, "#extra ")), 0o644); err != nil {
			return err
		}

		fmt.Printf("%-3s matrix written\n", impl.name)
	}

	return nil
}

// ferretTests runs Ferret's own test suite in every patched checkout and
// records which packages and tests fail.
func (r *runner) ferretTests() error {
	for _, impl := range r.impls {
		out, _ := output(r.checkout(impl), nil, "go", "test", "-count=1", "./...")

		var (
			summary  strings.Builder
			failed   []string
			ok, fail int
		)

		// first holds, per failing top-level test, the first message it
		// logged, so that the failures can be classified without rerunning.
		first := map[string]string{}
		current := ""

		for _, line := range strings.Split(out, "\n") {
			switch {
			case strings.HasPrefix(line, "ok "):
				ok++
			case strings.HasPrefix(line, "FAIL\t"):
				fail++

				summary.WriteString(strings.ReplaceAll(line, r.checkout(impl), ".") + "\n")
			case strings.HasPrefix(line, "--- FAIL: "):
				current = strings.Fields(line)[2]
				failed = append(failed, current)
			case current != "" && first[current] == "" && testMessage.MatchString(line):
				first[current] = clip(r.scrub(impl, strings.TrimSpace(line)))
			}

			if line != "" && line[0] != ' ' && line[0] != '\t' && !strings.HasPrefix(line, "--- FAIL: ") {
				current = ""
			}
		}

		sort.Strings(failed)

		var list strings.Builder

		for _, name := range failed {
			fmt.Fprintf(&list, "%s | %s\n", name, first[name])
		}

		text := fmt.Sprintf("# Ferret test suite on %s\n# packages ok: %d, failing: %d, failing top-level tests: %d\n# columns: test | first message\n%s%s",
			impl.label, ok, fail, len(failed), summary.String(), list.String())

		path := filepath.Join(r.outDir, "ferret-tests-"+impl.name+".txt")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}

		fmt.Printf("%-3s packages ok=%d failing=%d tests failing=%d\n", impl.name, ok, fail, len(failed))
	}

	return nil
}

// scrub removes machine-specific paths from text that is written to results.
func (r *runner) scrub(impl implementation, text string) string {
	text = strings.ReplaceAll(text, r.checkout(impl), ".")
	text = strings.ReplaceAll(text, r.workDir, "WORK")
	text = strings.ReplaceAll(text, r.repoDir, "REPO")

	return text
}

// clip shortens a test message to what fits on one line of a result file.
func clip(text string) string {
	if len(text) > 200 {
		text = text[:200] + "…"
	}

	return text
}

// withoutLine drops the lines of text that start with prefix.
func withoutLine(text, prefix string) string {
	var b strings.Builder

	for _, line := range strings.SplitAfter(text, "\n") {
		if !strings.HasPrefix(line, prefix) {
			b.WriteString(line)
		}
	}

	return b.String()
}

// retention runs the retained-heap test for every implementation.
func (r *runner) retention() error {
	for _, impl := range r.impls {
		args := r.experimentArgs(impl, "./workloads/", "-run", "^TestRetention$", "-count=1", "-v")

		out, err := output(r.expDir, nil, "go", args...)
		if err != nil {
			return fmt.Errorf("%s: %w", impl.name, err)
		}

		text := fmt.Sprintf("# Retained heap on %s\n%s", impl.label, extract(out, "#retention "))

		path := filepath.Join(r.outDir, "retention-"+impl.name+".txt")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}

		fmt.Printf("%-3s retention written\n", impl.name)
	}

	return nil
}

// gc measures how long the garbage collector takes to run cleanups attached
// to unreachable objects. It does not depend on any Ferret build.
func (r *runner) gc() error {
	out, err := output(r.expDir, nil, "go", "test", "./micro/", "-run", "^TestGCCleanupLatency$", "-count=1", "-v")
	if err != nil {
		return err
	}

	text := "# Latency of runtime.AddCleanup for 1000 unreachable objects\n" + extract(out, "#gc ")

	if err := os.WriteFile(filepath.Join(r.outDir, "gc-cleanup.txt"), []byte(text), 0o644); err != nil {
		return err
	}

	fmt.Print(text)

	return nil
}

// race runs the cleanup matrix under the race detector for every
// implementation, and the scope's own tests where the checkout has them.
func (r *runner) race() error {
	for _, impl := range r.impls {
		var text strings.Builder

		fmt.Fprintf(&text, "# Race detector on %s\n", impl.label)

		record := func(what, dir string, args ...string) {
			out, err := output(dir, []string{"OWNX1_IMPL=" + impl.name}, "go", args...)

			verdict := "pass"
			if err != nil {
				verdict = "FAIL"
			}

			fmt.Fprintf(&text, "%-28s %s, data races reported: %d\n", what, verdict, strings.Count(out, "WARNING: DATA RACE"))
		}

		record("cleanup matrix", r.expDir, r.experimentArgs(impl, "-race", "./matrix/", "-count=1")...)

		if _, err := os.Stat(filepath.Join(r.checkout(impl), "pkg", "runtime", "scope_test.go")); err == nil {
			record("scope unit tests", r.checkout(impl), "test", "-race", "-count=1", "-run", "Scope|Lease|ReleaseCloser|Inference", "./pkg/runtime/")
		}

		path := filepath.Join(r.outDir, "race-"+impl.name+".txt")
		if err := os.WriteFile(path, []byte(text.String()), 0o644); err != nil {
			return err
		}

		fmt.Printf("%-3s race written\n", impl.name)
	}

	return nil
}

type variant struct {
	name     string
	binaries []binary
}

type binary struct {
	path string
	dir  string
}

// bench builds one test binary per implementation and package, then runs
// them in interleaved rounds, one sample per benchmark and round. The
// baseline is run twice per round under two names: comparing those two files
// measures the noise of the machine.
func (r *runner) bench(suite string) error {
	bin := filepath.Join(r.workDir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}

	var variants []variant

	build := func(impl implementation, dir string, args []string, path string) error {
		if _, err := output(dir, nil, "go", append(args, "-c", "-o", path)...); err != nil {
			return fmt.Errorf("%s: build %s: %w", impl.name, filepath.Base(path), err)
		}

		return nil
	}

	switch suite {
	case "workloads":
		for _, impl := range r.impls {
			path := filepath.Join(bin, impl.name+"-workloads.test")
			if err := build(impl, r.expDir, r.experimentArgs(impl, "./workloads/"), path); err != nil {
				return err
			}

			variants = append(variants, variant{name: impl.name, binaries: []binary{{path: path, dir: filepath.Join(r.expDir, "workloads")}}})
		}
	case "scope":
		// The prototype's scope, for the builds that have one.
		for _, impl := range r.impls {
			path := filepath.Join(bin, impl.name+"-scope.test")
			if err := build(impl, r.expDir, r.experimentArgs(impl, "./scope/"), path); err != nil {
				return err
			}

			variants = append(variants, variant{name: impl.name, binaries: []binary{{path: path, dir: filepath.Join(r.expDir, "scope")}}})
		}
	case "ferret", "ownership":
		packages := ferretBenchPackages
		if suite == "ownership" {
			packages = ownershipBenchPackages
		}

		// A package whose tests do not compile on a build has no benchmarks
		// there. It is recorded and left out for that build, and the other
		// packages still run. The forward-port needs this: its patch deletes
		// internals that two packages test from the inside.
		var unbuilt []string

		for _, impl := range r.impls {
			v := variant{name: impl.name}

			for _, pkg := range packages {
				path := filepath.Join(bin, impl.name+"-"+strings.ReplaceAll(pkg, "/", "_")+".test")
				if err := build(impl, r.checkout(impl), []string{"test", "./" + pkg}, path); err != nil {
					unbuilt = append(unbuilt, impl.name+"\t"+pkg+"\t"+firstCompileError(err.Error()))

					continue
				}

				v.binaries = append(v.binaries, binary{path: path, dir: filepath.Join(r.checkout(impl), pkg)})
			}

			if len(v.binaries) == 0 {
				return fmt.Errorf("%s: no package of the %s suite builds", impl.name, suite)
			}

			variants = append(variants, v)
		}

		if len(unbuilt) > 0 {
			text := "# Packages whose tests do not compile on a build; they have no samples for it\n" +
				"# build\tpackage\tfirst compile error\n" + strings.Join(unbuilt, "\n") + "\n"

			path := filepath.Join(r.outDir, fmt.Sprintf("bench-%s-unbuilt.txt", suite))
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				return err
			}

			fmt.Printf("%d packages do not build and are left out\n", len(unbuilt))
		}
	case "micro":
		path := filepath.Join(bin, "micro.test")
		if _, err := output(r.expDir, nil, "go", "test", "./micro/", "-c", "-o", path); err != nil {
			return err
		}

		variants = append(variants, variant{name: "all", binaries: []binary{{path: path, dir: filepath.Join(r.expDir, "micro")}}})
	default:
		return fmt.Errorf("unknown suite %q (workloads, ferret, micro, scope, ownership)", suite)
	}

	if len(variants) > 1 && variants[0].name == "i0" {
		variants = append(variants, variant{name: "i0-again", binaries: variants[0].binaries})
	}

	files := make(map[string]*os.File, len(variants))

	for _, v := range variants {
		f, err := os.Create(filepath.Join(r.outDir, fmt.Sprintf("bench-%s-%s.txt", suite, v.name)))
		if err != nil {
			return err
		}

		defer f.Close()

		files[v.name] = f
	}

	started := time.Now()

	// A benchmark that fails does not stop the suite: the binary still runs
	// its other benchmarks. Each failure is recorded once.
	failures := map[string]bool{}

	var gate loadGate

	for round := 0; round < r.rounds; round++ {
		for i := range variants {
			// Rotate the order so that no implementation always runs first.
			v := variants[(i+round)%len(variants)]

			for _, b := range v.binaries {
				args := []string{
					"-test.run=^$", "-test.bench=" + r.filter, "-test.benchmem",
					"-test.benchtime=" + r.benchtime, "-test.count=1", "-test.timeout=0",
				}

				if r.skip != "" {
					args = append(args, "-test.skip="+r.skip)
				}

				out, err := gate.run(r.maxLoad, v.name+" "+filepath.Base(b.path), func() (string, error) {
					return output(b.dir, nil, b.path, args...)
				})
				if errors.Is(err, errBusy) {
					return err
				}

				lines := benchLines(out)

				if err != nil {
					failed := failedBenchmarks(out)
					if lines == "" || len(failed) == 0 {
						return fmt.Errorf("%s: %s: %w\n%s", v.name, filepath.Base(b.path), err, tail(out))
					}

					for _, f := range failed {
						failures[v.name+"\t"+f] = true
					}
				}

				if _, err := files[v.name].WriteString(lines); err != nil {
					return err
				}
			}
		}

		fmt.Printf("round %d of %d done after %s\n", round+1, r.rounds, time.Since(started).Round(time.Second))
	}

	if r.maxLoad > 0 {
		text := fmt.Sprintf("# Load gate for the %s benchmarks\n"+
			"# A block is one run of one test binary. A block is discarded and repeated when the\n"+
			"# one-minute load average rose above %.1f while it ran, whatever it measured.\n"+
			"blocks kept: %d\nblocks discarded and repeated: %d\ntime spent waiting for the load to fall: %s\n"+
			"highest load average during a kept block: %.1f\n",
			suite, r.maxLoad, gate.kept, gate.discarded, gate.waited.Round(time.Second), gate.peakKept)

		if err := os.WriteFile(filepath.Join(r.outDir, fmt.Sprintf("bench-%s-gate.txt", suite)), []byte(text), 0o644); err != nil {
			return err
		}

		fmt.Printf("load gate: %d blocks kept, %d discarded, waited %s\n", gate.kept, gate.discarded, gate.waited.Round(time.Second))
	}

	if len(failures) > 0 {
		list := make([]string, 0, len(failures))
		for f := range failures {
			list = append(list, f)
		}

		sort.Strings(list)

		text := "# Benchmarks that failed; they have no samples for that implementation\n" + strings.Join(list, "\n") + "\n"

		path := filepath.Join(r.outDir, fmt.Sprintf("bench-%s-failures.txt", suite))
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}

		fmt.Printf("%d failing benchmarks recorded\n", len(list))
	}

	return nil
}

// errBusy reports that the machine did not stay quiet long enough.
var errBusy = errors.New("the load average stayed above -max-load")

// loadGate keeps benchmark samples that were taken on a busy machine out of
// the results. The rule looks only at the load average, never at what a
// block measured.
type loadGate struct {
	kept      int
	discarded int
	waited    time.Duration
	peakKept  float64
}

// run executes block once the machine is quiet, and again for as long as the
// load average rose above max while it ran. With max 0 it runs block once.
func (g *loadGate) run(max float64, name string, block func() (string, error)) (string, error) {
	if max <= 0 {
		return block()
	}

	const attempts = 40

	for attempt := 1; attempt <= attempts; attempt++ {
		start := time.Now()

		for loadAverage() > max {
			if time.Since(start) > 2*time.Hour {
				return "", fmt.Errorf("%s: %w", name, errBusy)
			}

			time.Sleep(5 * time.Second)
		}

		g.waited += time.Since(start)

		stop, peak := make(chan struct{}), make(chan float64, 1)

		go func() {
			highest := loadAverage()
			ticker := time.NewTicker(5 * time.Second)

			defer ticker.Stop()

			for {
				select {
				case <-stop:
					peak <- highest

					return
				case <-ticker.C:
					highest = math.Max(highest, loadAverage())
				}
			}
		}()

		out, err := block()

		close(stop)

		highest := math.Max(<-peak, loadAverage())
		if highest <= max {
			g.kept++
			g.peakKept = math.Max(g.peakKept, highest)

			return out, err
		}

		g.discarded++

		fmt.Printf("  discarded %s: the load average reached %.1f\n", name, highest)
	}

	return "", fmt.Errorf("%s: %w", name, errBusy)
}

// loadAverage returns the one-minute load average, or -1 when the platform
// does not offer it in a form this program reads.
func loadAverage() float64 {
	var text string

	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
		if err != nil {
			return -1
		}

		text = strings.Trim(strings.TrimSpace(string(out)), "{} ")
	default:
		data, err := os.ReadFile("/proc/loadavg")
		if err != nil {
			return -1
		}

		text = string(data)
	}

	fields := strings.Fields(text)
	if len(fields) == 0 {
		return -1
	}

	load, err := strconv.ParseFloat(strings.ReplaceAll(fields[0], ",", "."), 64)
	if err != nil {
		return -1
	}

	return load
}

// profiled are the resource-free workloads whose CPU profile is recorded.
var profiled = []string{"scalar-loop", "udf-calls", "host-calls-scalar"}

const (
	// benchmarkedCall matches the harness call that a workload benchmark
	// times: one run and the closing of its result.
	benchmarkedCall = `workloads\.\(\*Runner\)\.Run`

	// lifetimeCode matches everything a build does about resource lifetimes
	// on the way: the VM's register-write helpers, the baseline's tracking
	// structures, and the prototypes' scope.
	lifetimeCode = `writeBorrowedRegister|writeProducedRegister|copyRegister|clearRegister|` +
		`retireOwnership|decAliasAndMaybeDiscard|aliasOwnedValue|cleanupCurrentCells|` +
		`OwnedResources|AliasTracker|DeferredClosers|CloserSet|CanTrackValue|ResourceKeyOf|closerResourceKey|` +
		`runtime\.\(\*Scope\)|runtime\.Own|runtime\.Lease|runtime\.ScopeFrom|vm\.\(\*runContext\)`
)

// accounting matches the total that pprof prints for the samples it kept.
var accounting = regexp.MustCompile(`accounting for ([0-9.]+)(ms|s)?,`)

// focused returns the seconds of CPU samples whose stack contains a function
// matching pattern.
func focused(dir, binary, raw, pattern string) (float64, error) {
	out, err := output(dir, nil, "go", "tool", "pprof", "-top", "-nodecount=100000", "-nodefraction=0",
		"-edgefraction=0", "-focus="+pattern, binary, raw)
	if err != nil {
		return 0, err
	}

	m := accounting.FindStringSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("pprof: no total in output:\n%s", tail(out))
	}

	seconds, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, err
	}

	if m[2] == "ms" {
		seconds /= 1000
	}

	return seconds, nil
}

// profile records where the time goes in three resource-free workloads, at
// the VM level, for every implementation. It writes the flat profile as text;
// the binary profiles stay in the work directory.
func (r *runner) profile() error {
	bin := filepath.Join(r.workDir, "bin")
	prof := filepath.Join(r.workDir, "prof")

	for _, dir := range []string{bin, prof} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	for _, impl := range r.impls {
		binary := filepath.Join(bin, impl.name+"-workloads.test")

		if _, err := output(r.expDir, nil, "go", append(r.experimentArgs(impl, "./workloads/"), "-c", "-o", binary)...); err != nil {
			return fmt.Errorf("%s: build: %w", impl.name, err)
		}

		for _, workload := range profiled {
			raw := filepath.Join(prof, impl.name+"-"+workload+".prof")

			run, err := output(filepath.Join(r.expDir, "workloads"), nil, binary,
				"-test.run=^$", "-test.bench=^BenchmarkFree$/^vm$/^"+workload+"$",
				"-test.benchtime=3s", "-test.count=1", "-test.cpuprofile="+raw)
			if err != nil {
				return fmt.Errorf("%s: %s: %w\n%s", impl.name, workload, err, tail(run))
			}

			top, err := output(r.expDir, nil, "go", "tool", "pprof", "-top", "-nodecount=45", binary, raw)
			if err != nil {
				return fmt.Errorf("%s: %s: pprof: %w", impl.name, workload, err)
			}

			call, err := focused(r.expDir, binary, raw, benchmarkedCall)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", impl.name, workload, err)
			}

			lifetime, err := focused(r.expDir, binary, raw, lifetimeCode)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", impl.name, workload, err)
			}

			share := 0.0
			if call > 0 {
				share = 100 * lifetime / call
			}

			text := fmt.Sprintf("# CPU profile of BenchmarkFree/vm/%s on %s\n"+
				"# samples inside the benchmarked call: %.2fs\n"+
				"# of those, inside register-write helpers and lifetime code: %.2fs (%.1f%%)\n%s%s",
				workload, impl.label, call, lifetime, share, benchLines(run), withoutLine(r.scrub(impl, top), "Time: "))

			fmt.Printf("%-3s %-18s call %.2fs lifetime %.2fs (%.1f%%)\n", impl.name, workload, call, lifetime, share)

			path := filepath.Join(r.outDir, fmt.Sprintf("profile-%s-%s.txt", impl.name, workload))
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				return err
			}
		}

		fmt.Printf("%-3s profiles written\n", impl.name)
	}

	return nil
}

// env writes the environment record next to the results.
func (r *runner) env() error {
	var b strings.Builder

	fmt.Fprintf(&b, "date: %s\n", time.Now().UTC().Format("2006-01-02"))
	fmt.Fprintf(&b, "baseline: %s\n", baseline)
	fmt.Fprintf(&b, "go: %s\n", runtime.Version())
	fmt.Fprintf(&b, "os/arch: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "logical cpus: %d\n", runtime.NumCPU())

	for _, probe := range [][]string{
		{"sysctl", "-n", "machdep.cpu.brand_string"},
		{"sysctl", "-n", "hw.perflevel0.physicalcpu"},
		{"sysctl", "-n", "hw.perflevel1.physicalcpu"},
		{"sysctl", "-n", "hw.memsize"},
		{"sysctl", "-n", "vm.loadavg"},
		{"sw_vers", "-productVersion"},
		{"uname", "-sr"},
	} {
		if out, err := output("", nil, probe[0], probe[1:]...); err == nil {
			fmt.Fprintf(&b, "%s: %s\n", strings.Join(probe, " "), strings.TrimSpace(out))
		}
	}

	if err := os.MkdirAll(r.outDir, 0o755); err != nil {
		return err
	}

	fmt.Print(b.String())

	return os.WriteFile(filepath.Join(r.outDir, "environment.txt"), []byte(b.String()), 0o644)
}

func output(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, tail(string(out)))
	}

	return string(out), nil
}

// firstCompileError returns the first line of a failed build that names a
// source position, or the first line when there is none. Positions are
// relative to the module, so the line carries no local path.
func firstCompileError(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")

	for _, line := range lines {
		if strings.Contains(line, ".go:") && !strings.HasPrefix(line, "go ") {
			return strings.TrimSpace(line)
		}
	}

	return "the test binary does not build"
}

// benchLines keeps the lines benchstat reads.
func benchLines(out string) string {
	var b strings.Builder

	for _, line := range strings.Split(out, "\n") {
		for _, prefix := range []string{"goos:", "goarch:", "pkg:", "cpu:", "Benchmark"} {
			if strings.HasPrefix(line, prefix) {
				b.WriteString(line + "\n")

				break
			}
		}
	}

	return b.String()
}

// failedBenchmarks returns each failed benchmark with its first message.
func failedBenchmarks(out string) []string {
	var failed []string

	lines := strings.Split(out, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "--- FAIL: ") {
			continue
		}

		entry := strings.Fields(line)[2]
		if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "    ") {
			entry += "\t" + strings.TrimSpace(lines[i+1])
		}

		failed = append(failed, entry)
	}

	return failed
}

// extract returns the text after marker on every line that carries it.
func extract(out, marker string) string {
	var b strings.Builder

	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, marker); i >= 0 {
			b.WriteString(line[i+len(marker):] + "\n")
		}
	}

	return b.String()
}

func tail(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) > 25 {
		lines = lines[len(lines)-25:]
	}

	return strings.Join(lines, "\n")
}
