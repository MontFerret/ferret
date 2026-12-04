package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func archivedEnvironments(t *testing.T) (environment, environment) {
	t.Helper()
	var envs [2]environment
	if err := readJSON("testdata/december-cohorts.json", &envs); err != nil {
		t.Fatal(err)
	}
	return envs[0], envs[1]
}

func TestCohortCompatibility(t *testing.T) {
	amd, intel := archivedEnvironments(t)
	changes := []struct {
		edit func(*environment)
		name string
		same bool
	}{
		{name: "image revision", edit: func(e *environment) { e.ImageVersion = intel.ImageVersion }, same: true},
		{name: "CPU", edit: func(e *environment) { e.CPU = intel.CPU }, same: false},
		{name: "Go", edit: func(e *environment) { e.Go = "go1.27.0" }, same: false},
		{name: "settings", edit: func(e *environment) { e.Settings += "; changed" }, same: false},
		{name: "timing", edit: func(e *environment) { e.BenchTime = "1s" }, same: false},
	}
	for _, c := range changes {
		t.Run(c.name, func(t *testing.T) {
			e := amd
			c.edit(&e)
			if (amd.cohort() == e.cohort()) != c.same || (amd.differences(e) == "") != c.same {
				t.Fatalf("cohort or diagnostic disagrees: %s", amd.differences(e))
			}
		})
	}
}

func TestAcceptedMigrationPreservesEvidence(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	m := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	m.Environment, _ = archivedEnvironments(t)
	if err := s.write(m); err != nil {
		t.Fatal(err)
	}
	c := loadTestState(t, s)
	c.Bootstrap[fixtureSeries] = m.Rows[fixtureSeries].Method
	c.Measured[m.Environment.cohort()+"/"+m.SHA] = m.ID
	c.Previous[m.Environment.cohort()] = m.ID
	req := check{Series: fixtureSeries, Candidate: "101-1", Base: m.ID, Metric: "ns/op"}
	c.enqueue(req)
	e := evidence{Outcome: "confirmed", At: m.At, Candidate: measurementRef{Environment: m.Environment}}
	c.Progress[req.key()] = e
	c.Findings["historical"] = finding{Anchor: m.ID, Latest: e, Reported: e}
	c.Evaluated["old"] = true
	c.LastSelector["family"] = "selector"
	c.Cursor = "family"
	file := filepath.Join(s.root, "state.json")
	if err := s.save(c); err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := readJSON(file, &raw); err != nil {
		t.Fatal(err)
	}
	raw["Accepted"], _ = json.Marshal(map[string]string{fixtureSeries: m.ID})
	if err := writeJSON(file, raw); err != nil {
		t.Fatal(err)
	}
	migrated := loadTestState(t, s)
	if migrated.Accepted.Cohorts[m.Environment.cohort()][fixtureSeries] != m.ID {
		t.Fatal("lost original baseline")
	}
	if err := s.save(migrated); err != nil {
		t.Fatal(err)
	}
	var once map[string]json.RawMessage
	if err := readJSON(file, &once); err != nil {
		t.Fatal(err)
	}
	var oldWriter map[string]string
	if json.Unmarshal(once["Accepted"], &oldWriter) == nil {
		t.Fatal("legacy writer could read migrated state")
	}
	delete(raw, "Accepted")
	delete(once, "Accepted")
	if digest(raw) != digest(once) {
		t.Fatal("migration changed unrelated state or historical evidence")
	}
	first, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.save(loadTestState(t, s)); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("migration changed on retry", err)
	}
	for _, bad := range []map[string]string{{fixtureSeries: "999-1"}, {"missing workload": m.ID}, {fixtureSeries: "release-100-1"}} {
		raw["Accepted"], _ = json.Marshal(bad)
		if err := writeJSON(file, raw); err != nil {
			t.Fatal(err)
		}
		original, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.load(); err == nil || !strings.Contains(err.Error(), "migrate unit") {
			t.Fatal("missing explicit migration error", err)
		}
		after, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(original, after) {
			t.Fatal("failed migration wrote state", err)
		}
	}
}

func TestCohortLifecycleAndProtectedOnboarding(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	writeFixture(t, chartPath(pages, "unit"), chartPrefix+`{"entries":{}}`)
	amd, intel := archivedEnvironments(t)
	candidate := func(id, sha string, e environment, ns float64) *measurement {
		m := fixtureMeasurement(t, id, "unit", sha, samples(ns))
		m.Environment = e
		publishFixture(t, root, pages, m)
		return m
	}
	a := candidate("100-1", "a", amd, 100)
	b := candidate("101-1", "b", intel, 200)
	s := newStore(pages, "unit")
	c := loadTestState(t, s)
	if len(c.Pending) != 0 || len(c.Accepted.Cohorts) != 1 || c.Previous[intel.cohort()] != b.ID {
		t.Fatal("new CPU contaminated initial state")
	}
	slower := candidate("102-1", "c", amd, 150)
	finishFixture(t, pages, slower)
	c = loadTestState(t, s)
	key := findingKey(a.Rows[fixtureSeries], "ns/op", a)
	if c.Findings[key].Anchor != a.ID || c.Findings[key].Latest.Outcome != "confirmed" {
		t.Fatal("AMD regression lost", c.Findings)
	}
	intelSlower := candidate("103-1", "d", intel, 280)
	c = loadTestState(t, s)
	req := check{Candidate: intelSlower.ID, Base: b.ID, Series: fixtureSeries, Metric: "ns/op"}
	if c.Pending[req.key()].Reference != "previous" {
		t.Fatal("missing Intel previous comparison", c.Pending)
	}
	var result product
	var out bytes.Buffer
	if err := collectConfirmations(context.Background(), &out, policy{}, s, c, nil, &result, amd, ""); err != nil {
		t.Fatal(err)
	}
	if len(result.Progress) != 0 || !strings.Contains(out.String(), intel.CPU) || !strings.Contains(out.String(), amd.CPU) {
		t.Fatal("assigned runner did not defer with environmental differences", out.String())
	}
	if err := reconcileConfirmations(io.Discard, policy{}, s, &c, result); err != nil || c.Pending[req.key()].Candidate != intelSlower.ID {
		t.Fatal("deferral lost pending work", err)
	}
	finishFixture(t, pages, intelSlower)
	intelRecovery := candidate("104-1", "e", intel, 200)
	finishFixture(t, pages, intelRecovery)
	c = loadTestState(t, s)
	if c.Findings[key].Latest.Outcome != "confirmed" || c.Findings[findingKey(b.Rows[fixtureSeries], "ns/op", b)].Latest.Outcome != "recovered" {
		t.Fatal("recovery crossed cohorts", c.Findings)
	}
	api, issues := mockIssues(t)
	if err := reportIncidents(context.Background(), pages, api); err != nil {
		t.Fatal(err)
	}
	if len(issues.issues) != 1 || !strings.Contains(issues.issues[0].Body, amd.CPU) || !strings.Contains(issues.issues[0].Body, intel.CPU) {
		t.Fatal("family issue split or missing cohort evidence", issues.issues)
	}
	p := policy{Epoch: "1"}
	bulk := maintenance{Operation: "establish-missing", Suite: "unit", SourceRun: b.ID, ActionRun: "200-1", Requester: "requester", Reviewer: "approver", Reason: "onboard Intel"}
	approved := previewFixture(t, pages, p, bulk)
	revoked := p
	revoked.Rules = []rule{{Package: fixturePackage, Status: "unqualified", Reason: "review required"}}
	if err := applyMaintenance(pages, revoked, approved); err == nil || !strings.Contains(err.Error(), "differs from approved preview") {
		t.Fatal("stale qualification policy passed approval", err)
	}
	if state := loadTestState(t, s); len(state.Accepted.Cohorts) != 1 {
		t.Fatal("stale policy advanced state")
	}
	if err := applyMaintenance(pages, p, approved); err != nil {
		t.Fatal(err)
	}
	c = loadTestState(t, s)
	if c.Accepted.Cohorts[amd.cohort()][fixtureSeries] != a.ID || c.Accepted.Cohorts[intel.cohort()][fixtureSeries] != b.ID || c.Findings[key].Latest.Outcome != "confirmed" {
		t.Fatal("onboarding touched existing evidence")
	}
	approved.ActionRun = "200-2"
	if err := applyMaintenance(pages, p, approved); err != nil {
		t.Fatal("retry", err)
	}
	approved.ActionRun = "201-1"
	if err := applyMaintenance(pages, p, approved); err == nil {
		t.Fatal("stale preview applied")
	}
	fresh := previewFixture(t, pages, p, approved)
	if err := applyMaintenance(pages, p, fresh); err != nil {
		t.Fatal("empty onboarding", err)
	}
	var preview maintenance
	file := filepath.Join(root, "preview.json")
	if _, err := previewMaintenance(pages, p, fresh, file, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := readJSON(file, &preview); err != nil || len(preview.Changes) != 0 || len(preview.Excluded) != 1 || preview.Excluded[0].Reason != "accepted baseline already exists" {
		t.Fatal("bad exclusion", preview, err)
	}
}

func TestOnboardingExcludesUnqualifiedAndIncompatibleWorkloads(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	c := loadTestState(t, s)
	b := fixtureMeasurement(t, "101-1", "unit", "b", samples(100))
	_, b.Environment = archivedEnvironments(t)
	latest := fixtureMeasurement(t, "102-1", "unit", "c", samples(100))
	latest.Environment = b.Environment
	row := latest.Rows[fixtureSeries]
	row.Method = "changed"
	latest.Rows[fixtureSeries] = row
	s.cache[latest.ID] = latest
	c.Previous[b.Environment.cohort()] = latest.ID
	p := policy{Epoch: "1"}
	reason, err := onboardingExclusion(s, c, b, p, fixtureSeries)
	if err != nil || !strings.Contains(reason, "new series") {
		t.Fatal("unqualified series eligible", reason, err)
	}
	c.Bootstrap[fixtureSeries] = b.Rows[fixtureSeries].Method
	reason, err = onboardingExclusion(s, c, b, p, fixtureSeries)
	if err != nil || !strings.Contains(reason, "methodology") {
		t.Fatal("superseded methodology eligible", reason, err)
	}
	for _, scope := range []maintenance{{Operation: "establish-missing"}, {Operation: "establish-missing", Suite: "both"}, {Operation: "establish-missing", Suite: "unit", Series: "unit:" + fixtureSeries}, {Operation: "accept", Suite: "unit"}, {Operation: "reset", Suite: "unit"}} {
		scope.Reason, scope.SourceRun = "review", b.ID
		if _, err := planMaintenance(s.root, p, &scope); err == nil {
			t.Fatal("ambiguous scope", scope)
		}
	}
}

func TestEmptyOnboardingReplaysApprovedExclusions(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	writeFixture(t, chartPath(pages, "unit"), chartPrefix+`{"entries":{}}`)
	bootstrap := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	source := fixtureMeasurement(t, "101-1", "unit", "b", samples(100))
	bootstrap.Environment, source.Environment = archivedEnvironments(t)
	publishFixture(t, root, pages, bootstrap)
	publishFixture(t, root, pages, source)

	changed := fixtureMeasurement(t, "102-1", "unit", "c", samples(100))
	changed.Environment = source.Environment
	row := changed.Rows[fixtureSeries]
	row.Method = "changed"
	changed.Rows[fixtureSeries] = row
	publishFixture(t, root, pages, changed)

	p := policy{Epoch: "1"}
	req := maintenance{Operation: "establish-missing", Suite: "unit", SourceRun: source.ID, ActionRun: "200-1", Requester: "owner", Reviewer: "reviewer", Reason: "onboard Intel"}
	approved := previewFixture(t, pages, p, req)
	if err := applyMaintenance(pages, p, approved); err != nil {
		t.Fatal(err)
	}

	auditPath := filepath.Join(storePath, "maintenance", "200-1.json")
	if got := gitFixture(t, pages, "ls-files", "--others", "--exclude-standard"); strings.TrimSpace(got) != filepath.ToSlash(auditPath) {
		t.Fatalf("expected one new audit, got %q", got)
	}

	if got := gitFixture(t, pages, "diff", "--name-only"); got != "" {
		t.Fatalf("empty onboarding changed tracked files: %s", got)
	}

	var audit maintenance
	if err := readJSON(filepath.Join(pages, auditPath), &audit); err != nil {
		t.Fatal(err)
	}

	want := exclusion{fixtureSeries, "methodology absent or changed in latest cohort measurement"}
	if len(audit.Changes) != 0 || len(audit.Excluded) != 1 || audit.Excluded[0] != want ||
		audit.Preview != approved.Preview || audit.Requester != req.Requester || audit.Reviewer != req.Reviewer || audit.Reason != req.Reason {
		t.Fatalf("incomplete approval record: %+v", audit)
	}

	gitFixture(t, pages, "add", "--", auditPath)
	gitFixture(t, pages, "commit", "-m", "record approved exclusions")
	restored := fixtureMeasurement(t, "103-1", "unit", "d", samples(100))
	restored.Environment = source.Environment
	publishFixture(t, root, pages, restored)
	req.ActionRun = "200-2"
	retry := previewFixture(t, pages, p, req)
	if retry.Preview != approved.Preview {
		t.Fatal("retry changed the approved selection")
	}

	if err := applyMaintenance(pages, p, retry); err != nil {
		t.Fatal(err)
	}

	if got := gitFixture(t, pages, "status", "--porcelain"); got != "" {
		t.Fatalf("retry modified Pages: %s", got)
	}

	req.ActionRun = "201-1"
	fresh := previewFixture(t, pages, p, req)
	if err := applyMaintenance(pages, p, fresh); err != nil {
		t.Fatal(err)
	}

	c := loadTestState(t, newStore(pages, "unit"))
	if got := c.Accepted.Cohorts[source.Environment.cohort()][fixtureSeries]; got != source.ID {
		t.Fatalf("new dispatch accepted %q, want %q", got, source.ID)
	}
}

func TestNamedResetRetainsOtherCohortCheckpoints(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	c := loadTestState(t, s)
	amd, intel := archivedEnvironments(t)
	a := fixtureMeasurement(t, "100-1", "unit", "a", samples(200))
	a.Environment = amd
	b := fixtureMeasurement(t, "101-1", "unit", "b", samples(100))
	b.Environment = intel
	n := fixtureMeasurement(t, "102-1", "unit", "c", samples(140))
	n.Environment = intel
	row := n.Rows[fixtureSeries]
	row.Method = "reviewed-new-method"
	n.Rows[fixtureSeries] = row
	for _, m := range []*measurement{a, b, n} {
		s.cache[m.ID] = m
	}
	c.Accepted.set(amd.cohort(), fixtureSeries, a.ID)
	c.Accepted.set(intel.cohort(), fixtureSeries, b.ID)
	c.Previous[intel.cohort()] = n.ID
	c.Bootstrap[fixtureSeries] = row.Method
	for _, m := range []*measurement{a, b} {
		r := check{Series: fixtureSeries, Candidate: m.ID, Base: m.ID, Metric: "ns/op"}
		c.enqueue(r)
		c.Progress[r.key()] = evidence{At: m.At}
	}
	change, err := changeBaseline(s, &c, n, policy{Epoch: "1"}, maintenance{Operation: "reset"}, fixtureSeries)
	if err != nil || len(change.RetiredChecks) != 1 || change.RetiredChecks[0].Candidate != b.ID || len(change.RetiredEvidence) != 1 || len(c.Pending) != 1 || len(c.Progress) != 1 || c.Accepted.Cohorts[amd.cohort()][fixtureSeries] != a.ID {
		t.Fatal("reset crossed cohort boundary", change, err)
	}
}

func TestChartRetentionPerCohort(t *testing.T) {
	pages := t.TempDir()
	m := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	h := chartHistory{Entries: map[string][]chartPoint{}}
	for i := range 20 {
		h.Entries[chartName("unit")] = append(h.Entries[chartName("unit")], chartPoint{Date: m.At.Add(time.Duration(i) * time.Hour).UnixMilli(), Commit: json.RawMessage(`{"id":"old"}`)})
	}
	if err := writeChart(cohortChartPath(pages, "unit", m.Environment.cohort()), h); err != nil {
		t.Fatal(err)
	}
	m.At = m.At.Add(-time.Hour)
	if ok, err := prepareChart(pages, t.TempDir(), m); err != nil || ok {
		t.Fatal("older point displaced retained dates", ok, err)
	}
}

func TestStableAndConfirmationRequireMatchingCohorts(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	c := loadTestState(t, s)
	amd, intel := archivedEnvironments(t)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	candidate := fixtureMeasurement(t, "101-1", "unit", "b", samples(180))
	base.Environment, candidate.Environment = amd, intel
	s.cache[base.ID], s.cache[candidate.ID] = base, candidate
	c.Bootstrap[fixtureSeries] = candidate.Rows[fixtureSeries].Method
	if err := screenRelease(io.Discard, policy{}, s, &c, candidate, base.ID); err != nil || len(c.Pending) != 0 {
		t.Fatal("cross-CPU stable comparison", err, c.Pending)
	}
	r := check{Series: fixtureSeries, Metric: "ns/op", Base: base.ID, Candidate: candidate.ID, Reference: "stable"}
	c.enqueue(r)
	row := candidate.Rows[fixtureSeries]
	e := pairedEvidence(r, base, candidate, row, repeated(100, pairCount), repeated(180, pairCount), r.limits(policy{}, row))
	e.PairEnvironment = intel
	if err := reconcileConfirmations(io.Discard, policy{}, s, &c, product{Progress: map[string]evidence{r.key(): e}}); err == nil || len(c.Findings) != 0 {
		t.Fatal("cross-CPU evidence produced a finding", err)
	}
}

func TestLegacyCheckpointCollisionFailsExplicitly(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	c := loadTestState(t, s)
	r := check{Series: fixtureSeries, Metric: "ns/op", Base: "100-1", Candidate: "101-1", Reference: "previous"}
	c.Pending["old-previous"] = r
	r.Reference = "accepted"
	c.Pending["old-accepted"] = r
	c.Progress["old-previous"] = evidence{Old: 100}
	c.Progress["old-accepted"] = evidence{Old: 110}
	if err := s.save(c); err != nil {
		t.Fatal(err)
	}
	if _, err := s.load(); err == nil || !strings.Contains(err.Error(), "conflicting legacy confirmation evidence") {
		t.Fatal("lost conflicting checkpoints", err)
	}
	c.Progress["old-accepted"] = evidence{Old: 100}
	if err := s.save(c); err != nil {
		t.Fatal(err)
	}
	got := loadTestState(t, s)
	if len(got.Pending) != 1 || len(got.Progress) != 1 || got.Progress[r.key()].Reference != "accepted, previous" {
		t.Fatal("legacy evidence did not migrate deterministically", got)
	}
}
