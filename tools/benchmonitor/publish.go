package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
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
	details, closeReport, err := newScreeningReport(j.output, report)
	if err != nil {
		return false, err
	}
	defer closeReport()
	cohort := m.Environment.cohort()
	if j.role == "candidate" {
		if err := ensureCohortChart(j.pages, storage, current, m); err != nil {
			return false, err
		}
	}
	key := cohort + "/" + m.SHA
	if j.role == "candidate" && current.Measured[key] != "" {
		fmt.Fprintf(report, "Already published %s.\n", current.Measured[key])
		if err := screenLatestRelease(details, p, storage, &current, current.Measured[key], cohort); err != nil {
			return false, err
		}
		canonical, err := storage.get(current.Measured[key])
		if err != nil {
			return false, err
		}
		if err := details.coverage(p, storage, current, canonical, nil, false); err != nil {
			return false, err
		}
		return false, storage.save(current)
	}
	if r.Measurement != expected && j.role == "candidate" {
		return false, fmt.Errorf("unrecognized cached candidate")
	}
	if j.role == "release" {
		return false, publishRelease(j, p, storage, &current, m, details)
	}
	return publishCandidate(j, p, storage, &current, m, details)
}

func publishRelease(j job, p policy, storage *store, current *state, m *measurement, report *screeningReport) error {
	cohort := m.Environment.cohort()
	old := current.Stable[cohort]
	if old != "" {
		prior, err := storage.get(old)
		if err != nil {
			return err
		}

		if prior.Release == m.Release {
			if prior.SHA != m.SHA {
				return fmt.Errorf("published tag changed SHA")
			}

			reference := fmt.Sprintf("measurement `%s`", prior.ID)
			if prior.SourceID != "" {
				reference += fmt.Sprintf(" (from candidate `%s`)", prior.SourceID)
			}

			_, err := fmt.Fprintf(report.summary, "Reused %s stable release %s at `%s` from %s on %s. This publication made 0 fresh comparisons.\n",
				prior.Suite, prior.Release, prior.SHA, reference, prior.Environment.label())

			return err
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
	if candidate := current.Measured[cohort+"/"+j.sha]; candidate != "" {
		c, err := storage.get(candidate)
		if err != nil {
			return err
		}
		if err := report.coverage(p, storage, *current, c, nil, false); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(report.summary, "Stable release %s measured on %s. No compatible candidate for the scheduled commit.\n", m.Release, m.Environment.label())
	}
	return storage.save(*current)
}

func publishCandidate(j job, p policy, storage *store, current *state, m *measurement, report *screeningReport) (bool, error) {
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
	if len(current.Bootstrap) == 0 && len(current.Measured) == 0 && len(current.Previous) == 0 && len(current.Accepted.Cohorts) == 0 {
		if err := current.bootstrap(m, p, storage); err != nil {
			return false, err
		}
	}
	discovered := len(current.Measured) > 0 && current.Previous[cohort] == ""
	if err := screen(report, p, storage, current, m, map[string]string{"previous": previous, "stable": current.Stable[cohort]}); err != nil {
		return false, err
	}
	if current.Stable[cohort] != "" {
		current.ComparedRelease[m.ID] = current.Stable[cohort]
	}
	if err := report.coverage(p, storage, *current, m, &previous, discovered); err != nil {
		return false, err
	}
	current.Measured[key] = m.ID
	if advance {
		current.Previous[cohort] = m.ID
	}
	if err := storage.save(*current); err != nil {
		return false, err
	}
	return prepareChart(j.pages, j.output, m)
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

func chartPath(pages, suite string) string {
	return filepath.Join(pages, "dev", "bench", suite, "data.js")
}
