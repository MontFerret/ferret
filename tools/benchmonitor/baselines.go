package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

type acceptedBaselines struct {
	Cohorts map[string]map[string]string
	legacy  map[string]string
	Version int
}

func (a *acceptedBaselines) UnmarshalJSON(data []byte) error {
	// A version number cannot be decoded by a legacy map[string]string writer.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return fmt.Errorf("invalid null accepted baselines")
	}
	if _, versioned := fields["Version"]; !versioned {
		return json.Unmarshal(data, &a.legacy)
	}
	type wire acceptedBaselines
	var v wire
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&v); err != nil {
		return err
	}
	if v.Version != 2 || v.Cohorts == nil {
		return fmt.Errorf("invalid accepted baseline format version %d", v.Version)
	}
	*a = acceptedBaselines(v)
	return nil
}

func (a *acceptedBaselines) set(cohort, series, id string) {
	if a.Cohorts[cohort] == nil {
		a.Cohorts[cohort] = make(map[string]string)
	}
	a.Cohorts[cohort][series] = id
}

func (s *store) migrateAccepted(current *state) error {
	a := &current.Accepted
	for _, key := range slices.Sorted(maps.Keys(a.legacy)) {
		id := a.legacy[key]
		m, err := s.get(id)
		if err != nil {
			return fmt.Errorf("migrate %s accepted baseline %s from %q: %w", s.suite, key, id, err)
		}
		e := m.Environment
		if !runPattern.MatchString(id) || m.Release != "" || m.SourceID != "" || m.Rows[key].Method == "" || e.Go == "" || e.OS == "" || e.Arch == "" || e.CPU == "" || e.Image == "" || e.CPUs < 1 || e.Procs < 1 || e.Epoch == "" || e.Settings == "" || e.Timeout == "" || e.BenchTime == "" {
			return fmt.Errorf("migrate %s accepted baseline %s: invalid candidate, workload or environment in %s", s.suite, key, id)
		}
		if len(current.Measured) > 0 && current.Measured[e.cohort()+"/"+m.SHA] != id {
			return fmt.Errorf("migrate %s accepted baseline %s: measurement %s disagrees with published cohort index", s.suite, key, id)
		}
		a.set(e.cohort(), key, id)
	}
	a.Version = 2
	a.legacy = nil
	return nil
}
