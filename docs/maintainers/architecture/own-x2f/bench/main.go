// Command bench installs a single fixture suite in the disposable exports,
// validates physical work, and schedules fresh-process paired runs.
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

var arms = []string{"X", "F", "N", "B0", "dup"}

func main() {
	if len(os.Args) < 3 {
		panic("usage: go run ./bench WORK build [X F N B0] | run [60ms] | focus WORKLOAD TIME REF | analyze")
	}
	root, err := filepath.Abs(os.Args[1])
	must(err)
	switch os.Args[2] {
	case "analyze":
		analyze(os.Stdin, os.Stdout)
	case "build":
		host()
		selected := os.Args[3:]
		if len(selected) == 0 {
			selected = arms[:len(arms)-1]
		}
		for _, id := range selected {
			build(root, id)
		}
	case "run", "focus":
		host()
		ids, selector := arms, "."
		duration := "60ms"
		if os.Args[2] == "focus" {
			if len(os.Args) != 6 {
				panic("focus expects WORKLOAD TIME REF")
			}
			row, ref := os.Args[3], os.Args[5]
			ids = focused(row, ref)
			group, name, _ := strings.Cut(row, "/")
			selector = "^Benchmark" + group + "$/^" + name + "$"
			duration = os.Args[4]
			fmt.Println("focus", row, ref)
		} else if len(os.Args) > 3 {
			duration = os.Args[3]
		}
		d, err := time.ParseDuration(duration)
		must(err)
		if d <= 0 {
			panic("nonpositive duration")
		}
		fmt.Println("duration", d, "rounds", rounds)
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
				invoke(filepath.Join(root, tree(id)), executable(root, id), options(duration, selector)...)
			}
		}
	default:
		panic("unknown command")
	}
}

func build(w, id string) {
	files := []string{"common"}
	var tags string
	switch id {
	case "X":
		files = append(files, "ordinary", "x2f", "candidate", "private")
	case "N":
		files = append(files, "ordinary", "x2f")
	case "F":
		files = append(files, "ordinary", "fable", "private")
		tags = "ownx2d_managed,ownx2d_stripped"
	case "B0":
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
		data := read(filepath.Join("bench/testdata", filename))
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
		invoke(root, "go", "test", "-tags="+tags, "-c", "-o", bin, "./pkg/x2fbench")
		hash := digest(bin)
		fmt.Println("binary", id, hash)
		opts := options("2x", ".")
		if audit {
			opts = append(opts, "-test.v")
		}
		out := invoke(root, bin, opts...)
		for _, row := range inventory(id) {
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
	must(os.Setenv("OWNX2D_SCOPE", "s3"))
	fmt.Println("host", runtime.GOOS, runtime.GOARCH, runtime.Version(), "logical CPUs", runtime.NumCPU())
	for _, key := range []string{"GOMAXPROCS", "GOGC", "GOWORK", "GOTOOLCHAIN", "GOFLAGS", "CGO_ENABLED", "OWNX2D_SCOPE"} {
		fmt.Printf("%s=%s\n", key, os.Getenv(key))
	}
}

func options(duration, selector string) []string {
	return []string{"-test.run=^$", "-test.bench=" + selector, "-test.benchmem", "-test.benchtime=" + duration, "-test.cpu=2", "-test.count=1", "-test.timeout=120s"}
}

func focused(row, ref string) []string {
	if !slices.Contains(arms[1:len(arms)-1], ref) || !slices.Contains(inventory(ref), row) {
		panic("unsupported focused comparison")
	}
	return []string{"X", ref, "dup"}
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
		return "X"
	}
	return id
}

func executable(w, id string) string { return filepath.Join(w, "x2f-"+tree(id)+".test") }
func digest(path string) string      { return fmt.Sprintf("%x", sha256.Sum256(read(path))) }
func read(path string) []byte        { b, err := os.ReadFile(path); must(err); return b }
func must(err error) {
	if err != nil {
		panic(err)
	}
}
