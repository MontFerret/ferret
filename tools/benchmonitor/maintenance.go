package main

import (
	"fmt"
	"io"
	"maps"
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
		Suite     string
		Preview   string
		Excluded  []exclusion
		ActionRun string
		Requester string
		Reviewer  string
		At        time.Time
		Changes   []baselineChange
	}

	exclusion      struct{ Series, Reason string }
	baselineChange struct {
		RetiredEvidence  map[string]evidence `json:",omitempty"`
		AcceptedFindings map[string]finding  `json:",omitempty"`
		Cohort           string
		Suite            string
		Series           string
		OldRun           string
		OldSHA           string
		NewRun           string
		NewSHA           string
		RetiredChecks    []check
		Environment      environment
	}
)

func applyMaintenance(pages string, p policy, request maintenance) error {
	if request.Requester == "" || request.Reviewer == "" || !runPattern.MatchString(request.ActionRun) {
		return fmt.Errorf("maintenance requires verified approval")
	}
	prior, err := completedMaintenance(pages, request)
	if err != nil || prior != nil {
		return err
	}
	updates, err := planMaintenance(pages, p, &request)
	if err != nil {
		return err
	}
	if request.Preview == "" || request.Preview != request.selectionDigest() {
		return fmt.Errorf("maintenance selection differs from approved preview; dispatch again to review current state")
	}
	if len(request.Changes) == 0 {
		return nil
	}
	for suite, current := range updates {
		if err := newStore(pages, suite).save(current); err != nil {
			return err
		}
	}
	return writeJSON(filepath.Join(pages, storePath, "maintenance", request.ActionRun+".json"), request)
}

// All attempts of a dispatch share an operation identity. A completed named
// accept/reset would no longer pass eligibility if previewed from scratch.
func completedMaintenance(pages string, request maintenance) (*maintenance, error) {
	if !runPattern.MatchString(request.ActionRun) {
		return nil, fmt.Errorf("invalid maintenance dispatch identity")
	}
	auditDir := filepath.Join(pages, storePath, "maintenance")
	run, _, _ := strings.Cut(request.ActionRun, "-")
	files, err := filepath.Glob(filepath.Join(auditDir, run+"-*.json"))
	if err != nil {
		return nil, err
	}
	switch len(files) {
	case 0:
		return nil, nil
	case 1:
	default:
		return nil, fmt.Errorf("ambiguous maintenance history for dispatch %s", run)
	}
	var old maintenance
	if err := readJSON(files[0], &old); err != nil {
		return nil, err
	}
	if old.Operation != request.Operation || old.SourceRun != request.SourceRun || old.Series != request.Series || old.Suite != request.Suite || old.Reason != request.Reason || old.Requester != request.Requester {
		return nil, fmt.Errorf("conflicting replay of maintenance run %s", run)
	}
	return &old, nil
}

func (m maintenance) selectionDigest() string {
	return digest([]any{m.Operation, m.SourceRun, m.Series, m.Suite, m.Reason, m.Changes, m.Excluded})
}

func previewMaintenance(pages string, p policy, r maintenance, file string, w io.Writer) (string, error) {
	prior, err := completedMaintenance(pages, r)
	if err != nil {
		return "", err
	}
	if prior != nil {
		r = *prior
		fmt.Fprintf(w, "Already applied in maintenance run %s. Showing the recorded decisions.\n", r.ActionRun)
	} else if _, err := planMaintenance(pages, p, &r); err != nil {
		return "", err
	}
	hash := r.selectionDigest()
	r.Preview = hash
	if err := writeJSON(file, r); err != nil {
		return "", err
	}
	envs := map[string]string{}
	for _, c := range r.Changes {
		envs[c.Suite] = c.Environment.label()
	}
	if r.Suite != "" && len(envs) == 0 {
		m, err := newStore(pages, r.Suite).get(r.SourceRun)
		if err != nil {
			return "", err
		}
		envs[r.Suite] = m.Environment.label()
	}
	for _, suite := range slices.Sorted(maps.Keys(envs)) {
		fmt.Fprintf(w, "**%s** · %s\n\n", suite, envs[suite])
	}
	fmt.Fprintf(w, "**%s** from measurement `%s`: %d eligible, %d excluded. Review the full baseline-preview artifact before approval.\n", r.Operation, r.SourceRun, len(r.Changes), len(r.Excluded))
	reasons := map[string]int{}
	for _, excluded := range r.Excluded {
		reasons[excluded.Reason]++
	}
	for _, reason := range slices.Sorted(maps.Keys(reasons)) {
		fmt.Fprintf(w, "- %d excluded: %s\n", reasons[reason], reason)
	}
	return hash, nil
}

func planMaintenance(pages string, p policy, request *maintenance) (map[string]state, error) {
	if !runPattern.MatchString(request.SourceRun) || strings.TrimSpace(request.Reason) == "" || len(request.Reason) > 2000 {
		return nil, fmt.Errorf("maintenance requires an exact successful measurement and a reason")
	}
	bulk := request.Operation == "establish-missing"
	if bulk && (!validSuite(request.Suite) || request.Series != "") || !bulk && (request.Suite != "" || (request.Operation != "accept" && request.Operation != "reset")) {
		return nil, fmt.Errorf("establish-missing requires exactly one suite; accept and reset require named selectors")
	}
	selected := make(map[string][]string)
	if !bulk {
		for _, entry := range strings.Split(request.Series, ",") {
			suite, key, ok := strings.Cut(strings.TrimSpace(entry), ":")
			pkg, name, named := strings.Cut(key, "#")
			if !ok || !validSuite(suite) || !named || pkg == "" || !strings.HasPrefix(name, "Benchmark") {
				return nil, fmt.Errorf("invalid series %q; use suite:package#BenchmarkFamily or suite:package#BenchmarkFamily/sub-benchmark", entry)
			}

			selected[suite] = append(selected[suite], key)
		}

	}
	updates := make(map[string]state)
	for _, suite := range []string{"unit", "integration"} {
		keys := selected[suite]
		if bulk && suite != request.Suite || !bulk && len(keys) == 0 {
			continue
		}
		storage := newStore(pages, suite)
		current, err := storage.load()
		if err != nil {
			return nil, err
		}
		m, err := storage.get(request.SourceRun)
		if err != nil {
			return nil, fmt.Errorf("load successful nightly measurement: %w", err)
		}
		cohort := m.Environment.cohort()
		if current.Measured[cohort+"/"+m.SHA] != m.ID || m.Release != "" {
			return nil, fmt.Errorf("%s is not a published candidate in %s", m.ID, suite)
		}
		var ids []string
		if bulk {
			ids = slices.Sorted(maps.Keys(m.Rows))
		} else {
			ids, err = selectRows(m, keys)
			if err != nil {
				return nil, err
			}
		}
		for _, id := range ids {
			if bulk {
				reason, err := onboardingExclusion(storage, current, m, p, id)
				if err != nil {
					return nil, err
				}
				if reason != "" {
					request.Excluded = append(request.Excluded, exclusion{id, reason})
					continue
				}
			}
			change, err := changeBaseline(storage, &current, m, p, *request, id)
			if err != nil {
				return nil, err
			}
			request.Changes = append(request.Changes, change)
		}
		updates[suite] = current
	}
	return updates, nil
}

func onboardingExclusion(s *store, current state, m *measurement, p policy, id string) (string, error) {
	cohort := m.Environment.cohort()
	if current.Accepted.Cohorts[cohort][id] != "" {
		return "accepted baseline already exists", nil
	}
	row := m.Rows[id]
	ok, reason, err := qualifies(p, s, current, row)
	if err != nil || !ok {
		return reason, err
	}
	if m.Environment.Epoch != p.Epoch {
		return "environment policy epoch changed", nil
	}
	latest, err := s.get(current.Previous[cohort])
	if err != nil {
		return "", err
	}
	if latest.Environment.cohort() != cohort || latest.Rows[id].Method != row.Method {
		return "methodology absent or changed in latest cohort measurement", nil
	}
	return "", nil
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
	change := baselineChange{Suite: m.Suite, Series: id, NewRun: m.ID, NewSHA: m.SHA, OldRun: current.Accepted.Cohorts[m.Environment.cohort()][id], Cohort: m.Environment.cohort(), Environment: m.Environment}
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

		if old.Environment.cohort() != m.Environment.cohort() || old.Rows[id].Method == "" {
			return change, fmt.Errorf("corrupt accepted reference %s for %s", old.ID, id)
		}
		change.OldSHA = old.SHA
		compatible = old.Rows[id].Method == row.Method
		if m.At.Before(old.At) || m.ID == old.ID {
			return change, fmt.Errorf("selected run does not advance the baseline for %s", id)
		}
	}

	if (request.Operation == "accept") != compatible {
		return change, fmt.Errorf("%s requires a compatible prior baseline for accept or a new/incompatible prior baseline for reset", id)
	}

	current.Accepted.set(m.Environment.cohort(), id, m.ID)
	if request.Operation == "accept" {
		for _, metric := range metrics {
			key := findingKey(row, metric, m)
			f, found := current.Findings[key]
			if found && f.Latest.Outcome == "confirmed" && !m.At.Before(f.Latest.At) &&
				f.Latest.Candidate.Environment.cohort() == m.Environment.cohort() && len(row.Values[metric]) > 0 {
				if change.AcceptedFindings == nil {
					change.AcceptedFindings = map[string]finding{}
				}
				change.AcceptedFindings[key] = f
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

	if request.Operation == "establish-missing" {
		return change, nil
	}
	for key, pending := range current.Pending {
		if pending.Series != id {
			continue
		}

		candidate, err := storage.get(pending.Candidate)
		if err != nil {
			return change, err
		}

		if candidate.Environment.cohort() != m.Environment.cohort() || candidate.At.After(m.At) {
			continue
		}

		sameMethod := candidate.Rows[id].Method == row.Method
		if (request.Operation == "accept" && sameMethod && candidate.ID == m.ID) || (request.Operation == "reset" && !sameMethod) {
			change.RetiredChecks = append(change.RetiredChecks, pending)
			delete(current.Pending, key)
			if e, ok := current.Progress[key]; ok {
				if change.RetiredEvidence == nil {
					change.RetiredEvidence = map[string]evidence{}
				}
				change.RetiredEvidence[key] = e
			}
			delete(current.Progress, key)
		}
	}

	slices.SortFunc(change.RetiredChecks, func(a, b check) int { return strings.Compare(a.key(), b.key()) })

	return change, nil
}
