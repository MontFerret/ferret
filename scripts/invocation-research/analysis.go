package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type (
	benchmarkValues map[string]map[string][]float64
	heapPoint       struct {
		Mode     string  `json:"mode"`
		Consult  string  `json:"consult"`
		Count    int     `json:"count"`
		Held     int     `json:"held"`
		Holder   float64 `json:"holder_bytes"`
		Peak     float64 `json:"sampled_peak_delta"`
		Retained float64 `json:"retained_delta"`
		Released float64 `json:"released_delta"`
	}
)

func (c *campaign) analysis() error {
	for _, group := range []struct {
		prefix             string
		names              []string
		workloads, samples int
	}{
		{prefix: "historical", names: []string{"original", "reviewed", "task1", "batched"}, workloads: 13, samples: 8},
		{prefix: "prototypes", names: []string{"batched", "independent", "two-word", "frame"}, workloads: 16, samples: 8},
		{prefix: "components", names: []string{"pooled"}, workloads: 21, samples: 8},
		{prefix: "defer-ablation", names: []string{"two-word", "frame", "frame-merged"}, workloads: 3, samples: 6},
		{prefix: "mixed-escaping", names: []string{"batched", "independent", "two-word"}, workloads: 1, samples: 6},
	} {
		values := map[string]benchmarkValues{}
		keys := map[string]bool{}
		for _, name := range group.names {
			data, err := readBenchmarks(filepath.Join(c.out, group.prefix+"-"+name+".txt"))
			if err != nil {
				return err
			}
			if err := validateBenchmarks(data, group.workloads, group.samples); err != nil {
				return fmt.Errorf("%s/%s: %w", group.prefix, name, err)
			}
			values[name] = data
			for key := range data {
				keys[key] = true
			}
		}
		if len(keys) != group.workloads {
			return fmt.Errorf("%s treatments have different workload names", group.prefix)
		}
		var out strings.Builder
		fmt.Fprintf(&out, "# %s medians\n\nCells: ns/op / B/op / allocs/op. Full uncertainty: corresponding benchstat logs.\n\n| Workload |", group.prefix)
		for _, name := range group.names {
			fmt.Fprintf(&out, " %s |", name)
		}
		out.WriteString("\n| --- |")
		for range group.names {
			out.WriteString(" ---: |")
		}
		out.WriteString("\n")
		ordered := make([]string, 0, len(keys))
		for key := range keys {
			ordered = append(ordered, key)
		}
		sort.Strings(ordered)
		for _, key := range ordered {
			fmt.Fprintf(&out, "| %s |", strings.TrimPrefix(key, "Benchmark"))
			for _, name := range group.names {
				v := values[name][key]
				fmt.Fprintf(&out, " %.3f / %.0f / %.0f |", median(v["ns/op"]), median(v["B/op"]), median(v["allocs/op"]))
			}
			out.WriteString("\n")
		}
		if err := os.WriteFile(filepath.Join(c.out, group.prefix+"-medians.md"), []byte(out.String()), 0644); err != nil {
			return err
		}
	}
	var out strings.Builder
	out.WriteString("# Retention medians\n\nThree fresh processes per cell. Bytes; sampled peaks are lower bounds. Amplification uses holder-subtracted medians relative to the independent single-word control. Negative deltas are baseline noise.\n\n| Variant | Consultation | Retention | Calls | Held | Holder B | Peak B | Post-GC B | Released B | Amplification |\n| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
	all := map[string]map[string][]heapPoint{}
	var keys []string
	for _, name := range []string{"batched", "independent", "two-word", "frame", "frame-merged"} {
		file, err := os.Open(filepath.Join(c.out, "retention-"+name+".jsonl"))
		if err != nil {
			return err
		}
		points := map[string][]heapPoint{}
		scan := bufio.NewScanner(file)
		for scan.Scan() {
			line := scan.Text()
			i := strings.Index(line, "RETENTION ")
			if i < 0 {
				continue
			}
			var p heapPoint
			if err := json.Unmarshal([]byte(line[i+10:]), &p); err != nil {
				file.Close()
				return err
			}
			key := fmt.Sprintf("%s/%s/%08d", p.Consult, p.Mode, p.Count)
			points[key] = append(points[key], p)
		}
		file.Close()
		if err := scan.Err(); err != nil {
			return err
		}
		all[name] = points
		if len(points) != 72 {
			return fmt.Errorf("%s has %d retention cells, want 72", name, len(points))
		}
		if name == "batched" {
			for key := range points {
				keys = append(keys, key)
			}
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		for _, name := range []string{"batched", "independent", "two-word", "frame", "frame-merged"} {
			points := all[name][key]
			if len(points) != 3 {
				return fmt.Errorf("%s/%s has %d retention samples", name, key, len(points))
			}
			var peaks, retained, released, control []float64
			for _, p := range points {
				peaks = append(peaks, p.Peak)
				retained = append(retained, p.Retained)
				released = append(released, p.Released)
			}
			for _, p := range all["independent"][key] {
				control = append(control, p.Retained-p.Holder)
			}
			p := points[0]
			amp := "n/a"
			if p.Held > 0 && median(control) > 0 {
				amp = fmt.Sprintf("%.3f", (median(retained)-p.Holder)/median(control))
			}
			fmt.Fprintf(&out, "| %s | %s | %s | %d | %d | %.0f | %.0f | %.0f | %.0f | %s |\n", name, p.Consult, p.Mode, p.Count, p.Held, p.Holder, median(peaks), median(retained), median(released), amp)
		}
	}
	if err := os.WriteFile(filepath.Join(c.out, "retention-medians.md"), []byte(out.String()), 0644); err != nil {
		return err
	}
	return c.gcSummary()
}
