// Run from any directory with a new output path and label=archive pairs.
// Each build adds an isolated test package through a Go overlay.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const trials = 5

func main() {
	if len(os.Args) < 3 {
		panic("run.go OUT label=archive [...]")
	}

	out, err := filepath.Abs(os.Args[1])
	check(err)
	check(os.Mkdir(out, 0755))
	_, source, _, _ := runtime.Caller(0)
	here := filepath.Dir(source)

	for _, pair := range os.Args[2:] {
		mode, path, ok := strings.Cut(pair, "=")
		if !ok || path == "" {
			panic(pair)
		}

		src, err := filepath.Abs(path)
		check(err)
		stage := filepath.Join(out, mode)
		overlay := buildOverlay(here, src, mode)
		check(os.Mkdir(stage, 0755))
		settings := filepath.Join(stage, "overlay.json")
		check(os.WriteFile(settings, overlay, 0644))
		bin := filepath.Join(stage, "heap.test")
		command(src, "", "go", "test", "-overlay", settings, "-c", "-o", bin, "./pkg")
		sample(stage, bin, mode)
		profile(stage, bin, mode)
		fmt.Println("verified", mode)
	}
}

func buildOverlay(here, src, mode string) []byte {
	files := map[string]string{}
	add := func(names ...string) {
		for _, n := range names {
			file := n + "_test.go"
			files[filepath.Join(src, "pkg", file)] = filepath.Join(here, file)
		}
	}
	add("common")

	switch mode {
	case "march":
		add("march")
		files[filepath.Join(src, "pkg/vm/xa1_clear.go")] = filepath.Join(here, "clear.go.txt")
	case "base", "main":
		add("modern", "baseline")
	case "feature":
		add("modern", "diagnostic", "feature")
	case "A", "B", "C":
		add("modern", "diagnostic", "candidate")
		files[filepath.Join(src, "pkg/vm/xa1_scope.go")] = filepath.Join(here, "scope.go.txt")
		files[filepath.Join(src, "pkg/internal/ownership/xa1_cancel.go")] = filepath.Join(here, "cancel.go.txt")
	default:
		panic(mode)
	}

	out, err := json.Marshal(map[string]any{"Replace": files})
	check(err)

	return out
}

func sample(stage, bin, mode string) {
	var raw, summary strings.Builder
	raw.WriteString("trial\tcase\tphase\tHeapAlloc\tHeapObjects\tHeapInuse\tHeapSys\tHeapReleased\tobserved\tlive\tcalls\tsettled\n")
	summary.WriteString("case\tphase\tmedian_heap_delta_B\tmin_B\tmax_B\tmin_live\tmax_live\n")
	rows := map[string][][2]int{}
	var order []string

	for trial := 1; trial <= trials; trial++ {
		result := command(stage, "", bin, "-test.v", "-test.run", "^TestRoots$")
		if !strings.Contains(result, "--- PASS: TestRoots") {
			panic(result)
		}

		for line := range strings.SplitSeq(result, "\n") {
			data, found := strings.CutPrefix(line, "HEAP\t")
			if !found {
				continue
			}

			fmt.Fprintf(&raw, "%d\t%s\n", trial, data)
			fields := strings.Split(data, "\t")
			key := strings.Join(fields[:2], "\t")
			if len(rows[key]) == 0 {
				order = append(order, key)
			}

			if len(rows[key]) != trial-1 || len(fields) != 11 {
				panic(line)
			}

			delta, err := strconv.Atoi(fields[2])
			check(err)
			live, err := strconv.Atoi(fields[8])
			check(err)
			rows[key] = append(rows[key], [2]int{delta, live})
		}
	}

	if len(order) == 0 {
		panic(mode)
	}

	for _, key := range order {
		if len(rows[key]) != trials {
			panic(key)
		}

		var deltas, live []int
		for _, r := range rows[key] {
			deltas = append(deltas, r[0])
			live = append(live, r[1])
		}

		slices.Sort(deltas)
		fmt.Fprintf(&summary, "%s\t%d\t%d\t%d\t%d\t%d\n", key, deltas[trials/2], slices.Min(deltas), slices.Max(deltas), slices.Min(live), slices.Max(live))
	}

	write(stage, mode+".tsv", raw.String())
	write(stage, mode+".summary.tsv", summary.String())
}

func profile(stage, bin, mode string) {
	command(stage, stage, bin, "-test.v", "-test.memprofilerate=4096", "-test.run", "^TestRoots$")
	var report strings.Builder
	picks := []string{"result-open", "result-idle"}
	if mode == "march" {
		picks = append(picks, "original-clear-registers")
	} else {
		picks = append(picks, "binding-idle", "context-idle")
	}

	if mode == "feature" || len(mode) == 1 {
		picks = append(picks, "errors-8192-open", "errors-8192-closed")
	}

	if len(mode) == 1 {
		picks = append(picks, "published-open", "published-closed")
	}

	if mode == "B" || mode == "C" {
		picks = append(picks, "expired-idle", "expired-clear-parent")
	}

	for _, pick := range picks {
		for _, metric := range []string{"inuse_space", "inuse_objects"} {
			fmt.Fprintf(&report, "[%s %s]\n", pick, metric)
			top := command(stage, "", "go", "tool", "pprof", "-top", "-nodecount=5", "-sample_index="+metric, bin, pick+".pprof")
			for line := range strings.SplitSeq(top, "\n") {
				if line == "" || strings.HasPrefix(line, "Build ID:") || strings.HasPrefix(line, "Time:") || strings.HasPrefix(line, "File:") {
					continue
				}

				fmt.Fprintln(&report, strings.TrimRight(line, " \t"))
			}
		}
	}

	write(stage, mode+".profile.txt", report.String())
}

func write(stage, name, body string) {
	check(os.WriteFile(filepath.Join(stage, name), []byte(body), 0644))
}

func command(dir, profile, name string, args ...string) string {
	c := exec.Command(name, args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "X1A1_PROFILE="+profile)

	raw, err := c.CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("%s %v\n%s", c.String(), err, raw))
	}

	return string(raw)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
