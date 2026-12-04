package main

import (
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"

	"golang.org/x/perf/benchmath"
)

func median(values []float64) float64 {
	values = slices.Clone(values)
	slices.Sort(values)
	mid := len(values) / 2
	if len(values)%2 == 0 {
		return (values[mid-1] + values[mid]) / 2
	}

	return values[mid]
}

const changedMethod = "methodology changed; qualification pending"

func qualifies(p policy, s *store, current state, row series) (bool, string, error) {
	initial := current.Bootstrap[row.key()]
	qualified := initial == row.Method
	reason := "new series; qualification pending"
	if initial != "" && !qualified {
		reason = changedMethod
	}

	for _, r := range p.Rules {
		if !r.matches(row) {
			continue
		}

		switch r.Status {
		case "unqualified", "disabled":
			qualified, reason = false, r.Reason
		case "qualified":
			m, err := s.get(r.Run)
			if err != nil {
				return false, "", fmt.Errorf("load reviewed qualification run for %s: %w", row.key(), err)
			}

			reviewed, found := m.Rows[row.key()]
			qualified = found && reviewed.Method == row.Method
			reason = "series absent from reviewed qualification run"
			if found && !qualified {
				reason = changedMethod
			}
		}
	}

	return qualified, reason, nil
}

func (s *state) bootstrap(m *measurement, p policy, storage *store) error {
	for id, row := range m.Rows {
		s.Bootstrap[id] = row.Method
	}

	for id, row := range m.Rows {
		qualified, _, err := qualifies(p, storage, *s, row)
		if err != nil {
			return err
		}

		if qualified {
			s.Accepted.set(m.Environment.cohort(), id, m.ID)
		}
	}

	return nil
}

func screen(w io.Writer, p policy, s *store, current *state, candidate *measurement, refs map[string]string) error {
	for _, reference := range slices.Sorted(maps.Keys(refs)) {
		id := refs[reference]
		if id == "" || id == candidate.ID {
			continue
		}

		m, err := s.get(id)
		if err != nil {
			return err
		}

		if m.Environment.cohort() != candidate.Environment.cohort() {
			fmt.Fprintf(w, "- Incompatible environment for %s at `%s`\n", reference, m.SHA)

			continue
		}

		for _, name := range slices.Sorted(maps.Keys(m.Rows)) {
			if _, found := candidate.Rows[name]; !found && reference == "previous" {
				if replacement := p.Renames[name]; replacement != "" && candidate.Rows[replacement].Name != "" {
					fmt.Fprintf(w, "- Renamed `%s` to `%s`\n", name, replacement)
				} else {
					fmt.Fprintf(w, "- Missing from current inventory `%s`\n", name)
				}
			}
		}
	}

	for _, id := range slices.Sorted(maps.Keys(candidate.Rows)) {
		row := candidate.Rows[id]
		qualified, reason, err := qualifies(p, s, *current, row)
		if err != nil {
			return err
		}

		if !qualified {
			fmt.Fprintf(w, "- Unqualified `%s` (%s)\n", id, reason)

			continue
		}

		rowRefs := map[string]string{"accepted": current.Accepted.Cohorts[candidate.Environment.cohort()][id]}
		maps.Copy(rowRefs, refs)
		if rowRefs["accepted"] == "" {
			fmt.Fprintf(w, "- No accepted baseline for `%s`\n", id)
		}

		for _, metric := range metrics {
			if len(row.Values[metric]) == 0 {
				continue
			}

			if err := screenMetric(w, p, s, current, candidate, row, metric, rowRefs, true); err != nil {
				return err
			}
		}
	}

	return nil
}

func screenMetric(w io.Writer, p policy, storage *store, current *state, candidate *measurement, row series, metric string, refs map[string]string, trackRecovery bool) error {
	id := row.key()
	f, hasFinding := current.Findings[findingKey(row, metric, candidate)]
	limits := p.limits(row, metric)
	var comparisons = make(map[string]string)
	for _, label := range slices.Sorted(maps.Keys(refs)) {
		if ref := refs[label]; ref != "" && ref != candidate.ID {
			measurement, err := storage.get(ref)
			if err != nil {
				return err
			}
			if measurement.SourceID != "" {
				ref = measurement.SourceID
			}
			if existing := comparisons[ref]; existing != "" {
				comparisons[ref] = existing + ", " + label
			} else {
				comparisons[ref] = label
			}
		}
	}

	if trackRecovery && hasFinding && f.Latest.Outcome == "confirmed" && comparisons[f.Anchor] == "" {
		comparisons[f.Anchor] = "incident baseline"
	}

	regression := false
	var anchorScreen *evidence
	for _, ref := range slices.Sorted(maps.Keys(comparisons)) {
		base, err := storage.get(ref)
		if err != nil {
			return err
		}

		if base.SHA == candidate.SHA || (comparisons[ref] == "accepted" && base.At.After(candidate.At)) {
			continue
		}

		reference := comparisons[ref]
		older, found := base.Rows[id]
		if base.Environment.cohort() != candidate.Environment.cohort() {
			if strings.Contains(reference, "accepted") {
				fmt.Fprintf(w, "- Incompatible accepted environment for `%s`\n", id)
			}

			continue
		}

		if !found {
			continue
		}

		if older.Method != row.Method || len(older.Values[metric]) == 0 {
			fmt.Fprintf(w, "- Incompatible methodology or metric for `%s` %s versus %s\n", id, metric, reference)

			continue
		}

		e := describe(base, candidate, row, metric, reference, older.Values[metric], row.Values[metric])
		if hasFinding && f.Anchor == ref {
			anchorScreen = &e
		}

		if details, ok := w.(*screeningReport); ok {
			details.compared(reference, id)
		}
		e.P = unpairedP(older.Values[metric], row.Values[metric])
		warning := crosses(e, limits.Warning, limits.Floor)
		significant := crosses(e, limits.Significant, limits.Floor)
		improvement := -e.Absolute >= limits.Floor && e.Percent != nil && -*e.Percent >= limits.Warning
		switch {
		case !warning && !improvement:
			continue
		case e.P >= alpha:
			e.Outcome = "noisy"
		case significant:
			e.Outcome = "confirmation requested"
			if hasFinding && f.Latest.Outcome == "accepted" && f.Anchor == ref && f.Latest.Candidate.SHA == candidate.SHA {
				e.Outcome = "accepted change"
				break
			}

			request := check{Limits: limits, Series: id, Metric: metric, Base: ref, Candidate: candidate.ID, Reference: reference}
			if !current.enqueue(request) {
				e.Outcome = "previously evaluated comparison"
			}
			regression = true
		case warning:
			e.Outcome = "warning"
		case improvement:
			e.Outcome = "improvement"
		}

		if details, ok := w.(*screeningReport); ok {
			details.outcomes[e.Outcome]++
		}
		fmt.Fprintf(w, "- %s\n", summaryEvidence(e))
	}

	if trackRecovery && !regression && anchorScreen != nil && f.Latest.Outcome == "confirmed" && !crosses(*anchorScreen, limits.Warning, limits.Floor) {
		request := check{Limits: limits, Series: id, Metric: metric, Base: f.Anchor, Candidate: candidate.ID, Reference: "incident baseline", Recover: true}
		current.enqueue(request)
	}

	return nil
}

func describe(base, candidate *measurement, row series, metric, reference string, old, new []float64) evidence {
	e := evidence{
		At:        candidate.At,
		Base:      measurementRef{SHA: base.SHA, RunURL: base.RunURL, Environment: base.Environment},
		Candidate: measurementRef{SHA: candidate.SHA, RunURL: candidate.RunURL, Environment: candidate.Environment},
		Series:    seriesRef{Suite: candidate.Suite, Module: candidate.Module, Package: row.Package, Name: row.Name, Family: row.Family},
		Metric:    metric, Reference: reference,
		Old: median(old), New: median(new),
	}
	e.Absolute = e.New - e.Old
	if e.Old != 0 {
		percent := 100 * (e.Absolute / e.Old)
		e.Percent = &percent
	}

	return e
}

func crosses(e evidence, percent, floor float64) bool {
	return e.Absolute >= floor && (e.Percent == nil || *e.Percent >= percent)
}

func unpairedP(old, new []float64) float64 {
	thresholds := benchmath.DefaultThresholds
	comparison := benchmath.AssumeNothing.Compare(
		benchmath.NewSample(slices.Clone(old), &thresholds),
		benchmath.NewSample(slices.Clone(new), &thresholds),
	)

	return comparison.P
}

// signP tests for a consistent increase across independent paired processes.
// Zero differences are ties and carry no directional evidence.
func signP(differences []float64) float64 {
	positive, negative := 0, 0
	for _, value := range differences {
		switch {
		case value > 0:
			positive++
		case value < 0:
			negative++
		}
	}

	n := positive + negative
	var probability float64
	term := math.Exp2(float64(-n))
	for i := 0; i <= negative; i++ {
		probability += term
		term *= float64(n-i) / float64(i+1)
	}

	return min(probability, 1)
}

func holm(results []evidence) {
	slices.SortStableFunc(results, func(a, b evidence) int {
		switch {
		case a.P < b.P:
			return -1
		case a.P > b.P:
			return 1
		default:
			return 0
		}
	})

	var adjusted float64
	for i := range results {
		adjusted = max(adjusted, min(1, float64(len(results)-i)*results[i].P))
		results[i].AdjustedP = adjusted
	}
}

func summaryEvidence(e evidence) string {
	return fmt.Sprintf("%s `%s#%s` %s vs %s: %.5g → %.5g (%s; p=%.4g)",
		e.Outcome, e.Series.Package, e.Series.Name, e.Metric, e.Reference, e.Old, e.New, deltaText(e), e.P)
}

func deltaText(e evidence) string {
	delta := fmt.Sprintf("%+.5g absolute", e.Absolute)
	if e.Percent != nil {
		delta += fmt.Sprintf(", %+.2f%%", *e.Percent)
	}

	return delta
}

func screenRelease(w io.Writer, p policy, s *store, current *state, candidate *measurement, release string) error {
	for _, id := range slices.Sorted(maps.Keys(candidate.Rows)) {
		row := candidate.Rows[id]
		ok, _, err := qualifies(p, s, *current, row)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		for _, metric := range metrics {
			if len(row.Values[metric]) == 0 {
				continue
			}
			if err := screenMetric(w, p, s, current, candidate, row, metric, map[string]string{"stable": release}, false); err != nil {
				return err
			}
		}
	}
	return nil
}
