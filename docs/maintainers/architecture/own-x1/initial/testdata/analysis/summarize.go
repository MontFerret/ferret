// Usage: go run summarize.go 10 baseline=before.txt candidate=after.txt
package main

import (
	"bufio"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type samples struct {
	ns, bytes, allocs []float64
}

func main() {
	table, err := summarize(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Print(table)
}

func summarize(args []string) (string, error) {
	if len(args) < 2 {
		return "", fmt.Errorf("usage: go run summarize.go count label=file [label=file ...]")
	}

	count, err := strconv.Atoi(args[0])
	if err != nil || count <= 0 {
		return "", fmt.Errorf("invalid sample count %q", args[0])
	}

	var labels []string
	rows := make(map[string]map[string]*samples)
	for _, arg := range args[1:] {
		label, path, ok := strings.Cut(arg, "=")
		if !ok || strings.TrimSpace(label) == "" || path == "" || slices.Contains(labels, label) {
			return "", fmt.Errorf("invalid input or duplicate label %q", arg)
		}

		data, err := readSamples(path, count)
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}

		labels = append(labels, label)

		for name, values := range data {
			if rows[name] == nil {
				rows[name] = make(map[string]*samples)
			}

			rows[name][label] = values
		}
	}

	var out strings.Builder
	out.WriteString("| Benchmark | Input | Median ns/op | [p25, p75] ns/op | ops/s | B/op | allocs/op | Δ ns/op vs first |\n")
	out.WriteString("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |\n")

	for _, name := range slices.Sorted(maps.Keys(rows)) {
		var baseline float64

		for i, label := range labels {
			s := rows[name][label]
			if s == nil {
				continue
			}

			ns := quantile(s.ns, 0.5)
			delta := "—"
			if i == 0 {
				baseline = ns
			} else if baseline > 0 {
				delta = fmt.Sprintf("%+.2f%%", 100*(ns/baseline-1))
			}

			fmt.Fprintf(&out, "| %s | %s | %.8g | [%.8g, %.8g] | %.2f | %g | %g | %s |\n",
				cell(name), cell(label), ns, quantile(s.ns, 0.25), quantile(s.ns, 0.75),
				1e9/ns, quantile(s.bytes, 0.5), quantile(s.allocs, 0.5), delta)
		}
	}

	return out.String(), nil
}

func cell(s string) string {
	return "`" + strings.ReplaceAll(s, "|", "\\|") + "`"
}

// Linearly interpolate between adjacent order statistics at rank (n-1)p.
func quantile(sorted []float64, p float64) float64 {
	rank := float64(len(sorted)-1) * p
	i := int(rank)

	return sorted[i] + (rank-float64(i))*(sorted[int(math.Ceil(rank))]-sorted[i])
}

func readSamples(path string, count int) (map[string]*samples, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	defer f.Close()

	rows := make(map[string]*samples)
	scan := bufio.NewScanner(f)
	for line := 1; scan.Scan(); line++ {
		fields := strings.Fields(scan.Text())
		if slices.Contains(fields, "FAIL") || slices.Contains(fields, "FAIL:") {
			return nil, fmt.Errorf("line %d reports failure", line)
		}

		if len(fields) == 0 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}

		metrics, err := parseMetrics(fields)
		if err != nil {
			return nil, fmt.Errorf("line %d (%s): %w", line, fields[0], err)
		}

		name := fields[0]
		if rows[name] == nil {
			rows[name] = &samples{}
		}

		s := rows[name]
		s.ns = append(s.ns, metrics["ns/op"])
		s.bytes = append(s.bytes, metrics["B/op"])
		s.allocs = append(s.allocs, metrics["allocs/op"])
	}

	if err := scan.Err(); err != nil {
		return nil, err
	}

	if len(rows) == 0 {
		return nil, fmt.Errorf("no benchmark measurements")
	}

	for name, s := range rows {
		if len(s.ns) != count {
			return nil, fmt.Errorf("%s has %d samples, expected %d", name, len(s.ns), count)
		}

		slices.Sort(s.ns)
		slices.Sort(s.bytes)
		slices.Sort(s.allocs)
	}

	return rows, nil
}

func parseMetrics(fields []string) (map[string]float64, error) {
	if len(fields) < 8 || len(fields)%2 != 0 {
		return nil, fmt.Errorf("incomplete benchmark row")
	}

	n, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil || n == 0 {
		return nil, fmt.Errorf("invalid iteration count %q", fields[1])
	}

	metrics := make(map[string]float64)
	for i := 2; i < len(fields); i += 2 {
		unit := fields[i+1]
		if _, ok := metrics[unit]; ok {
			return nil, fmt.Errorf("duplicate %s", unit)
		}

		value, err := strconv.ParseFloat(fields[i], 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("invalid %s value %q", unit, fields[i])
		}

		metrics[unit] = value
	}

	for _, unit := range []string{"ns/op", "B/op", "allocs/op"} {
		value, ok := metrics[unit]
		if !ok || value < 0 || (unit == "ns/op" && (value == 0 || math.IsInf(1e9/value, 0))) {
			return nil, fmt.Errorf("missing or invalid %s", unit)
		}
	}

	return metrics, nil
}
