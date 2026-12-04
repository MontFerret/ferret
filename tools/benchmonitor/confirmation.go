package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type (
	checkGroup struct {
		candidate *measurement
		checks    []check
	}

	pairRunner struct {
		binaries    map[string]string
		roots       map[string]string
		inventories map[string]workloads
		source      string
		work        string
		raw         string
		policy      policy
	}
)

// Keep each selector's sixteen pairs on one machine. Alternate families between
// selectors and resume at the next family when a nightly budget expires.
func collectConfirmations(ctx context.Context, w io.Writer, p policy, storage *store, current state, runner *pairRunner, result *product, env environment, runURL string) error {
	groups := make(map[string]map[string][]check)
	incompatible := make(map[string]int)
	for key, req := range current.Pending {
		if _, done := current.Progress[key]; done {
			continue
		}
		m, err := storage.get(req.Candidate)
		if err != nil {
			return err
		}
		if env.cohort() != m.Environment.cohort() {
			incompatible[m.Environment.differences(env)]++
			continue
		}
		row := m.Rows[req.Series]
		qualified, _, err := qualifies(p, storage, current, row)
		if err != nil {
			return err
		}
		if !qualified {
			continue
		}
		family := req.Candidate + "/" + row.Package + "#" + row.Family
		if groups[family] == nil {
			groups[family] = make(map[string][]check)
		}
		selector := req.Base + "/" + req.Series
		groups[family][selector] = append(groups[family][selector], req)
	}
	for _, diff := range slices.Sorted(maps.Keys(incompatible)) {
		fmt.Fprintf(w, "- Deferred %d confirmation checks on this incompatible runner (%s).\n", incompatible[diff], diff)
	}
	names := slices.Sorted(maps.Keys(groups))
	start := 0
	for start < len(names) && names[start] <= current.Cursor {
		start++
	}
	names = append(slices.Clone(names[start:]), names[:start]...)
	result.Progress = make(map[string]evidence)
	for len(groups) > 0 && ctx.Err() == nil {
		for _, name := range names {
			selectors := groups[name]
			if len(selectors) == 0 || ctx.Err() != nil {
				continue
			}
			// Completed selectors disappear from future work. Rotate failed selectors too.
			keys := slices.Sorted(maps.Keys(selectors))
			index := 0
			for index < len(keys) && keys[index] <= current.LastSelector[name] {
				index++
			}
			selector := keys[index%len(keys)]
			checks := selectors[selector]
			delete(selectors, selector)
			if len(selectors) == 0 {
				delete(groups, name)
			}
			if result.LastSelector == nil {
				result.LastSelector = make(map[string]string)
			}
			result.LastSelector[name] = selector
			result.Cursor = name
			limit, cancel := context.WithTimeout(ctx, 20*time.Minute)
			err := measureSelector(limit, p, storage, runner, checks, result.Progress, env, runURL)
			cancel()
			if err != nil {
				fmt.Fprintf(w, "- Deferred %s: %v\n", selector, err)
			}
			if err := writeJSON(filepath.Join(runner.raw, "product.json"), result); err != nil {
				return err
			}
		}
	}
	fmt.Fprintf(w, "Completed %d of %d pending checks on this runner.\n", len(result.Progress), len(current.Pending))
	return nil
}

func measureSelector(ctx context.Context, p policy, storage *store, runner *pairRunner, checks []check, progress map[string]evidence, env environment, url string) error {
	first := checks[0]
	base, err := storage.get(first.Base)
	if err != nil {
		return err
	}
	candidate, err := storage.get(first.Candidate)
	if err != nil {
		return err
	}
	row := candidate.Rows[first.Series]
	if base.Environment.cohort() != env.cohort() || candidate.Environment.cohort() != env.cohort() || base.Rows[first.Series].Method != row.Method {
		return fmt.Errorf("incompatible confirmation references")
	}
	old, newer, err := runner.pairs(ctx, base, candidate, row)
	if err != nil {
		return err
	}
	for _, req := range checks {
		before, after := old.Values[req.Metric], newer.Values[req.Metric]
		if len(before) != pairCount || len(after) != pairCount {
			return fmt.Errorf("incomplete pairs for %s", req.Metric)
		}
		e := pairedEvidence(req, base, candidate, row, before, after, req.limits(p, row))
		e.PairEnvironment, e.ConfirmationURL = env, url
		progress[req.key()] = e
	}
	return nil
}

// The writer reconciles checkpoints with the pending requests that still exist
// after any protected maintenance. Holm is applied to a complete family.
func reconcileConfirmations(w io.Writer, p policy, storage *store, current *state, result product) error {
	if result.Cursor != "" {
		current.Cursor = result.Cursor
	}
	for family, selector := range result.LastSelector {
		current.LastSelector[family] = selector
	}
	groups := make(map[string]*checkGroup)
	for key, req := range current.Pending {
		m, err := storage.get(req.Candidate)
		if err != nil {
			return err
		}
		row := m.Rows[req.Series]
		qualified, reason, err := qualifies(p, storage, *current, row)
		if err != nil {
			return err
		}
		if !qualified {
			fmt.Fprintf(w, "- Retired unqualified check %s (%s)\n", req.Series, reason)
			delete(current.Pending, key)
			delete(current.Progress, key)
			continue
		}
		if e, ok := result.Progress[key]; ok {
			base, err := storage.get(req.Base)
			if err != nil {
				return err
			}
			if base.Environment.cohort() != m.Environment.cohort() || base.Rows[req.Series].Method != row.Method || e.Base.Environment.cohort() != base.Environment.cohort() || e.Candidate.Environment.cohort() != m.Environment.cohort() || e.Base.SHA != base.SHA || e.Candidate.SHA != m.SHA || e.Metric != req.Metric || e.Series.Name != row.Name || e.Series.Package != row.Package || e.Pairs != pairCount || e.PairEnvironment.cohort() != m.Environment.cohort() {
				return fmt.Errorf("invalid confirmation for %s", key)
			}
			if _, done := current.Progress[key]; !done {
				current.Progress[key] = e
			}
		}
		family := req.Candidate + "/" + row.Package + "#" + row.Family
		if groups[family] == nil {
			groups[family] = &checkGroup{candidate: m}
		}
		groups[family].checks = append(groups[family].checks, req)
	}
	for family := range current.LastSelector {
		if groups[family] == nil {
			delete(current.LastSelector, family)
		}
	}
	for _, family := range slices.Sorted(maps.Keys(groups)) {
		g := groups[family]
		var results []evidence
		requests := make(map[string]check)
		for _, req := range g.checks {
			if e, ok := current.Progress[req.key()]; ok {
				e.Reference = req.Reference
				results = append(results, e)
				requests[resultKey(e)] = req
			}
		}
		if len(results) == len(g.checks) {
			applyConfirmation(w, p, current, g.candidate, results, requests)
			if err := checkLatestRecovery(p, storage, current, g); err != nil {
				return err
			}
			delete(current.LastSelector, family)
		}
	}
	return nil
}

// A delayed confirmation can arrive after a newer successful measurement was screened.
func checkLatestRecovery(p policy, storage *store, current *state, group *checkGroup) error {
	prior := group.candidate
	latestID := current.Previous[prior.Environment.cohort()]
	if latestID == "" || latestID == prior.ID {
		return nil
	}
	latest, err := storage.get(latestID)
	if err != nil {
		return err
	}
	if !latest.At.After(prior.At) {
		return nil
	}

	for _, req := range group.checks {
		row, ok := latest.Rows[req.Series]
		if !ok || row.Method != prior.Rows[req.Series].Method || len(row.Values[req.Metric]) == 0 {
			continue
		}
		f := current.Findings[findingKey(row, req.Metric, latest)]
		if f.Latest.Outcome != "confirmed" || f.Latest.Candidate.SHA != prior.SHA {
			continue
		}
		anchor, err := storage.get(f.Anchor)
		if err != nil {
			return err
		}
		if anchor.Environment.cohort() != latest.Environment.cohort() || anchor.Rows[req.Series].Method != row.Method {
			continue
		}
		before := anchor.Rows[req.Series].Values[req.Metric]
		if len(before) == 0 {
			continue
		}
		limits := p.limits(row, req.Metric)
		e := describe(anchor, latest, row, req.Metric, "incident baseline", before, row.Values[req.Metric])
		if !crosses(e, limits.Warning, limits.Floor) {
			recovery := check{Limits: limits, Candidate: latest.ID, Base: f.Anchor, Series: req.Series, Metric: req.Metric, Reference: "incident baseline", Recover: true}
			current.enqueue(recovery)
		}
	}
	return nil
}

func applyConfirmation(w io.Writer, p policy, current *state, candidate *measurement, results []evidence, requests map[string]check) {
	holm(results)
	confirmed := make(map[string]bool)
	for _, result := range results {
		req := requests[resultKey(result)]
		if result.Outcome == "confirmed" && result.AdjustedP < alpha {
			confirmed[req.Series+" "+req.Metric] = true
		}
	}

	for _, result := range results {
		req := requests[resultKey(result)]
		current.Evaluated[req.key()] = true
		delete(current.Pending, req.key())
		delete(current.Progress, req.key())
		id := req.Series + " " + req.Metric
		if result.AdjustedP >= alpha || (result.Outcome == "recovered" && confirmed[id]) {
			result.Outcome = "inconclusive confirmation"
		}

		fmt.Fprintf(w, "- %s; Holm p=%.4g (%d pairs)\n", summaryEvidence(result), result.AdjustedP, result.Pairs)
		if result.Outcome == "confirmed" || result.Outcome == "recovered" {
			row := candidate.Rows[req.Series]
			current.recordFinding(findingKey(row, req.Metric, candidate), req.Base, result, req.limits(p, row))
		}
	}
}

func pairedEvidence(req check, base, candidate *measurement, row series, before, after []float64, limits threshold) evidence {
	result := describe(base, candidate, row, req.Metric, req.Reference, before, after)
	result.Pairs = len(before)
	result.Outcome = "inconclusive confirmation"
	diffs := make([]float64, len(before))
	for i := range diffs {
		diffs[i] = after[i] - before[i]
		if req.Recover {
			margin := max(limits.Floor, before[i]*limits.Warning/100)
			diffs[i] = margin - diffs[i]
		}
	}

	result.P = signP(diffs)
	if req.Recover && !crosses(result, limits.Warning, limits.Floor) {
		result.Outcome = "recovered"
	} else if !req.Recover && crosses(result, limits.Significant, limits.Floor) {
		result.Outcome = "confirmed"
	}

	return result
}

func resultKey(result evidence) string {
	return strings.Join([]string{result.Base.SHA, result.Series.Package, result.Series.Name, result.Metric, result.Reference}, "#")
}

func (s *state) recordFinding(id, anchor string, result evidence, limits threshold) {
	f, found := s.Findings[id]
	if found && result.At.Before(f.Latest.At) {
		return
	}

	if found && result.At.Equal(f.Latest.At) && result.Outcome == f.Latest.Outcome && result.P >= f.Latest.P {
		return
	}

	if !found || f.Latest.Outcome == "accepted" || f.Latest.Outcome == "recovered" {
		f.Anchor = anchor
	}

	f.Latest = result
	change := result.New - f.Reported.New
	deltaIsMaterial := abs(change) >= limits.Floor &&
		(f.Reported.New == 0 || 100*abs(change)/f.Reported.New >= limits.Warning)

	if !found || result.Outcome != f.Reported.Outcome || deltaIsMaterial {
		f.Reported = result
	}

	s.Findings[id] = f
}

func abs(v float64) float64 {
	return max(v, -v)
}

func (r *pairRunner) pairs(ctx context.Context, base, candidate *measurement, row series) (series, series, error) {
	var out [2]series
	arms := [2]*measurement{base, candidate}
	bins := [2]string{}
	roots := [2]string{}
	inventories := [2]workloads{}
	for i, arm := range arms {
		var err error
		bins[i], roots[i], inventories[i], err = r.prepare(ctx, arm, row)
		if err != nil {
			return out[0], out[1], err
		}

		if inventories[i].Packages[row.Package].Families[row.Family] != row.Method {
			return out[0], out[1], fmt.Errorf("benchmark methodology differs at %s", arm.SHA)
		}

		out[i] = row
		out[i].Values = make(map[string][]float64)
	}

	rawDir := filepath.Join(r.raw, "confirmation", digest([]string{base.ID, candidate.ID, row.key()})[:16])
	if err := os.MkdirAll(rawDir, 0o755); err != nil {
		return out[0], out[1], err
	}

	for i := range pairCount {
		for _, arm := range []int{i % 2, (i + 1) % 2} {
			filename := filepath.Join(rawDir, fmt.Sprintf("pair-%02d-%s.txt", i+1, []string{"baseline", "candidate"}[arm]))
			data, err := pairedSample(ctx, bins[arm], roots[arm], filename, row, inventories[arm], candidate.Environment)
			if err != nil {
				return out[0], out[1], err
			}

			for metric, values := range data.Values {
				out[arm].Values[metric] = append(out[arm].Values[metric], values[0])
			}
		}
	}

	return out[0], out[1], nil
}

func pairedSample(ctx context.Context, binary, root, file string, row series, w workloads, env environment) (series, error) {
	raw, err := os.Create(file)
	if err != nil {
		return series{}, err
	}
	defer raw.Close()

	err = runCmd(ctx, root, raw, binary, "-test.run=^$", "-test.bench="+exactFilter(row.Name), "-test.benchmem", "-test.count=1", "-test.timeout="+env.Timeout, "-test.benchtime="+env.BenchTime)
	if err != nil {
		return series{}, err
	}

	results, err := parseFile(file, row.Package, w)
	if err != nil {
		return series{}, err
	}

	found, ok := results[row.key()]
	if !ok {
		return series{}, fmt.Errorf("targeted run did not measure %s", row.key())
	}

	return found, nil
}

func (r *pairRunner) prepare(ctx context.Context, m *measurement, row series) (string, string, workloads, error) {
	root, err := r.checkout(ctx, m.SHA)
	if err != nil {
		return "", "", workloads{}, err
	}

	key := m.SHA + "/" + m.Suite
	w, found := r.inventories[key]
	if !found {
		w, err = inventory(ctx, root, m.Suite, r.policy)
		if err != nil {
			return "", "", workloads{}, err
		}

		r.inventories[key] = w
	}

	pkg := w.Packages[row.Package]
	if pkg.Dir == "" {
		return "", "", workloads{}, fmt.Errorf("package %s is absent at %s", row.Package, m.SHA)
	}

	key = m.SHA + "/" + row.Package
	bin := r.binaries[key]
	if bin == "" {
		bin = filepath.Join(r.work, "test-"+digest(key)[:16])
		if err := runCmd(ctx, root, os.Stderr, "go", "test", "-c", "-o", bin, row.Package); err != nil {
			return "", "", workloads{}, err
		}

		r.binaries[key] = bin
	}

	return bin, pkg.Dir, w, nil
}

func (r *pairRunner) checkout(ctx context.Context, sha string) (string, error) {
	if !shaPattern.MatchString(sha) {
		return "", fmt.Errorf("invalid SHA %q", sha)
	}

	if root := r.roots[sha]; root != "" {
		return root, nil
	}

	root := filepath.Join(r.work, sha)
	if err := runCmd(ctx, r.source, io.Discard, "git", "cat-file", "-e", sha+"^{commit}"); err != nil {
		if err := runCmd(ctx, r.source, os.Stderr, "git", "fetch", "--no-tags", "--depth=1", "origin", sha); err != nil {
			return "", err
		}
	}

	if err := runCmd(ctx, r.source, os.Stderr, "git", "worktree", "add", "--detach", root, sha); err != nil {
		return "", err
	}

	r.roots[sha] = root

	return root, nil
}

func (r *pairRunner) close() {
	for _, root := range r.roots {
		if root != r.source {
			_ = runCmd(context.Background(), r.source, os.Stderr, "git", "worktree", "remove", "--force", root)
		}
	}
}
