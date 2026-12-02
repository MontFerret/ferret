package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const chartPrefix = "window.BENCHMARK_DATA = "

// A producer describes only its immutable observation. Read mutable pointers here,
// after acquiring the shared Pages writer queue.
func stagePublication(j job, input, producer string, p policy, report io.Writer) (bool, error) {
	var r product
	if err := readJSON(filepath.Join(input, "product.json"), &r); err != nil {
		return false, err
	}
	if !validProducer(j.run, producer) || r.Run != producer || r.SHA != j.sha || r.Suite != j.suite || r.Role != j.role {
		return false, fmt.Errorf("artifact does not match the scheduled run, producer, SHA, role and suite")
	}
	storage := newStore(j.pages, j.suite)
	current, err := storage.load()
	if err != nil {
		return false, err
	}
	if j.role == "confirm" {
		if err := reconcileConfirmations(report, p, storage, &current, r); err != nil {
			return false, err
		}
		return false, storage.save(current)
	}
	if r.Disabled && r.Measurement == "" {
		return false, nil
	}
	expected := producer
	if j.role == "release" {
		expected = "release-" + producer
	}
	var m *measurement
	if r.Measurement == expected {
		m, err = newStore(filepath.Join(input, "normalized"), j.suite).get(expected)
	} else {
		m, err = storage.get(r.Measurement)
	}
	if err != nil {
		return false, err
	}
	if j.role == "release" && r.Measurement != expected && m.Release == "" && current.Measured[m.Environment.cohort()+"/"+m.SHA] == m.ID {
		// A published tag can identify a main commit already measured on this cohort.
		// Preserve the original raw-artifact URL and acquisition timestamp.
		release := *m
		release.ID, release.Release, release.SourceID = expected, j.stableTag, m.ID
		m = &release
	}
	if m.At.IsZero() || (r.Measurement == expected && !m.At.Equal(j.scheduled)) || (j.role == "candidate" && (m.SHA != j.sha || m.Release != "")) ||
		(j.role == "release" && (m.SHA != j.stableSHA || m.Release != j.stableTag || stableVersion(m.Release) == nil)) {
		return false, fmt.Errorf("unexpected measurement target")
	}
	cohort := m.Environment.cohort()
	key := cohort + "/" + m.SHA
	if j.role == "candidate" && current.Measured[key] != "" {
		fmt.Fprintf(report, "Already published %s.\n", current.Measured[key])
		for _, id := range slices.Sorted(maps.Keys(m.Rows)) {
			row := m.Rows[id]
			ok, reason, err := qualifies(p, storage, current, row)
			if err != nil {
				return false, err
			}
			if !ok {
				fmt.Fprintf(report, "- Unqualified %s (%s)\n", id, reason)
			}
		}
		if err := screenLatestRelease(report, p, storage, &current, current.Measured[key], cohort); err != nil {
			return false, err
		}
		return false, storage.save(current)
	}
	if r.Measurement != expected && j.role == "candidate" {
		return false, fmt.Errorf("unrecognized cached candidate")
	}
	if j.role == "release" {
		return false, publishRelease(j, p, storage, &current, m, report)
	}
	return publishCandidate(j, p, storage, &current, m, report)
}

func publishRelease(j job, p policy, storage *store, current *state, m *measurement, report io.Writer) error {
	cohort := m.Environment.cohort()
	old := current.Stable[cohort]
	if old != "" {
		prior, err := storage.get(old)
		if err != nil {
			return err
		}
		if prior.Release == m.Release && prior.SHA != m.SHA {
			return fmt.Errorf("published tag changed SHA")
		}
		if !newerRelease(m.Release, prior.Release) {
			return nil
		}
	}
	if err := storage.write(m); err != nil {
		return err
	}
	current.Stable[cohort] = m.ID
	if err := screenLatestRelease(report, p, storage, current, current.Measured[cohort+"/"+j.sha], cohort); err != nil {
		return err
	}
	return storage.save(*current)
}

func publishCandidate(j job, p policy, storage *store, current *state, m *measurement, report io.Writer) (bool, error) {
	cohort := m.Environment.cohort()
	previous := current.Previous[cohort]
	key := cohort + "/" + m.SHA
	if err := storage.write(m); err != nil {
		return false, err
	}
	advance := true
	if previous != "" {
		last, err := storage.get(previous)
		if err != nil {
			return false, err
		}
		if m.At.Before(last.At) {
			advance = false
			previous = ""
			var priorTime time.Time
			for k, id := range current.Measured {
				if !strings.HasPrefix(k, cohort+"/") {
					continue
				}
				prior, err := storage.get(id)
				if err != nil {
					return false, err
				}
				if prior.At.Before(m.At) && prior.At.After(priorTime) {
					previous, priorTime = id, prior.At
				}
			}
		}
	}
	if len(current.Bootstrap) == 0 {
		if err := current.bootstrap(m, p, storage); err != nil {
			return false, err
		}
	}
	if err := screen(report, p, storage, current, m, map[string]string{"previous": previous, "stable": current.Stable[cohort]}); err != nil {
		return false, err
	}
	if current.Stable[cohort] != "" {
		current.ComparedRelease[m.ID] = current.Stable[cohort]
	}
	current.Measured[key] = m.ID
	if advance {
		current.Previous[cohort] = m.ID
	}
	if err := storage.save(*current); err != nil {
		return false, err
	}
	return prepareChart(j.pages, j.output, j.suite, m.At)
}

func screenLatestRelease(w io.Writer, p policy, s *store, current *state, candidate, cohort string) error {
	release := current.Stable[cohort]
	if candidate == "" || release == "" || current.ComparedRelease[candidate] == release {
		return nil
	}
	m, err := s.get(candidate)
	if err != nil {
		return err
	}
	if err := screenRelease(w, p, s, current, m, release); err != nil {
		return err
	}
	current.ComparedRelease[candidate] = release
	return nil
}

func validProducer(consumer, producer string) bool {
	if !runPattern.MatchString(consumer) || !runPattern.MatchString(producer) {
		return false
	}
	c, ca, _ := strings.Cut(consumer, "-")
	p, pa, _ := strings.Cut(producer, "-")
	return c == p && (len(pa) < len(ca) || (len(pa) == len(ca) && pa <= ca))
}

func chartName(suite string) string {
	if suite == "unit" {
		return "Ferret Go Benchmarks - Unit"
	}
	return "Ferret Go Benchmarks - Integration"
}

type (
	chartPoint struct {
		Tool    string          `json:"tool"`
		Commit  json.RawMessage `json:"commit"`
		Benches json.RawMessage `json:"benches"`
		Date    int64           `json:"date"`
	}

	chartHistory struct {
		Entries    map[string][]chartPoint `json:"entries"`
		RepoURL    string                  `json:"repoUrl"`
		LastUpdate int64                   `json:"lastUpdate"`
	}
)

func prepareChart(pages, output, suite string, at time.Time) (bool, error) {
	data, err := os.ReadFile(chartPath(pages, suite))
	if err != nil {
		return false, err
	}
	raw, ok := bytes.CutPrefix(data, []byte(chartPrefix))
	if !ok {
		return false, fmt.Errorf("unexpected %s chart format", suite)
	}
	raw = bytes.TrimSuffix(bytes.TrimSpace(raw), []byte(";"))
	var chart chartHistory
	if err := json.Unmarshal(raw, &chart); err != nil {
		return false, err
	}
	points := chart.Entries[chartName(suite)]
	if len(points) >= 20 && at.UnixMilli() < points[0].Date {
		return false, nil
	}
	err = writeFile(filepath.Join(output, suite+".json"), func(w io.Writer) error {
		_, err := w.Write(raw)
		return err
	})
	return err == nil, err
}

func saveChart(pages, file, suite, sha string, at time.Time) error {
	var chart chartHistory
	if err := readJSON(file, &chart); err != nil {
		return err
	}
	points := chart.Entries[chartName(suite)]
	if len(points) == 0 || len(points) > 20 || at.IsZero() {
		return fmt.Errorf("invalid action chart for %s", suite)
	}
	point := &points[len(points)-1]
	var commit struct{ ID string }
	if err := json.Unmarshal(point.Commit, &commit); err != nil {
		return err
	}
	if commit.ID != sha {
		return fmt.Errorf("action chart has unexpected commit %s", commit.ID)
	}
	point.Date = at.UnixMilli()
	slices.SortStableFunc(points, func(a, b chartPoint) int { return cmp.Compare(a.Date, b.Date) })
	return writeFile(chartPath(pages, suite), func(w io.Writer) error {
		if _, err := io.WriteString(w, chartPrefix); err != nil {
			return err
		}
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(chart)
	})
}

func chartPath(pages, suite string) string {
	return filepath.Join(pages, "dev", "bench", suite, "data.js")
}
