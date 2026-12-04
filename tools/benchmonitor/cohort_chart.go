package main

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

//go:embed cohort-chart.js
var chartLoader []byte

type chartStamp struct {
	sha  string
	date int64
}

func cohortChartPath(pages, suite, cohort string) string {
	return filepath.Join(filepath.Dir(chartPath(pages, suite)), "cohorts", cohort+".js")
}

func readChart(file string) (chartHistory, error) {
	var history chartHistory
	data, err := os.ReadFile(file)
	if err != nil {
		return history, err
	}
	raw, ok := bytes.CutPrefix(data, []byte(chartPrefix))
	if !ok {
		return history, fmt.Errorf("unexpected chart format in %s", file)
	}
	err = json.Unmarshal(bytes.TrimSuffix(bytes.TrimSpace(raw), []byte(";")), &history)
	if err == nil && history.Entries == nil {
		err = fmt.Errorf("missing chart entries in %s", file)
	}
	return history, err
}

func writeChart(file string, h chartHistory) error {
	return writeFile(file, func(w io.Writer) error {
		if _, err := io.WriteString(w, chartPrefix); err != nil {
			return err
		}
		return json.NewEncoder(w).Encode(h)
	})
}

// The manifest marks the cutover. A retry opens a fresh Pages checkout if any
// stage (including extraction or the final Git push) failed.
func ensureCohortChart(pages string, s *store, current state, m *measurement) error {
	manifest := filepath.Join(filepath.Dir(chartPath(pages, s.suite)), "cohorts.json")
	labels := map[string]string{}
	err := readJSON(manifest, &labels)
	if errors.Is(err, os.ErrNotExist) {
		if err := splitLegacyChart(pages, s, current, labels); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if _, exists := labels[m.Environment.cohort()]; exists {
		return nil
	}
	cohort := m.Environment.cohort()
	if _, ok := labels[cohort]; !ok {
		labels[cohort] = m.Environment.label()
		h := chartHistory{Entries: map[string][]chartPoint{}, RepoURL: "https://github.com/" + os.Getenv("GITHUB_REPOSITORY")}
		if err := writeChart(cohortChartPath(pages, s.suite, cohort), h); err != nil {
			return err
		}
	}
	if err := writeJSON(manifest, labels); err != nil {
		return err
	}
	data, err := json.Marshal(labels)
	if err != nil {
		return err
	}
	return writeFile(chartPath(pages, s.suite), func(w io.Writer) error {
		_, err := w.Write(bytes.Replace(chartLoader, []byte("/* COHORTS */ {}"), data, 1))
		return err
	})
}

func splitLegacyChart(pages string, s *store, current state, labels map[string]string) error {
	h, err := readChart(chartPath(pages, s.suite))
	if err != nil {
		return err
	}
	// Match only measurements already published before this cutover.
	provenance := map[chartStamp]string{}
	envs := map[string]environment{}
	for _, id := range slices.Sorted(maps.Keys(current.Measured)) {
		m, err := s.get(current.Measured[id])
		if err != nil {
			return err
		}
		key := chartStamp{m.SHA, m.At.UnixMilli()}
		if _, ok := provenance[key]; ok {
			provenance[key] = ""
		} else {
			provenance[key] = m.Environment.cohort()
		}
		envs[m.Environment.cohort()] = m.Environment
	}
	datasets := map[string]map[string][]chartPoint{}
	for name, points := range h.Entries {
		for _, point := range points {
			var commit struct{ ID string }
			if err := json.Unmarshal(point.Commit, &commit); err != nil {
				return err
			}
			cohort := provenance[chartStamp{commit.ID, point.Date}]
			if cohort == "" || name != chartName(s.suite) {
				cohort = "legacy"
				labels[cohort] = "Legacy history (environment unverified)"
			} else {
				labels[cohort] = envs[cohort].label()
			}
			if datasets[cohort] == nil {
				datasets[cohort] = map[string][]chartPoint{}
			}
			datasets[cohort][name] = append(datasets[cohort][name], point)
		}
	}
	for cohort, entries := range datasets {
		data := h
		data.Entries = entries
		if err := writeChart(cohortChartPath(pages, s.suite, cohort), data); err != nil {
			return err
		}
	}
	return nil
}

func prepareChart(pages, output string, m *measurement) (bool, error) {
	h, err := readChart(cohortChartPath(pages, m.Suite, m.Environment.cohort()))
	if err != nil {
		return false, err
	}
	points := h.Entries[chartName(m.Suite)]
	if len(points) >= 20 && m.At.UnixMilli() < points[0].Date {
		return false, nil
	}
	err = writeFile(filepath.Join(output, m.Suite+".json"), func(w io.Writer) error { return json.NewEncoder(w).Encode(h) })
	return err == nil, err
}

func saveChart(pages, file string, m *measurement) error {
	var h chartHistory
	if err := readJSON(file, &h); err != nil {
		return err
	}
	points := h.Entries[chartName(m.Suite)]
	if len(points) == 0 || len(points) > 20 || m.At.IsZero() {
		return fmt.Errorf("invalid action chart for %s", m.Suite)
	}
	point := &points[len(points)-1]
	var commit struct{ ID string }
	if err := json.Unmarshal(point.Commit, &commit); err != nil {
		return err
	}
	if commit.ID != m.SHA {
		return fmt.Errorf("action chart has unexpected commit %s", commit.ID)
	}
	point.Date = m.At.UnixMilli()
	slices.SortStableFunc(points, func(a, b chartPoint) int { return cmp.Compare(a.Date, b.Date) })
	return writeChart(cohortChartPath(pages, m.Suite, m.Environment.cohort()), h)
}
