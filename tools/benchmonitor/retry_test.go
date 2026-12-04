package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAcceptedChangeDoesNotHideNewRegression(t *testing.T) {
	storage := newStore(t.TempDir(), "unit")
	state := loadTestState(t, storage)
	accepted := fixtureMeasurement(t, "100-1", "unit", "a", samples(140))
	better := fixtureMeasurement(t, "101-1", "unit", "b", samples(80))
	candidate := fixtureMeasurement(t, "102-1", "unit", "c", samples(120))
	stable := fixtureMeasurement(t, "99-1", "unit", "d", samples(84))
	for _, m := range []*measurement{accepted, better, stable} {
		storage.cache[m.ID] = m
	}
	if err := state.bootstrap(accepted, policy{}, storage); err != nil {
		t.Fatal(err)
	}
	state.Findings[findingKey(candidate.Rows[fixtureSeries], "ns/op", candidate)] = finding{Anchor: stable.ID, Latest: evidence{Outcome: "accepted", Candidate: measurementRef{SHA: accepted.SHA}}}
	if err := screen(io.Discard, policy{}, storage, &state, candidate, map[string]string{"previous": better.ID, "stable": stable.ID}); err != nil {
		t.Fatal(err)
	}
	if len(state.Pending) != 2 {
		t.Fatalf("expected independent previous and stable regressions: %+v", state.Pending)
	}
}

func TestStableReleaseSelection(t *testing.T) {
	releases := `[[{"tag_name":"v2.10.0+build.1","published_at":"now"},{"tag_name":"v2.10.0+build.2","published_at":"now"},{"tag_name":"v2.9.9","published_at":"now"}],[{"tag_name":"v2.11.0-beta.1","published_at":"now"},{"tag_name":"v2.12.0","draft":true,"published_at":"now"},{"tag_name":"v2.13.0","prerelease":true,"published_at":"now"},{"tag_name":"v2.14.0"},{"tag_name":"v2.015.0","published_at":"now"}]]`
	var result bytes.Buffer
	if err := latestRelease(strings.NewReader(releases), &result); err != nil || strings.TrimSpace(result.String()) != "v2.10.0+build.2" {
		t.Fatalf("latest release: %s, %v", result.String(), err)
	}
}

func TestTimedFixtureMethodChangesQualification(t *testing.T) {
	root := t.TempDir()
	pkg := testPackage{Dir: root, ImportPath: fixturePackage, Families: map[string]string{}}
	method := func(body string) string {
		writeFixture(t, filepath.Join(root, "bench_test.go"), "package fixture\nimport \"testing\"\ntype fixture struct{}\nfunc (*fixture) Read() int {"+body+"}\nfunc BenchmarkLookup(b *testing.B){var x interface{Read() int} = &fixture{};x.Read()}\n")
		if err := discoverFamilies(root, pkg, []string{"bench_test.go"}, policy{}); err != nil {
			t.Fatal(err)
		}
		return pkg.Families[fixtureFamily]
	}
	a := method("return 1")
	if a == method("return 2") {
		t.Fatal("interface-dispatched fixture method changed without invalidating measurement")
	}
	writeFixture(t, filepath.Join(root, "engine.go"), "package fixture\nfunc Product() int {return 2}")
	if method("return 1") != a {
		t.Fatal("runtime implementation invalidated benchmark")
	}
}

func TestPartialRetriesLateObservationAndMaintenance(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	for _, suite := range []string{"unit", "integration"} {
		writeFixture(t, chartPath(pages, suite), chartPrefix+`{"entries":{}}`)
	}
	base := fixtureMeasurement(t, "101-1", "unit", "a", samples(100))
	latest := fixtureMeasurement(t, "103-1", "unit", "c", samples(140))
	late := fixtureMeasurement(t, "102-2", "unit", "b", samples(105))
	publishFixture(t, root, pages, base)
	publishFixture(t, root, pages, latest)
	unit := newStore(pages, "unit")
	before := loadTestState(t, unit)
	if len(before.Pending) != 1 || len(loadTestState(t, newStore(pages, "integration")).Measured) != 0 {
		t.Fatal("suite publication was coupled")
	}
	op := maintenance{Operation: "accept", SourceRun: latest.ID, Series: "unit:" + fixtureSeries, Reason: "reviewed", ActionRun: "200-1", Reviewer: "maintainer", Requester: "maintainer", At: latest.At}
	if err := applyMaintenance(pages, policy{Epoch: "1"}, previewFixture(t, pages, policy{Epoch: "1"}, op)); err != nil {
		t.Fatal(err)
	}
	publishFixture(t, root, pages, late)
	publishFixture(t, root, pages, latest)
	publishFixture(t, root, pages, fixtureMeasurement(t, "103-2", "integration", "c", samples(12)))
	state := loadTestState(t, unit)
	if state.Previous[base.Environment.cohort()] != latest.ID || state.Accepted.Cohorts[latest.Environment.cohort()][fixtureSeries] != latest.ID || len(state.Measured) != 3 {
		t.Fatalf("out-of-order retry replaced newer state: %+v", state)
	}
	chartFile := cohortChartPath(pages, "unit", base.Environment.cohort())
	data := readChartFixture(t, chartFile)
	if points := data.Entries[chartName("unit")]; len(points) != 3 || points[1].Date != late.At.UnixMilli() {
		t.Fatalf("late observation duplicated or displaced newer chart entry: %+v", points)
	}
}

func TestConfirmationCheckpointsAndSeparateFamilies(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	state := loadTestState(t, s)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	m := fixtureMeasurement(t, "101-1", "unit", "b", samples(150))
	for _, meas := range []*measurement{base, m} {
		names := []string{"BenchmarkOther"}
		for n := range 351 {
			names = append(names, fmt.Sprintf("BenchmarkLookup/large-%d", n))
		}
		for _, name := range names {
			row := meas.Rows[fixtureSeries]
			row.Name = name
			row.Family = strings.Split(name, "/")[0]
			meas.Rows[row.key()] = row
		}
		s.cache[meas.ID] = meas
	}
	if err := state.bootstrap(base, policy{}, s); err != nil {
		t.Fatal(err)
	}
	if err := screen(io.Discard, policy{}, s, &state, m, nil); err != nil {
		t.Fatal(err)
	}
	first, rest := product{Progress: map[string]evidence{}}, product{Progress: map[string]evidence{}}
	for key, req := range state.Pending {
		row := m.Rows[req.Series]
		e := pairedEvidence(req, base, m, row, repeated(100, 16), repeated(150, 16), (policy{}).limits(row, req.Metric))
		e.PairEnvironment = m.Environment
		if strings.HasPrefix(row.Name, "BenchmarkLookup/large-") {
			rest.Progress[key] = e
		} else {
			first.Progress[key] = e
		}
	}
	if err := reconcileConfirmations(io.Discard, policy{}, s, &state, first); err != nil {
		t.Fatal(err)
	}
	if len(state.Progress) != 1 || len(state.Findings) != 1 || len(state.Pending) != 352 {
		t.Fatalf("incomplete family blocked unrelated family or became an incident: %+v", state)
	}
	if err := s.save(state); err != nil {
		t.Fatal(err)
	}
	state = loadTestState(t, s)
	if err := reconcileConfirmations(io.Discard, policy{}, s, &state, rest); err != nil {
		t.Fatal(err)
	}
	if len(state.Pending) != 0 || len(state.Findings) != 353 || len(state.Progress) != 0 {
		t.Fatal("checkpoint resume lost evidence")
	}
}

func readChartFixture(t *testing.T, path string) chartHistory {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var chart chartHistory
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte(chartPrefix)), &chart); err != nil {
		t.Fatal(err)
	}
	return chart
}

func TestCachedCandidateReportsQualificationDetails(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	writeFixture(t, chartPath(pages, "unit"), chartPrefix+`{"entries":{}}`)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	changed := base.Rows[fixtureSeries]
	changed.Name = "BenchmarkLookup/changed"
	base.Rows[changed.key()] = changed
	publishFixture(t, root, pages, base)

	candidate := fixtureMeasurement(t, "101-1", "unit", "b", samples(150))
	changed.Method = "changed"
	candidate.Rows[changed.key()] = changed
	added := candidate.Rows[fixtureSeries]
	added.Name = "BenchmarkLookup/new"
	candidate.Rows[added.key()] = added
	publishFixture(t, root, pages, candidate)
	storage := newStore(pages, "unit")
	before := loadTestState(t, storage)
	if len(before.Pending) != 1 {
		t.Fatalf("expected one confirmation for the qualified workload, got %d", len(before.Pending))
	}

	j := job{run: "102-1", suite: "unit", role: "candidate", sha: candidate.SHA, pages: pages, output: t.TempDir()}
	folder := t.TempDir()
	if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: j.run, Role: j.role, Suite: j.suite, SHA: j.sha, Measurement: candidate.ID}); err != nil {
		t.Fatal(err)
	}

	var summary bytes.Buffer
	if chart, err := stagePublication(j, folder, j.run, policy{}, &summary); err != nil || chart {
		t.Fatalf("cached publication produced chart=%v, error=%v", chart, err)
	}

	details, err := os.ReadFile(filepath.Join(j.output, "screening-details.md"))
	if err != nil {
		t.Fatal(err)
	}

	want := fmt.Sprintf("- Unqualified `%s` (%s)\n- Unqualified `%s` (new series; qualification pending)\n", changed.key(), changedMethod, added.key())
	if string(details) != want {
		t.Fatalf("cached qualification details:\n%s\nwant:\n%s", details, want)
	}

	for _, field := range []string{"Unqualified workloads: 1.", "Workloads with changed methodology: 1.", "| previous | Not reassessed | 0 |", "| accepted | 1 | 0 |"} {
		if !strings.Contains(summary.String(), field) {
			t.Errorf("missing %q in summary:\n%s", field, &summary)
		}
	}

	if strings.Contains(summary.String(), fixturePackage) || digest(loadTestState(t, storage).Pending) != digest(before.Pending) {
		t.Fatal("cached publication expanded the summary or changed pending confirmations")
	}
}

func TestLateStableReleaseUsesStoredCandidate(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	writeFixture(t, chartPath(pages, "unit"), chartPrefix+`{"entries":{}}`)
	candidate := fixtureMeasurement(t, "100-1", "unit", "a", samples(140))
	publishFixture(t, root, pages, candidate)
	release := fixtureMeasurement(t, "100-2", "unit", "b", samples(80))
	release.Release = "v2.1.1+build.1"
	j := job{scheduled: release.At, run: release.ID, role: "release", suite: "unit", sha: candidate.SHA, stableSHA: release.SHA, stableTag: release.Release, pages: pages, output: root}
	release.ID = "release-" + release.ID
	folder := filepath.Join(root, "release")
	source := newStore(filepath.Join(folder, "normalized"), "unit")
	if err := source.write(release); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: j.run, SHA: j.sha, Suite: j.suite, Role: j.role, Measurement: release.ID}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if chart, err := stagePublication(j, folder, j.run, policy{}, io.Discard); err != nil || chart {
			t.Fatalf("release produced chart=%v, error=%v", chart, err)
		}
	}
	state := loadTestState(t, newStore(pages, "unit"))
	if len(state.Pending) != 1 || state.Accepted.Cohorts[candidate.Environment.cohort()][fixtureSeries] != candidate.ID || state.Previous[candidate.Environment.cohort()] != candidate.ID {
		t.Fatalf("late release changed candidate history: %+v", state)
	}
	for _, req := range state.Pending {
		if req.Candidate != candidate.ID || req.Base != release.ID || req.Reference != "stable" {
			t.Fatalf("wrong comparison: %+v", req)
		}
	}

	j.run = "101-1"
	j.scheduled = j.scheduled.Add(24 * time.Hour)
	if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: j.run, SHA: j.sha, Suite: j.suite, Role: j.role, Measurement: release.ID}); err != nil {
		t.Fatal(err)
	}

	var summary bytes.Buffer
	if chart, err := stagePublication(j, folder, j.run, policy{}, &summary); err != nil || chart {
		t.Fatalf("cached release produced chart=%v, error=%v", chart, err)
	}

	for _, field := range []string{release.Suite, release.Release, release.SHA, release.ID, release.Environment.label(), "0 fresh comparisons"} {
		if !strings.Contains(summary.String(), field) {
			t.Errorf("missing %q in cached release summary: %s", field, &summary)
		}
	}

	if after := loadTestState(t, newStore(pages, j.suite)); digest(after) != digest(state) {
		t.Fatal("cached release changed published state")
	}

	moved := fixtureMeasurement(t, j.run, j.suite, "c", samples(80))
	moved.ID, moved.Release = "release-"+j.run, release.Release
	j.stableSHA, j.scheduled = moved.SHA, moved.At
	if err := source.write(moved); err != nil {
		t.Fatal(err)
	}

	if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: j.run, SHA: j.sha, Suite: j.suite, Role: j.role, Measurement: moved.ID}); err != nil {
		t.Fatal(err)
	}

	if _, err := stagePublication(j, folder, j.run, policy{}, io.Discard); err == nil || !strings.Contains(err.Error(), "published tag changed SHA") {
		t.Fatalf("expected a changed-tag error, got %v", err)
	}
}

func TestHarnessInputOnlyInvalidatesCallers(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "bench_test.go"), `package fixture
import ("testing"
"time"; helpers "example.org/test/harness")
func run(b *testing.B){helpers.Timed(b)}
func BenchmarkCaller(b *testing.B){run(b)}
func BenchmarkOther(b *testing.B){b.ReportAllocs()}
`)
	pkg := testPackage{Dir: dir, ImportPath: fixturePackage, Families: map[string]string{}}
	p := policy{Rules: []rule{{Package: fixturePackage, Inputs: []string{"harness.go"}, InputImport: "example.org/test/harness"}}}
	for _, text := range []string{"before", "after"} {
		caller, other := pkg.Families["BenchmarkCaller"], pkg.Families["BenchmarkOther"]
		writeFixture(t, filepath.Join(dir, "harness.go"), text)
		if err := discoverFamilies(dir, pkg, []string{"bench_test.go"}, p); err != nil {
			t.Fatal(err)
		}
		if text == "after" && (caller == pkg.Families["BenchmarkCaller"] || other != pkg.Families["BenchmarkOther"]) {
			t.Fatal("harness change did not invalidate just its callers")
		}
	}
}

func TestConfirmationAfterConcurrentAcceptance(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	writeFixture(t, chartPath(pages, "unit"), chartPrefix+`{"entries":{}}`)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	accepted := fixtureMeasurement(t, "101-1", "unit", "b", samples(140))
	inflight := fixtureMeasurement(t, "102-1", "unit", "c", samples(200))
	publishFixture(t, root, pages, base)
	publishFixture(t, root, pages, accepted)
	finishFixture(t, pages, accepted)
	op := maintenance{Operation: "accept", SourceRun: accepted.ID, Series: "unit:" + fixtureSeries, Reason: "intentional", ActionRun: "201-1", Requester: "owner", Reviewer: "owner", At: inflight.At.Add(time.Hour)}
	if err := applyMaintenance(pages, policy{Epoch: "1"}, previewFixture(t, pages, policy{Epoch: "1"}, op)); err != nil {
		t.Fatal(err)
	}
	publishFixture(t, root, pages, inflight)
	finishFixture(t, pages, inflight)
	state := loadTestState(t, newStore(pages, "unit"))
	f := state.Findings[findingKey(inflight.Rows[fixtureSeries], "ns/op", inflight)]
	if f.Latest.Outcome != "confirmed" || f.Latest.Candidate.SHA != inflight.SHA {
		t.Fatalf("approval hid in-flight regression: %+v", f)
	}
}

func TestRecoveryAfterDelayedConfirmation(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	writeFixture(t, chartPath(pages, "unit"), chartPrefix+`{"entries":{}}`)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	regression := fixtureMeasurement(t, "101-1", "unit", "b", samples(140))
	normal := fixtureMeasurement(t, "102-1", "unit", "c", samples(100))
	for _, m := range []*measurement{base, regression, normal} {
		publishFixture(t, root, pages, m)
	}
	finishFixture(t, pages, regression)
	state := loadTestState(t, newStore(pages, "unit"))
	if len(state.Pending) != 1 {
		t.Fatalf("expected targeted recovery for already measured SHA: %+v", state.Pending)
	}
	for _, req := range state.Pending {
		if !req.Recover || req.Candidate != normal.ID || req.Base != base.ID {
			t.Fatalf("wrong recovery check: %+v", req)
		}
	}
	finishFixture(t, pages, normal)
	state = loadTestState(t, newStore(pages, "unit"))
	if state.Findings[findingKey(normal.Rows[fixtureSeries], "ns/op", normal)].Latest.Outcome != "recovered" {
		t.Fatal("confirmed recovery was lost")
	}
}

func TestPendingChecksKeepReviewedThresholds(t *testing.T) {
	storage := newStore(t.TempDir(), "unit")
	state := loadTestState(t, storage)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	candidate := fixtureMeasurement(t, "101-1", "unit", "b", samples(120))
	storage.cache[base.ID] = base
	critical := policy{Rules: []rule{{Package: fixturePackage, Family: fixtureFamily, Critical: true}}}
	if err := state.bootstrap(base, critical, storage); err != nil {
		t.Fatal(err)
	}
	if err := screen(io.Discard, critical, storage, &state, candidate, nil); err != nil {
		t.Fatal(err)
	}
	if len(state.Pending) != 1 {
		t.Fatal("missing critical confirmation")
	}
	if err := storage.save(state); err != nil {
		t.Fatal(err)
	}
	stored := loadTestState(t, storage)
	for _, req := range stored.Pending {
		row := candidate.Rows[req.Series]
		changed := policy{}
		limits := req.limits(changed, row)
		if limits.Significant != 15 || limits.Warning != 5 || changed.limits(row, "ns/op").Significant != 25 {
			t.Fatalf("pending thresholds lost between batches: %+v", req)
		}
	}
}

func TestSameCommitInTwoCohorts(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	writeFixture(t, chartPath(pages, "unit"), chartPrefix+`{"entries":{}}`)
	a := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	b := fixtureMeasurement(t, "101-1", "unit", "a", samples(112))
	b.Environment.CPU = "new CPU"
	publishFixture(t, root, pages, a)
	publishFixture(t, root, pages, b)
	publishFixture(t, root, pages, b)
	for _, m := range []*measurement{a, b} {
		points := readChartFixture(t, cohortChartPath(pages, "unit", m.Environment.cohort())).Entries[chartName("unit")]
		if len(points) != 1 || points[0].Date != m.At.UnixMilli() {
			t.Fatalf("cohort %s: %+v", m.Environment.CPU, points)
		}
	}
}

func TestStableAliasSharesConfirmation(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	current := loadTestState(t, s)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	m := fixtureMeasurement(t, "101-1", "unit", "b", samples(140))
	alias := *base
	alias.ID, alias.SourceID, alias.Release = "release-102-1", base.ID, "v2.0.0"
	s.cache[base.ID], s.cache[m.ID], s.cache[alias.ID] = base, m, &alias
	current.Stable[alias.Environment.cohort()] = alias.ID
	var summary bytes.Buffer
	if err := publishRelease(job{}, policy{}, s, &current, &alias, &screeningReport{summary: &summary}); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{alias.ID, base.ID} {
		if !strings.Contains(summary.String(), "`"+id+"`") {
			t.Errorf("missing measurement %s in stable alias summary: %s", id, &summary)
		}
	}

	if err := current.bootstrap(base, policy{}, s); err != nil {
		t.Fatal(err)
	}
	if err := screen(io.Discard, policy{}, s, &current, m, map[string]string{"previous": base.ID}); err != nil {
		t.Fatal(err)
	}
	if err := screenRelease(io.Discard, policy{}, s, &current, m, alias.ID); err != nil {
		t.Fatal(err)
	}
	if len(current.Pending) != 1 {
		t.Fatalf("duplicated equivalent reference: %+v", current.Pending)
	}
	for _, req := range current.Pending {
		if req.Base != base.ID || req.Reference != "accepted, previous, stable" {
			t.Fatalf("missing reference labels: %+v", req)
		}
		e := pairedEvidence(req, base, m, m.Rows[fixtureSeries], repeated(100, 16), repeated(140, 16), req.Limits)
		e.PairEnvironment = m.Environment
		if err := reconcileConfirmations(io.Discard, policy{}, s, &current, product{Progress: map[string]evidence{req.key(): e}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := screenRelease(io.Discard, policy{}, s, &current, m, alias.ID); err != nil || len(current.Pending) != 0 {
		t.Fatalf("completed reference was requeued: %+v %v", current.Pending, err)
	}
}

func TestWorkerResumesOnlyInterruptedSelectors(t *testing.T) {
	root := t.TempDir()
	storage := newStore(root, "unit")
	current := loadTestState(t, storage)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	candidate := fixtureMeasurement(t, "101-1", "unit", "b", samples(150))
	runner := pairRunner{source: root, work: root, raw: root, binaries: map[string]string{}, inventories: map[string]workloads{}, roots: map[string]string{}}
	fail := filepath.Join(root, "interrupt")
	writeFixture(t, fail, "once")
	names := []string{"BenchmarkLookup/small", "BenchmarkLookup/large", "BenchmarkOther"}
	for _, m := range []*measurement{base, candidate} {
		inventory := fixtureInventory(root)
		inventory.Packages[fixturePackage].Families["BenchmarkOther"] = "original-method"
		var binary strings.Builder
		binary.WriteString("#!/bin/sh\nfor arg; do\ncase \"$arg\" in\n")
		for _, name := range names {
			row := m.Rows[fixtureSeries]
			row.Name, row.Family = name, strings.Split(name, "/")[0]
			m.Rows[row.key()] = row
			fmt.Fprintf(&binary, "%s)\n", shellQuote("-test.bench="+exactFilter(name)))
			fmt.Fprintf(&binary, "echo %s >> %s\n", shellQuote(name), shellQuote(filepath.Join(root, "history")))
			if name == "BenchmarkLookup/large" && m == candidate {
				fmt.Fprintf(&binary, "if [ -f %s ]; then exit 1; fi\n", shellQuote(fail))
			}
			fmt.Fprintf(&binary, "echo '%s-4 100 %g ns/op 0 B/op 0 allocs/op'\n;;\n", name, row.Values["ns/op"][0])
		}
		binary.WriteString("esac\ndone\n")
		bin := filepath.Join(root, m.ID)
		if err := os.WriteFile(bin, []byte(binary.String()), 0o755); err != nil {
			t.Fatal(err)
		}
		runner.binaries[m.SHA+"/"+fixturePackage] = bin
		runner.inventories[m.SHA+"/unit"] = inventory
		runner.roots[m.SHA] = root
		storage.cache[m.ID] = m
	}
	if err := current.bootstrap(base, policy{}, storage); err != nil {
		t.Fatal(err)
	}
	if err := screen(io.Discard, policy{}, storage, &current, candidate, nil); err != nil {
		t.Fatal(err)
	}
	run := func() product {
		t.Helper()
		var out product
		if err := collectConfirmations(context.Background(), io.Discard, policy{}, storage, current, &runner, &out, candidate.Environment, candidate.RunURL); err != nil {
			t.Fatal(err)
		}
		var checkpoint product
		if err := readJSON(filepath.Join(root, "product.json"), &checkpoint); err != nil {
			t.Fatal(err)
		}
		return checkpoint
	}
	first := run()
	if len(first.Progress) != 2 {
		t.Fatalf("incomplete selector entered checkpoint: %d complete", len(first.Progress))
	}
	if err := reconcileConfirmations(io.Discard, policy{}, storage, &current, first); err != nil {
		t.Fatal(err)
	}
	if len(current.Findings) != 1 || len(current.Pending) != 2 {
		t.Fatal("failed selector blocked the independent family")
	}
	if err := os.Remove(fail); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(root, "history"), "")
	next := run()
	entries, err := os.ReadFile(filepath.Join(root, "history"))
	if err != nil {
		t.Fatal(err)
	}
	order := strings.Fields(string(entries))
	if len(next.Progress) != 1 || len(order) != 2*pairCount {
		t.Fatalf("unexpected resumed work: %d checks, %d processes", len(next.Progress), len(order))
	}
	for _, name := range order {
		if name != "BenchmarkLookup/large" {
			t.Fatalf("repeated completed %s", name)
		}
	}
	if err := reconcileConfirmations(io.Discard, policy{}, storage, &current, next); err != nil {
		t.Fatal(err)
	}
	if len(current.Pending) != 0 || len(current.Findings) != 3 {
		t.Fatal("resumed family did not finish")
	}
}
