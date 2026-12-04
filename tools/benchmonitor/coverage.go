package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type screeningReport struct {
	io.Writer
	summary  io.Writer
	screened map[string]map[string]bool
	outcomes map[string]int
}

func (e environment) label() string {
	return fmt.Sprintf("%s · %s/%s · %s · %s · %d CPUs, GOMAXPROCS=%d · %s · epoch %s [%s]", e.CPU, e.OS, e.Arch, e.Image, e.Go, e.CPUs, e.Procs, e.Settings, e.Epoch, e.cohort()[:10])
}

func (e environment) differences(other environment) string {
	// ImageVersion is informational. Include only fields that changed the cohort.
	fields := []struct {
		old  any
		new  any
		name string
	}{
		{name: "CPU", old: e.CPU, new: other.CPU},
		{name: "Go", old: e.Go, new: other.Go},
		{name: "OS", old: e.OS, new: other.OS},
		{name: "architecture", old: e.Arch, new: other.Arch},
		{name: "runner image", old: e.Image, new: other.Image},
		{name: "logical CPUs", old: e.CPUs, new: other.CPUs},
		{name: "GOMAXPROCS", old: e.Procs, new: other.Procs},
		{name: "settings", old: e.Settings, new: other.Settings},
		{name: "benchtime", old: e.BenchTime, new: other.BenchTime},
		{name: "timeout", old: e.Timeout, new: other.Timeout},
		{name: "epoch", old: e.Epoch, new: other.Epoch},
	}
	var changed []string
	for _, f := range fields {
		if f.old != f.new {
			changed = append(changed, fmt.Sprintf("%s: %v → %v", f.name, f.old, f.new))
		}
	}
	return strings.Join(changed, ", ")
}

func newScreeningReport(output string, w io.Writer) (*screeningReport, func() error, error) {
	r := &screeningReport{Writer: io.Discard, summary: w, screened: map[string]map[string]bool{}, outcomes: map[string]int{}}
	if output == "" {
		return r, func() error { return nil }, nil
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		return nil, nil, err
	}
	f, err := os.Create(filepath.Join(output, "screening-details.md"))
	if err != nil {
		return nil, nil, err
	}
	r.Writer = f
	return r, f.Close, nil
}

func (r *screeningReport) compared(reference, id string) {
	for _, kind := range strings.Split(reference, ", ") {
		if r.screened[kind] == nil {
			r.screened[kind] = map[string]bool{}
		}
		r.screened[kind][id] = true
	}
}

func (r *screeningReport) coverage(p policy, s *store, current state, m *measurement, previous *string, discovered bool) error {
	cohort := m.Environment.cohort()
	accepted := current.Accepted.Cohorts[cohort]
	available := map[string]int{}
	missing, unqualified, incompatible := 0, 0, 0
	refs := map[string]string{"stable": current.Stable[cohort]}
	if previous != nil {
		refs["previous"] = *previous
	}
	for _, id := range slices.Sorted(maps.Keys(m.Rows)) {
		row := m.Rows[id]
		ok, reason, err := qualifies(p, s, current, row)
		if err != nil {
			return err
		}

		// Fresh candidate screening already listed its exclusions.
		if !ok && previous == nil {
			if _, err := fmt.Fprintf(r, "- Unqualified `%s` (%s)\n", id, reason); err != nil {
				return err
			}
		}

		if !ok && reason != changedMethod {
			unqualified++
		}
		methodChanged := !ok && reason == changedMethod
		refs["accepted"] = accepted[id]
		if ok && accepted[id] == "" {
			missing++
		}
		for label, ref := range refs {
			if ref == "" {
				continue
			}
			base, err := s.get(ref)
			if err != nil {
				return err
			}
			prior, exists := base.Rows[id]
			if !exists || base.Environment.cohort() != cohort {
				continue
			}
			if prior.Method != row.Method {
				methodChanged = true
				continue
			}
			for _, metric := range metrics {
				if ok && len(row.Values[metric]) > 0 && len(prior.Values[metric]) > 0 {
					available[label]++
					break
				}
			}
		}
		if methodChanged {
			incompatible++
		}
	}
	fmt.Fprintf(r.summary, "\n**%s** · %s\n\nSuccessful measurement: %s, %d benchmarks. Newly observed cohort: %t.\n\n", m.Suite, m.Environment.label(), m.ID, len(m.Rows), discovered)
	fmt.Fprintln(r.summary, "| Reference | Qualified workloads with a compatible reference | Workloads statistically screened this publication |\n|---|---:|---:|")
	for _, label := range []string{"previous", "accepted", "stable"} {
		if label == "previous" && previous == nil {
			fmt.Fprintln(r.summary, "| previous | Not reassessed | 0 |")
			continue
		}
		fmt.Fprintf(r.summary, "| %s | %d | %d |\n", label, available[label], len(r.screened[label]))
	}
	fmt.Fprintf(r.summary, "\nUnqualified workloads: %d. Workloads with changed methodology: %d. Pending confirmation checks in this suite: %d.\n", unqualified, incompatible, len(current.Pending))
	if missing > 0 {
		fmt.Fprintf(r.summary, "\nAccepted baseline unavailable for %d qualified benchmarks in this cohort. Use **Benchmark baseline maintenance → establish-missing** with suite **%s** and run **%s**.\n", missing, m.Suite, m.ID)
	}
	if len(r.outcomes) > 0 {
		fmt.Fprintln(r.summary, "\nScreening outcomes by comparison (details in the screening artifact):")
		for _, name := range slices.Sorted(maps.Keys(r.outcomes)) {
			fmt.Fprintf(r.summary, "- %s: %d\n", name, r.outcomes[name])
		}
	}
	// A single cohort can account for gaps in more than one reference.
	others := map[string]string{}
	if previous != nil && *previous == "" {
		maps.Copy(others, current.Previous)
	}
	if current.Stable[cohort] == "" {
		maps.Copy(others, current.Stable)
	}
	if missing > 0 {
		for other, ids := range current.Accepted.Cohorts {
			if keys := slices.Sorted(maps.Keys(ids)); len(keys) > 0 {
				others[other] = ids[keys[0]]
			}
		}
	}
	for _, other := range slices.Sorted(maps.Keys(others)) {
		if other == cohort {
			continue
		}
		base, err := s.get(others[other])
		if err != nil {
			return err
		}
		var kinds []string
		if len(current.Accepted.Cohorts[other]) > 0 {
			kinds = append(kinds, "accepted")
		}
		if current.Previous[other] != "" {
			kinds = append(kinds, "previous")
		}
		if current.Stable[other] != "" {
			kinds = append(kinds, "stable")
		}
		fmt.Fprintf(r.summary, "- Existing %s cohort %s. Differences: %s.\n", strings.Join(kinds, ", "), base.Environment.label(), base.Environment.differences(m.Environment))
	}
	return nil
}
