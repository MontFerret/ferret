// Command bench installs X2f's unchanged fixture suite in the disposable
// exports, validates physical work, and schedules fresh-process paired runs.
// It generalizes the pinned X2f driver to the X2g arms.
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	rounds   = 16
	fixtures = "x2f-src/docs/maintainers/architecture/own-x2f/bench/testdata"
)

// Trees that can be built. NX is X2f's own N export.
var trees = map[string]string{"X": "X", "R": "R", "G": "G", "NX": "N", "NG": "NG", "B0": "B0"}

const usage = "usage: go run ./bench WORK build ARM... | run TIME ARM... | focus WORKLOAD TIME ARM... | analyze PAIR...\n" +
	"ARM is X, R, G, NX, NG, B0 or dup=ARM; PAIR is CANDIDATE/REFERENCE"

func main() {
	if len(os.Args) < 3 {
		panic(usage)
	}
	root, err := filepath.Abs(os.Args[1])
	must(err)
	switch os.Args[2] {
	case "analyze":
		analyze(os.Stdin, os.Stdout, os.Args[3:])
	case "build":
		host()
		for _, id := range os.Args[3:] {
			build(root, id)
		}
	case "run", "focus":
		args := os.Args[3:]
		row := ""
		if os.Args[2] == "focus" {
			row, args = args[0], args[1:]
		}
		duration, ids := args[0], args[1:]
		d, err := time.ParseDuration(duration)
		must(err)
		if d <= 0 || len(ids) < 2 {
			panic(usage)
		}
		host()
		if row != "" {
			fmt.Println("focus", row)
		}
		fmt.Println("arms", strings.Join(ids, " "))
		fmt.Println("duration", d, "rounds", rounds)
		for _, id := range ids {
			if row != "" && !slices.Contains(inventory(id), row) {
				panic("workload " + row + " is not linked in " + id)
			}
			path := executable(root, id)
			sum := digest(path)
			if string(read(path+".sha256")) != sum {
				panic("binary drift: " + id)
			}
			fmt.Println("binary", id, sum)
		}
		for r := 1; r <= rounds; r++ {
			fmt.Println("load", load())
			for i, id := range order(r, ids) {
				fmt.Println("round", r, "arm", i+1, id, time.Now().UTC().Format(time.RFC3339Nano))
				invoke(filepath.Join(root, tree(id)), executable(root, id), options(duration, selector(id, row))...)
			}
		}
	default:
		panic(usage)
	}
}

func build(w, id string) {
	files := []string{"common"}
	switch id {
	case "X", "R", "G":
		files = append(files, "ordinary", "x2f", "candidate", "private")
	case "NX", "NG":
		files = append(files, "ordinary", "x2f")
	case "B0":
	default:
		panic("invalid build " + id)
	}
	root := filepath.Join(w, tree(id))
	dir := filepath.Join(root, "pkg/x2fbench")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		panic(err)
	}
	must(os.MkdirAll(dir, 0755))
	must(os.WriteFile(executable(w, id)+".sha256", nil, 0644))
	fmt.Println("build", id)
	for _, name := range files {
		filename := name + "_test.go"
		data := read(filepath.Join(w, fixtures, filename))
		fmt.Printf("%s %x\n", filename, sha256.Sum256(data))
		must(os.WriteFile(filepath.Join(dir, filename), data, 0644))
	}
	entries, err := os.ReadDir(dir)
	must(err)
	for _, entry := range entries {
		if entry.Name() != "audit_test.go" && !slices.Contains(files, strings.TrimSuffix(entry.Name(), "_test.go")) {
			panic("unexpected stale source in " + dir + ": " + entry.Name())
		}
	}
	for _, audit := range []bool{true, false} {
		fmt.Println("audit", audit)
		src := fmt.Sprintf("package measure\n\nconst audit = %t\n", audit)
		must(os.WriteFile(filepath.Join(dir, "audit_test.go"), []byte(src), 0644))
		bin := executable(w, id)
		if audit {
			bin += ".audit"
		}
		invoke(root, "go", "test", "-c", "-o", bin, "./pkg/x2fbench")
		hash := digest(bin)
		fmt.Println("binary", id, hash)
		opts := options("2x", ".")
		if audit {
			opts = append(opts, "-test.v")
		}
		out := invoke(root, bin, opts...)
		// The full fixture inventory is preflighted even where a campaign
		// later times only part of it.
		for _, row := range linked(id) {
			if strings.Count(out, "Benchmark"+row+"-2") != 1 {
				panic("missing or duplicate preflight row: " + row)
			}
		}
		if !audit {
			must(os.WriteFile(bin+".sha256", []byte(hash), 0644))
		}
	}
}

func invoke(dir, command string, args ...string) string {
	fmt.Println("exec", dir, command, strings.Join(args, " "))
	c := exec.Command(command, args...)
	c.Dir = dir
	var out bytes.Buffer
	c.Stdout = io.MultiWriter(os.Stdout, &out)
	c.Stderr = c.Stdout
	must(c.Run())
	return out.String()
}

func host() {
	fmt.Println("host", runtime.GOOS, runtime.GOARCH, runtime.Version(), "logical CPUs", runtime.NumCPU())
	for _, key := range []string{"GOMAXPROCS", "GOGC", "GOWORK", "GOTOOLCHAIN", "GOFLAGS", "CGO_ENABLED"} {
		fmt.Printf("%s=%s\n", key, os.Getenv(key))
	}
}

// load reports the host load average. There is no CPU affinity on macOS, so
// this is the only contemporaneous record of competing work.
func load() string {
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		return strings.TrimSpace(string(b))
	}
	b, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return "unavailable"
	}
	return strings.TrimSpace(string(b))
}

func options(duration, selector string) []string {
	return []string{"-test.run=^$", "-test.bench=" + selector, "-test.benchmem", "-test.benchtime=" + duration, "-test.cpu=2", "-test.count=1", "-test.timeout=300s"}
}

// selector times only the rows the analyzer expects from an arm.
func selector(id, row string) string {
	if row != "" {
		group, name, _ := strings.Cut(row, "/")
		return "^Benchmark" + group + "$/^" + name + "$"
	}
	if base(id) == "B0" {
		return "^Benchmark(VM|Engine)$/^(constant|reuse|fresh)$"
	}
	return "."
}

func order(round int, arms []string) []string {
	k := ((round - 1) / 2) % len(arms)
	ids := append(slices.Clone(arms[k:]), arms[:k]...)
	if round%2 == 0 {
		slices.Reverse(ids)
	}
	return ids
}

// base resolves a duplicate arm to the arm whose executable it reruns.
func base(id string) string {
	if of, ok := strings.CutPrefix(id, "dup="); ok {
		id = of
	}
	if _, ok := trees[id]; !ok {
		panic("unknown arm " + id)
	}
	return id
}
func tree(id string) string          { return trees[base(id)] }
func executable(w, id string) string { return filepath.Join(w, "x2g-"+base(id)+".test") }
func digest(path string) string      { return fmt.Sprintf("%x", sha256.Sum256(read(path))) }
func read(path string) []byte        { b, err := os.ReadFile(path); must(err); return b }
func must(err error) {
	if err != nil {
		panic(err)
	}
}
