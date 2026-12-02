package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/perf/benchfmt"
)

type suiteConfig struct {
	makefile  string
	benchTime string
	timeout   string
	packages  []string
}

// Read the scheduled revision's Make configuration even when measuring an older checkout.
func readSuiteConfig(ctx context.Context, policyFile, suite string) (suiteConfig, error) {
	file, err := filepath.Abs(filepath.Join(filepath.Dir(policyFile), "..", "Makefile"))
	if err != nil {
		return suiteConfig{}, err
	}
	var output bytes.Buffer
	if err := runCmd(ctx, filepath.Dir(file), &output, "make", "-s", "-f", file, "bench-config-"+suite); err != nil {
		return suiteConfig{}, err
	}
	fields := strings.Fields(output.String())
	if len(fields) < 3 {
		return suiteConfig{}, fmt.Errorf("invalid Make configuration for %s", suite)
	}
	for _, value := range fields[:2] {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return suiteConfig{}, fmt.Errorf("invalid benchmark duration %q", value)
		}
	}
	return suiteConfig{makefile: file, benchTime: fields[0], timeout: fields[1], packages: fields[2:]}, nil
}

func currentEnvironment(ctx context.Context, root string, p policy) (environment, error) {
	var output bytes.Buffer
	if err := runCmd(ctx, root, &output, "go", "env", "-json", "GOVERSION", "GOOS", "GOARCH", "GOAMD64", "GOFLAGS", "GOEXPERIMENT"); err != nil {
		return environment{}, err
	}

	var config map[string]string
	if err := json.Unmarshal(output.Bytes(), &config); err != nil {
		return environment{}, err
	}

	cpu := runtime.GOARCH
	if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			key, value, _ := strings.Cut(line, ":")
			if strings.TrimSpace(key) == "model name" {
				cpu = strings.TrimSpace(value)

				break
			}
		}
	}

	image := os.Getenv("ImageOS")
	if image == "" {
		image = "local"
	}

	// Record the settings that can change measured code or test scheduling.
	settings := fmt.Sprintf("cgo=0; goamd64=%s; goflags=%s; goexperiment=%s; benchtime=%s; timeout=%s; benchmem=true; count=1",
		config["GOAMD64"], config["GOFLAGS"], config["GOEXPERIMENT"], p.config.benchTime, p.config.timeout)

	return environment{
		Go: config["GOVERSION"], OS: config["GOOS"], Arch: config["GOARCH"], CPU: cpu,
		CPUs: runtime.NumCPU(), Procs: runtime.GOMAXPROCS(0), Image: image,
		BenchTime: p.config.benchTime, Timeout: p.config.timeout, ImageVersion: os.Getenv("ImageVersion"), Settings: settings, Epoch: p.Epoch,
	}, nil
}

func collect(ctx context.Context, root, output string, m *measurement, p policy, w workloads) error {
	m.Rows = make(map[string]series)
	for sample := 1; sample <= m.Samples; sample++ {
		dir := filepath.Join(output, fmt.Sprintf("benchmark-output-main-%s-%d", m.Suite, sample))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}

		filename := filepath.Join(dir, "benchmark-"+m.Suite+"-output.txt")
		if err := runSample(ctx, root, filename, m.Suite, p, w); err != nil {
			return fmt.Errorf("%s sample %d failed: %w", m.Suite, sample, err)
		}

		rows, err := parseFile(filename, "", w)
		if err != nil {
			return fmt.Errorf("%s sample %d: %w", m.Suite, sample, err)
		}

		if err := validateInventory(w, p, rows); err != nil {
			return fmt.Errorf("%s sample %d: %w", m.Suite, sample, err)
		}

		if err := m.addSample(rows, sample); err != nil {
			return fmt.Errorf("%s sample %d: %w", m.Suite, sample, err)
		}
	}

	return nil
}

func validateInventory(w workloads, p policy, rows map[string]series) error {
	found := make(map[string]bool)
	for _, row := range rows {
		if p.disabled(row) {
			return fmt.Errorf("disabled benchmark executed: %s", row.key())
		}
		found[row.Package+"#"+row.Family] = true
	}
	for _, pkg := range w.Packages {
		for _, family := range pkg.enabled(p) {
			if !found[pkg.ImportPath+"#"+family] {
				return fmt.Errorf("missing benchmark family %s#%s", pkg.ImportPath, family)
			}
		}
	}
	return nil
}

func runSample(ctx context.Context, root, filename, suite string, p policy, w workloads) error {
	raw, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer raw.Close()

	args := []string{"-f", p.config.makefile, "bench-" + suite, "BENCH_COUNT=1", "BENCH_TIMEOUT=" + p.config.timeout, "BENCH_TIME=" + p.config.benchTime}
	if !w.hasDisabled(p) {
		return runCmd(ctx, root, raw, "make", args...)
	}

	for _, name := range slices.Sorted(maps.Keys(w.Packages)) {
		pkg := w.Packages[name]
		names := pkg.enabled(p)
		if len(names) == 0 {
			continue
		}

		filter := "^(" + strings.Join(names, "|") + ")$"
		if err := runCmd(ctx, root, raw, "make", append(slices.Clone(args), "BENCH_PACKAGES="+name, "BENCH_FILTER="+strings.ReplaceAll(filter, "$", "$$"))...); err != nil {
			return err
		}
	}

	return nil
}

func parseFile(filename, pkg string, w workloads) (map[string]series, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return parseSample(f, filename, pkg, w)
}

func parseSample(input io.Reader, name, fixedPackage string, w workloads) (map[string]series, error) {
	reader := benchfmt.NewReader(input, name)
	rows := make(map[string]series)

	for reader.Scan() {
		switch result := reader.Result().(type) {
		case *benchfmt.SyntaxError:
			return nil, result
		case *benchfmt.Result:
			pkg := result.GetConfig("pkg")
			if fixedPackage != "" {
				pkg = fixedPackage
			}

			base, parts := result.Name.Parts()
			family := "Benchmark" + string(base)
			fullName := family
			for _, part := range parts {
				if len(part) > 0 && part[0] == '/' {
					fullName += string(part)
				}
			}

			method := w.Packages[pkg].Families[family]
			if method == "" {
				return nil, fmt.Errorf("benchmark %s/%s missing from source inventory", pkg, fullName)
			}

			row := series{
				Package: pkg, Name: fullName, Family: family, Method: method,
				Values: make(map[string][]float64), Iterations: []int{result.Iters},
			}
			for _, v := range result.Values {
				unit, value := v.Unit, v.Value
				if v.OrigUnit != "" {
					unit, value = v.OrigUnit, v.OrigValue
				}

				if unit == "sec/op" {
					unit, value = "ns/op", value*1e9
				}

				if row.Values[unit] != nil || math.IsNaN(value) || math.IsInf(value, 0) || (isMetric(unit) && value < 0) {
					return nil, fmt.Errorf("invalid %s result for %s", unit, row.key())
				}

				row.Values[unit] = []float64{value}
			}

			if len(row.Values) == 0 || rows[row.key()].Name != "" || result.Iters < 1 {
				return nil, fmt.Errorf("empty or duplicate benchmark result for %s", row.key())
			}

			rows[row.key()] = row
		}
	}

	if err := reader.Err(); err != nil {
		return nil, err
	}

	if len(rows) == 0 {
		return nil, fmt.Errorf("no benchmark measurements in %s", name)
	}

	return rows, nil
}

func (m *measurement) addSample(rows map[string]series, sample int) error {
	if sample == 1 {
		m.Rows = rows

		return nil
	}

	if len(rows) != len(m.Rows) {
		return fmt.Errorf("inconsistent benchmark inventory: first sample contains %d rows, this sample contains %d", len(m.Rows), len(rows))
	}

	for id, row := range rows {
		prior, found := m.Rows[id]
		if !found || len(prior.Values) != len(row.Values) {
			return fmt.Errorf("inconsistent benchmark or metrics for %s", id)
		}

		for metric, values := range row.Values {
			if prior.Values[metric] == nil {
				return fmt.Errorf("inconsistent %s for %s", metric, id)
			}

			prior.Values[metric] = append(prior.Values[metric], values[0])
		}

		prior.Iterations = append(prior.Iterations, row.Iterations[0])
		m.Rows[id] = prior
	}

	return nil
}

func runCmd(ctx context.Context, dir string, output io.Writer, command string, args ...string) error {
	cmd := exec.CommandContext(ctx, command, args...)
	// A timed-out make or compiler must not leave workers running during another sample.
	cancelProcessTree(cmd)
	cmd.Dir = dir
	cmd.Stdout = output
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOMAXPROCS="+strconv.Itoa(runtime.GOMAXPROCS(0)))
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", command, strings.Join(args, " "), err)
	}

	return nil
}

func exactFilter(name string) string {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}

	return strings.Join(parts, "/")
}
