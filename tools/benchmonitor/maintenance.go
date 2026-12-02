package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type (
	maintenance struct {
		Operation string
		SourceRun string
		Series    string
		Reason    string
		ActionRun string
		Requester string
		Reviewer  string
		At        time.Time
		Changes   []baselineChange
	}

	baselineChange struct {
		Suite         string
		Series        string
		OldRun        string
		OldSHA        string
		NewRun        string
		NewSHA        string
		RetiredChecks []check
	}
)

func applyMaintenance(pages string, p policy, request maintenance) error {
	if (request.Operation != "accept" && request.Operation != "reset") ||
		!runPattern.MatchString(request.SourceRun) || !runPattern.MatchString(request.ActionRun) ||
		request.Requester == "" || request.Reviewer == "" ||
		strings.TrimSpace(request.Reason) == "" || len(request.Reason) > 2000 {
		return fmt.Errorf("maintenance requires a valid operation, exact runs, verified approval and a reason")
	}

	audit := filepath.Join(pages, storePath, "maintenance", request.ActionRun+".json")
	if _, err := os.Stat(audit); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	selected := make(map[string][]string)
	for _, entry := range strings.Split(request.Series, ",") {
		suite, key, ok := strings.Cut(strings.TrimSpace(entry), ":")
		pkg, name, named := strings.Cut(key, "#")
		if !ok || !validSuite(suite) || !named || pkg == "" || !strings.HasPrefix(name, "Benchmark") {
			return fmt.Errorf("invalid series %q; use suite:package#BenchmarkFamily or suite:package#BenchmarkFamily/sub-benchmark", entry)
		}

		selected[suite] = append(selected[suite], key)
	}

	updates := make(map[string]state)
	for _, suite := range []string{"unit", "integration"} {
		keys := selected[suite]
		if len(keys) == 0 {
			continue
		}

		storage := newStore(pages, suite)
		current, err := storage.load()
		if err != nil {
			return err
		}

		m, err := storage.get(request.SourceRun)
		if err != nil {
			return fmt.Errorf("load successful nightly measurement: %w", err)
		}

		ids, err := selectRows(m, keys)
		if err != nil {
			return err
		}

		for _, id := range ids {
			change, err := changeBaseline(storage, &current, m, p, request, id)
			if err != nil {
				return err
			}

			request.Changes = append(request.Changes, change)
		}

		updates[suite] = current
	}

	for suite, current := range updates {
		if err := newStore(pages, suite).save(current); err != nil {
			return err
		}
	}

	return writeJSON(audit, request)
}

func selectRows(m *measurement, keys []string) ([]string, error) {
	selected := make(map[string]bool)
	for _, selector := range keys {
		found := false
		for id, row := range m.Rows {
			if selector == id || selector == row.Package+"#"+row.Family {
				selected[id] = true
				found = true
			}
		}

		if !found {
			return nil, fmt.Errorf("series %s is absent from successful run %s", selector, m.ID)
		}
	}

	var ids []string
	for id := range selected {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	return ids, nil
}

func changeBaseline(storage *store, current *state, m *measurement, p policy, request maintenance, id string) (baselineChange, error) {
	row := m.Rows[id]
	change := baselineChange{Suite: m.Suite, Series: id, NewRun: m.ID, NewSHA: m.SHA, OldRun: current.Accepted[id]}
	qualified, reason, err := qualifies(p, storage, *current, row)
	if err != nil {
		return change, err
	}

	if !qualified || m.Environment.Epoch != p.Epoch {
		return change, fmt.Errorf("cannot use %s as a baseline: current policy requires compatible qualified measurements (%s)", id, reason)
	}

	latestID := current.Previous[m.Environment.cohort()]
	if latestID != "" {
		latest, err := storage.get(latestID)
		if err != nil {
			return change, err
		}

		if latest.Rows[id].Method != row.Method {
			return change, fmt.Errorf("selected workload is incompatible with the latest series %s", id)
		}
	}

	compatible := false
	if change.OldRun != "" {
		old, err := storage.get(change.OldRun)
		if err != nil {
			return change, err
		}

		change.OldSHA = old.SHA
		compatible = old.Environment.cohort() == m.Environment.cohort() && old.Rows[id].Method == row.Method
		if m.At.Before(old.At) || m.ID == old.ID {
			return change, fmt.Errorf("selected run does not advance the baseline for %s", id)
		}
	}

	if (request.Operation == "accept") != compatible {
		return change, fmt.Errorf("%s requires a compatible prior baseline for accept or a new/incompatible prior baseline for reset", id)
	}

	current.Accepted[id] = m.ID
	if request.Operation == "accept" {
		for _, metric := range metrics {
			key := findingKey(row, metric, m)
			f, found := current.Findings[key]
			if found && f.Latest.Outcome == "confirmed" && !m.At.Before(f.Latest.At) &&
				f.Latest.Candidate.Environment.cohort() == m.Environment.cohort() && len(row.Values[metric]) > 0 {
				e := f.Latest
				// Order findings by their measurement. The maintenance audit owns the approval time.
				e.At, e.Outcome, e.Note = m.At, "accepted", request.Reason
				e.Candidate = measurementRef{SHA: m.SHA, RunURL: m.RunURL, Environment: m.Environment}
				e.New = median(row.Values[metric])
				e.Absolute = e.New - e.Old
				if e.Old != 0 {
					percent := 100 * e.Absolute / e.Old
					e.Percent = &percent
				}
				f.Latest, f.Reported = e, e
				current.Findings[key] = f
			}
		}

	}

	for key, pending := range current.Pending {
		if pending.Series != id {
			continue
		}

		candidate, err := storage.get(pending.Candidate)
		if err != nil {
			return change, err
		}

		if candidate.At.After(m.At) {
			continue
		}

		sameMethod := candidate.Rows[id].Method == row.Method && candidate.Environment.cohort() == m.Environment.cohort()
		if (request.Operation == "accept" && sameMethod && candidate.ID == m.ID) || (request.Operation == "reset" && !sameMethod) {
			change.RetiredChecks = append(change.RetiredChecks, pending)
			delete(current.Pending, key)
			delete(current.Progress, key)
		}
	}

	slices.SortFunc(change.RetiredChecks, func(a, b check) int { return strings.Compare(a.key(), b.key()) })

	return change, nil
}
