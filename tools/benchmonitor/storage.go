package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
)

type store struct {
	cache map[string]*measurement
	root  string
	suite string
}

func newStore(root, suite string) *store {
	return &store{root: filepath.Join(root, storePath, suite), suite: suite, cache: make(map[string]*measurement)}
}

func (s *store) load() (state, error) {
	var current state
	filename := filepath.Join(s.root, "state.json")
	if err := readJSON(filename, &current); err != nil && !errors.Is(err, os.ErrNotExist) {
		return current, err
	}

	current.initialize()
	if err := s.migrateAccepted(&current); err != nil {
		return current, err
	}
	// Older records included the reference label in their request key.
	for _, key := range slices.Sorted(maps.Keys(current.Pending)) {
		req := current.Pending[key]
		id := req.key()
		if key == id {
			continue
		}
		if canonical, ok := current.Pending[id]; ok && canonical.Limits != req.Limits {
			return current, fmt.Errorf("conflicting legacy confirmation thresholds for %s", id)
		}
		if current.Evaluated[id] {
			return current, fmt.Errorf("legacy confirmation %s is both pending and evaluated", id)
		}
		delete(current.Pending, key)
		current.enqueue(req)
		if progress, ok := current.Progress[key]; ok {
			if prior, ok := current.Progress[id]; ok {
				prior.Reference = progress.Reference
				if digest(prior) != digest(progress) {
					return current, fmt.Errorf("conflicting legacy confirmation evidence for %s", id)
				}
			}
			progress.Reference = current.Pending[id].Reference
			current.Progress[id] = progress
			delete(current.Progress, key)
		}
	}

	return current, nil
}

func (s *store) save(current state) error {
	return writeJSON(filepath.Join(s.root, "state.json"), current)
}

func (s *store) get(id string) (*measurement, error) {
	if cached := s.cache[id]; cached != nil {
		return cached, nil
	}

	if !validMeasurementID(id) {
		return nil, fmt.Errorf("invalid measurement ID %q", id)
	}

	f, err := os.Open(s.filename(id))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	raw, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer raw.Close()

	var m measurement
	if err := decodeRecord(raw, &m); err != nil {
		return nil, err
	}

	if (m.SourceID != "" && (m.Release == "" || !runPattern.MatchString(m.SourceID))) || m.ID != id || m.Suite != s.suite || !shaPattern.MatchString(m.SHA) || len(m.Rows) == 0 || m.Samples != sampleCount {
		return nil, fmt.Errorf("invalid canonical measurement %s", id)
	}

	for key, row := range m.Rows {
		if row.key() != key || row.Method == "" || len(row.Iterations) != sampleCount || len(row.Values) == 0 {
			return nil, fmt.Errorf("invalid series %q in canonical measurement %s", key, id)
		}

		for _, n := range row.Iterations {
			if n < 1 {
				return nil, fmt.Errorf("invalid iteration count for %s in %s", key, id)
			}
		}

		for metric, values := range row.Values {
			if metric == "" || len(values) != sampleCount {
				return nil, fmt.Errorf("incomplete %s for %s in %s", metric, key, id)
			}

			for _, value := range values {
				if math.IsNaN(value) || math.IsInf(value, 0) || (isMetric(metric) && value < 0) {
					return nil, fmt.Errorf("invalid %s for %s in %s", metric, key, id)
				}
			}
		}
	}

	s.cache[id] = &m

	return &m, nil
}

func (s *store) write(m *measurement) error {
	if !validMeasurementID(m.ID) || m.Suite != s.suite {
		return fmt.Errorf("invalid measurement identity %q", m.ID)
	}
	filename := s.filename(m.ID)
	if _, err := os.Stat(filename); err == nil {
		existing := store{root: s.root, suite: s.suite, cache: make(map[string]*measurement)}
		old, err := existing.get(m.ID)
		if err != nil {
			return err
		}
		if digest(old) != digest(m) {
			return fmt.Errorf("conflicting immutable measurement %s/%s", m.Suite, m.ID)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := writeFile(filename, func(w io.Writer) error {
		compressed := gzip.NewWriter(w)
		if err := json.NewEncoder(compressed).Encode(m); err != nil {
			_ = compressed.Close()

			return err
		}

		return compressed.Close()
	}); err != nil {
		return err
	}

	s.cache[m.ID] = m

	return nil
}

func (s *store) filename(id string) string {
	return filepath.Join(s.root, "measurements", id+".json.gz")
}

func validMeasurementID(id string) bool {
	if runPattern.MatchString(id) {
		return true
	}

	const releasePrefix = "release-"

	return len(id) > len(releasePrefix) && id[:len(releasePrefix)] == releasePrefix && runPattern.MatchString(id[len(releasePrefix):])
}

func readJSON(filename string, output any) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	if err := decodeRecord(f, output); err != nil {
		return fmt.Errorf("%s: %w", filename, err)
	}

	return nil
}

// Read through EOF so a damaged gzip trailer or extra JSON cannot validate as
// a complete immutable record.
func decodeRecord(r io.Reader, out any) error {
	decoder := json.NewDecoder(r)
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("unexpected data after JSON record")
		}
		return err
	}
	return nil
}

func writeJSON(filename string, data any) error {
	return writeFile(filename, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")

		return encoder.Encode(data)
	})
}

func writeFile(filename string, write func(io.Writer) error) error {
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	f, err := os.CreateTemp(dir, ".benchmark-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()

	if err := write(f); err != nil {
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(f.Name(), filename)
}
