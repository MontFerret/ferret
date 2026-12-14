// Command bench adapts OWN.X2f's runner to three complete implementations and
// two acquisition-free controls. All fixtures come from the pinned X2f export.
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

const rounds = 16

var arms = []string{"X", "G", "R", "N-X", "N-G", "dup"}

func main() {
	if len(os.Args) < 3 {
		panic("usage: go run ./bench WORK build [X G R N-X N-G] | run 150ms [no-R] | focus WORKLOAD TIME [no-R] | analyze")
	}

	root, err := filepath.Abs(os.Args[1])
	must(err)

	args := os.Args[3:]
	switch os.Args[2] {
	case "analyze":
		analyze(os.Stdin, os.Stdout)
	case "build":
		host()
		if len(args) == 0 {
			args = arms[:len(arms)-1]
		}

		for _, id := range args {
			build(root, id)
		}
	case "run", "focus":
		host()
		row := "all"
		if os.Args[2] == "focus" {
			if len(args) < 2 || args[0] == "all" {
				panic("focus requires a single workload and duration")
			}

			row, args = args[0], args[1:]
		}

		if len(args) == 0 || len(args) > 2 || len(args) == 2 && args[1] != "no-R" {
			panic("expected duration [no-R]")
		}

		stage := "with-R"
		if len(args) == 2 {
			stage = "no-R"
		}

		run(root, row, stage, args[0])
	default:
		panic("unknown command")
	}
}

func run(root, row, stage, duration string) {
	ids := selection(row, stage, duration)
	fmt.Println("campaign", row, stage, duration, rounds)

	for _, id := range ids {
		path := executable(root, id)
		sum := digest(path)
		if string(read(path+".sha256")) != sum {
			panic("binary drift: " + id)
		}

		fmt.Println("binary", id, sum)
	}

	for r := 1; r <= rounds; r++ {
		if b, err := os.ReadFile("/proc/loadavg"); err == nil {
			fmt.Print("load ", string(b))
		}

		for i, id := range order(r, ids) {
			fmt.Println("round", r, "arm", i+1, id, time.Now().UTC().Format(time.RFC3339Nano))
			invoke(filepath.Join(root, tree(id)), executable(root, id), options(duration, selector(id, row))...)
		}
	}
}

func build(w, id string) {
	files := []string{"common", "ordinary", "x2f"}
	switch id {
	case "X", "G", "R":
		files = append(files, "candidate", "private")
	case "N-X", "N-G":
		// No resource-producing benchmark is linked into either control.
	default:
		panic("invalid build " + id)
	}

	root := filepath.Join(w, id)
	dir := filepath.Join(root, "pkg/x2fbench")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		panic(err)
	}

	must(os.MkdirAll(dir, 0755))
	must(os.WriteFile(executable(w, id)+".sha256", nil, 0644))
	fmt.Println("build", id)

	for _, name := range files {
		filename := name + "_test.go"
		data := read(filepath.Join(w, "../history/docs/maintainers/architecture/own-x2f/bench/testdata", filename))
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

		opts := options("2x", selector(id, "all"))
		if audit {
			opts = append(opts, "-test.v")
		}

		out := invoke(root, bin, opts...)
		preflight(out, inventory(id, "all"))

		if !audit {
			must(os.WriteFile(bin+".sha256", []byte(hash), 0644))
		}
	}
}

func preflight(out string, rows []string) {
	seen := make(map[string]bool)

	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}

		name := strings.TrimSuffix(strings.TrimPrefix(fields[0], "Benchmark"), "-2")
		if !slices.Contains(rows, name) || seen[name] || fields[1] != "2" || !strings.HasSuffix(fields[0], "-2") {
			panic("invalid preflight row: " + line)
		}

		seen[name] = true
	}

	if len(seen) != len(rows) {
		panic(fmt.Sprintf("incomplete preflight: got %v want %v", seen, rows))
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

	for _, key := range []string{"GOMAXPROCS", "GOGC", "GOWORK", "GOTOOLCHAIN", "GOFLAGS", "CGO_ENABLED", "GOEXPERIMENT"} {
		fmt.Printf("%s=%s\n", key, os.Getenv(key))
	}
}

func options(duration, selector string) []string {
	return []string{"-test.run=^$", "-test.bench=" + selector, "-test.benchmem", "-test.benchtime=" + duration, "-test.cpu=2", "-test.count=1", "-test.timeout=120s"}
}

func selection(row, stage, duration string) []string {
	d, err := time.ParseDuration(duration)
	if err != nil || d <= 0 || (stage != "with-R" && stage != "no-R") {
		panic("invalid campaign configuration")
	}

	if row != "all" && !slices.Contains(inventory("G", "all"), row) {
		panic("unknown workload " + row)
	}

	var ids []string
	for _, id := range arms {
		if id == "R" && stage == "no-R" {
			continue
		}

		if row == "all" || slices.Contains(inventory(id, "all"), row) {
			ids = append(ids, id)
		}
	}

	return ids
}

// The selected subbenchmark names are unique across groups. Preflight checks
// both regexp levels against the separate inventory before any timing.
func selector(id, row string) string {
	if row != "all" {
		group, name, _ := strings.Cut(row, "/")

		return "^Benchmark" + group + "$/^" + name + "$"
	}

	switch id {
	case "N-X", "N-G":
		return "^Benchmark(VM|Count|Reverse)$/^(nested17|scan8|borrow8|host2)$"
	case "R":
		return "^Benchmark(VM|Engine|Count|Reverse|Cursor)$/^(constant|nested17|reuse|fresh|scan8|borrow8|host2|eagerFirst)$"
	default:
		return "."
	}
}

func order(round int, arms []string) []string {
	k := ((round - 1) / 2) % len(arms)
	ids := append(slices.Clone(arms[k:]), arms[:k]...)
	if round%2 == 0 {
		slices.Reverse(ids)
	}

	return ids
}

func tree(id string) string {
	if id == "dup" {
		return "G"
	}

	return id
}

func executable(w, id string) string { return filepath.Join(w, "x2g-"+tree(id)+".test") }
func digest(path string) string      { return fmt.Sprintf("%x", sha256.Sum256(read(path))) }

func read(path string) []byte {
	b, err := os.ReadFile(path)
	must(err)

	return b
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
