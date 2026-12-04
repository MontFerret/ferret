package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const fixtureModule = "github.com/example/fixture"
const fixturePackage = fixtureModule + "/pkg/example"
const fixtureFamily = "BenchmarkLookup"
const fixtureSeries = fixturePackage + "#" + fixtureFamily + "/small"

func TestScreening(t *testing.T) {
	tests := []struct {
		name    string
		want    string
		old     []float64
		current []float64
		checks  int
	}{
		{name: "unchanged", old: samples(100), current: samples(100)},
		{name: "below warning", old: samples(100), current: samples(109)},
		{name: "warning", old: samples(100), current: samples(112), want: "warning"},
		{name: "significant", old: samples(100), current: samples(130), want: "confirmation requested", checks: 1},
		{name: "noisy", old: []float64{50, 150, 200, 70, 75}, current: []float64{65, 160, 130, 150, 180}, want: "noisy"},
		{name: "improvement", old: samples(100), current: samples(75), want: "improvement"},
		{name: "improvement below warning", old: samples(100), current: samples(90.5)},
		{name: "zero unchanged", old: samples(0), current: samples(0)},
		{name: "zero below floor", old: samples(0), current: samples(0.5)},
		{name: "zero crosses floor", old: samples(0), current: samples(1), want: "+1 absolute", checks: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			storage := newStore(t.TempDir(), "unit")
			current := loadTestState(t, storage)
			old := fixtureMeasurement(t, "10-1", "unit", "a", tc.old)
			candidate := fixtureMeasurement(t, "11-1", "unit", "b", tc.current)
			storage.cache[old.ID] = old
			if err := current.bootstrap(old, policy{}, storage); err != nil {
				t.Fatal(err)
			}

			var output bytes.Buffer
			err := screen(&output, policy{}, storage, &current, candidate, map[string]string{"previous": old.ID})
			if err != nil || len(current.Pending) != tc.checks || !strings.Contains(output.String(), tc.want) {
				t.Fatalf("screen: pending=%d err=%v output=%s", len(current.Pending), err, &output)
			}

			if tc.want == "" && output.Len() != 0 {
				t.Fatalf("unexpected comparison output: %s", &output)
			}
		})
	}
}

func TestCumulativeAndIncompatibleComparisons(t *testing.T) {
	storage := newStore(t.TempDir(), "unit")
	current := loadTestState(t, storage)
	accepted := fixtureMeasurement(t, "10-1", "unit", "a", samples(100))
	previous := fixtureMeasurement(t, "11-1", "unit", "b", samples(114))
	newer := fixtureMeasurement(t, "12-1", "unit", "c", samples(127))
	storage.cache[accepted.ID], storage.cache[previous.ID] = accepted, previous
	if err := current.bootstrap(accepted, policy{}, storage); err != nil {
		t.Fatal(err)
	}

	if err := screen(io.Discard, policy{}, storage, &current, newer, map[string]string{"previous": previous.ID}); err != nil {
		t.Fatal(err)
	}

	for _, check := range current.Pending {
		if check.Base != accepted.ID || check.Reference != "accepted" {
			t.Fatalf("wrong cumulative reference: %+v", check)
		}
	}

	if len(current.Pending) != 1 || current.Accepted.Cohorts[accepted.Environment.cohort()][fixtureSeries] != accepted.ID {
		t.Fatalf("cumulative regression was lost: %+v", current)
	}

	clear(current.Pending)
	newer.Environment.CPU = "different host"
	var output bytes.Buffer
	if err := screen(&output, policy{}, storage, &current, newer, map[string]string{"previous": previous.ID}); err != nil {
		t.Fatal(err)
	}

	if len(current.Pending) != 0 || !strings.Contains(output.String(), "Incompatible environment") {
		t.Fatalf("incompatible screen: %s %+v", &output, current.Pending)
	}
}

func TestSyntheticNightlyPublicationAndIncidentLifecycle(t *testing.T) {
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	gitFixture(t, root, "init", "--initial-branch=gh-pages", pages)
	for _, suite := range []string{"unit", "integration"} {
		if err := os.MkdirAll(filepath.Dir(chartPath(pages, suite)), 0o755); err != nil {
			t.Fatal(err)
		}

		writeFixture(t, chartPath(pages, suite), chartPrefix+`{"entries":{"`+chartName(suite)+`":[{"commit":{"id":"old-chart-sha"}}]}}`+"\n")
	}

	gitFixture(t, pages, "add", ".")
	gitFixture(t, pages, "commit", "-m", "existing chart history")
	initial := strings.TrimSpace(gitFixture(t, pages, "rev-parse", "HEAD"))
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	publishFixture(t, root, pages, base)
	candidate := fixtureMeasurement(t, "101-1", "unit", "b", samples(140))
	publishFixture(t, root, pages, candidate)
	finishFixture(t, pages, candidate)

	gitFixture(t, pages, "merge-base", "--is-ancestor", initial, "HEAD")
	charts, err := os.ReadFile(cohortChartPath(pages, "unit", "legacy"))
	if err != nil || !bytes.Contains(charts, []byte("old-chart-sha")) {
		t.Fatalf("chart history missing: %s %v", charts, err)
	}

	api, fake := mockIssues(t)
	ctx := context.Background()
	for range 2 {
		if err := reportIncidents(ctx, pages, api); err != nil {
			t.Fatal(err)
		}
	}

	if len(fake.issues) != 1 || fake.edits != 0 || !strings.Contains(fake.issues[0].Body, "Holm p=") ||
		!strings.Contains(fake.issues[0].Body, "#artifacts") || !strings.Contains(fake.issues[0].Body, base.SHA) {
		t.Fatalf("issue evidence or deduplication failed: %+v", fake)
	}

	newer := fixtureMeasurement(t, "102-1", "unit", "c", samples(141))
	publishFixture(t, root, pages, newer)
	finishFixture(t, pages, newer)
	if err := reportIncidents(ctx, pages, api); err != nil || fake.edits != 0 {
		t.Fatalf("identical persistent evidence changed issue: edits=%d err=%v", fake.edits, err)
	}

	recovered := fixtureMeasurement(t, "103-1", "unit", "d", samples(100))
	publishFixture(t, root, pages, recovered)
	finishFixture(t, pages, recovered)
	if err := reportIncidents(ctx, pages, api); err != nil || fake.edits != 1 || fake.issues[0].State != "open" ||
		!strings.Contains(fake.issues[0].Body, "recovered") {
		t.Fatalf("recovery report: edits=%d issue=%+v err=%v", fake.edits, fake.issues, err)
	}

	fake.issues[0].State, fake.issues[0].ClosedAt = "closed", recovered.At.Add(time.Minute)
	recurring := fixtureMeasurement(t, "104-1", "unit", "e", samples(145))
	publishFixture(t, root, pages, recurring)
	finishFixture(t, pages, recurring)
	if err := reportIncidents(ctx, pages, api); err != nil || len(fake.issues) != 2 ||
		!strings.Contains(fake.issues[1].Body, "Previous incident #1") {
		t.Fatalf("new episode: issues=%+v err=%v", fake.issues, err)
	}
}

func TestInterleavedConfirmation(t *testing.T) {
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	candidate := fixtureMeasurement(t, "101-1", "unit", "b", samples(140))
	root := t.TempDir()
	row := candidate.Rows[fixtureSeries]
	history := filepath.Join(root, "order")
	runner := pairRunner{work: root, raw: root, roots: make(map[string]string), inventories: make(map[string]workloads), binaries: make(map[string]string)}
	for _, m := range []*measurement{base, candidate} {
		binary := filepath.Join(root, m.ID)
		value := m.Rows[fixtureSeries].Values["ns/op"][0]
		data := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' %s >> %s\nprintf '%%s\\n' 'BenchmarkLookup/small-4 100 %.2f ns/op'\n",
			shellQuote(m.ID), shellQuote(history), value)
		if err := os.WriteFile(binary, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}

		runner.roots[m.SHA] = root
		runner.inventories[m.SHA+"/unit"] = fixtureInventory(root)
		runner.binaries[m.SHA+"/"+fixturePackage] = binary
	}

	before, after, err := runner.pairs(context.Background(), base, candidate, row)
	if err != nil {
		t.Fatal(err)
	}

	var order []string
	for i := range pairCount {
		arms := []string{base.ID, candidate.ID}
		order = append(order, arms[i%2], arms[(i+1)%2])
	}

	events, err := os.ReadFile(history)
	if err != nil || !slices.Equal(strings.Fields(string(events)), order) || len(before.Values["ns/op"]) != pairCount ||
		len(after.Values["ns/op"]) != pairCount {
		t.Fatalf("unexpected pair execution: %s %v", events, err)
	}

	crossed := pairedEvidence(check{Metric: "ns/op"}, base, candidate, row, before.Values["ns/op"], after.Values["ns/op"], (policy{}).limits(row, "ns/op"))
	noisy := pairedEvidence(check{Metric: "ns/op"}, base, candidate, row, repeated(100, pairCount),
		[]float64{20, 20, 20, 20, 20, 20, 20, 20, 260, 260, 260, 260, 260, 260, 260, 260}, (policy{}).limits(row, "ns/op"))
	results := []evidence{noisy, crossed}
	holm(results)
	if results[0].Outcome != "confirmed" || results[0].AdjustedP >= alpha || results[1].AdjustedP < alpha {
		t.Fatalf("paired statistics: %+v", results)
	}
}

func confirmFixture(t *testing.T, current *state, base, candidate *measurement, p policy, recover bool) {
	t.Helper()

	for key := range current.Pending {
		delete(current.Pending, key)
	}

	request := check{Series: fixtureSeries, Metric: "ns/op", Base: base.ID, Candidate: candidate.ID, Reference: "accepted", Recover: recover}
	current.Pending[request.key()] = request
	row := candidate.Rows[fixtureSeries]
	result := pairedEvidence(request, base, candidate, row, repeated(base.Rows[fixtureSeries].Values["ns/op"][0], pairCount),
		repeated(row.Values["ns/op"][0], pairCount), p.limits(row, "ns/op"))
	result.ConfirmationURL, result.PairEnvironment = candidate.RunURL, candidate.Environment
	applyConfirmation(io.Discard, p, current, candidate, []evidence{result}, map[string]check{resultKey(result): request})
}

func finishFixture(t *testing.T, pages string, m *measurement) {
	t.Helper()
	storage := newStore(pages, m.Suite)
	current := loadTestState(t, storage)
	progress := make(map[string]evidence)
	for k, req := range current.Pending {
		if req.Candidate != m.ID {
			continue
		}
		base, err := storage.get(req.Base)
		if err != nil {
			t.Fatal(err)
		}
		row := m.Rows[req.Series]
		e := pairedEvidence(req, base, m, row, repeated(base.Rows[req.Series].Values[req.Metric][0], 16), repeated(row.Values[req.Metric][0], 16), (policy{}).limits(row, req.Metric))
		e.ConfirmationURL, e.PairEnvironment = m.RunURL, m.Environment
		progress[k] = e
	}
	if len(progress) == 0 {
		t.Fatal("expected a pending comparison")
	}
	if err := reconcileConfirmations(io.Discard, policy{}, storage, &current, product{Progress: progress}); err != nil {
		t.Fatal(err)
	}
	if err := storage.save(current); err != nil {
		t.Fatal(err)
	}
}

func publishFixture(t *testing.T, root, pages string, m *measurement) {
	t.Helper()
	folder := filepath.Join(root, "input", m.ID, m.Suite)
	j := job{scheduled: m.At, sha: m.SHA, run: m.ID, suite: m.Suite, role: "candidate", pages: pages, output: filepath.Join(root, "chart")}
	if err := newStore(filepath.Join(folder, "normalized"), m.Suite).write(m); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: m.ID, SHA: m.SHA, Suite: m.Suite, Role: "candidate", Measurement: m.ID}); err != nil {
		t.Fatal(err)
	}
	needed, err := stagePublication(j, folder, m.ID, policy{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !needed {
		return
	}
	file := filepath.Join(j.output, m.Suite+".json")
	var chart chartHistory
	if err := readJSON(file, &chart); err != nil {
		t.Fatal(err)
	}
	name := chartName(m.Suite)
	chart.Entries[name] = append(chart.Entries[name], chartPoint{Commit: json.RawMessage(`{"id":"` + m.SHA + `"}`)})
	if err := writeJSON(file, chart); err != nil {
		t.Fatal(err)
	}
	if err := saveChart(pages, file, m); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, pages, "add", ".")
	gitFixture(t, pages, "commit", "-m", "publish "+m.ID)
}

func fixtureMeasurement(t *testing.T, id, suite, sha string, ns []float64) *measurement {
	t.Helper()

	var atOffset int
	_, _ = fmt.Sscanf(id, "%d", &atOffset)
	m := &measurement{ID: id, Module: fixtureModule, Suite: suite, SHA: strings.Repeat(sha, 40),
		Environment: environment{Go: "go1.26.0", OS: "linux", Arch: "amd64", Image: "ubuntu24", CPU: "host", BenchTime: "500ms", Timeout: "55m", Settings: "fixture", CPUs: 4, Procs: 4, Epoch: "1"},
		Samples:     sampleCount, RunURL: "https://github.com/example/fixture/actions/runs/" + id, At: time.Unix(int64(atOffset)*3600, 0)}
	for i, value := range ns {
		data := fmt.Sprintf("pkg: %s\nBenchmarkLookup/small-4 100 %g ns/op 0 B/op 0 allocs/op\n", fixturePackage, value)
		rows, err := parseSample(strings.NewReader(data), "fixture", "", fixtureInventory(""))
		if err != nil {
			t.Fatal(err)
		}

		if err := m.addSample(rows, i+1); err != nil {
			t.Fatal(err)
		}
	}

	return m
}

func fixtureInventory(dir string) workloads {
	return workloads{Module: fixtureModule, Packages: map[string]testPackage{
		fixturePackage: {ImportPath: fixturePackage, Dir: dir, Families: map[string]string{fixtureFamily: "original-method"}},
	}}
}

func samples(value float64) []float64 {
	return repeated(value, sampleCount)
}

func repeated(value float64, count int) []float64 {
	values := make([]float64, count)
	for i := range values {
		values[i] = value
	}

	return values
}

func loadTestState(t *testing.T, storage *store) state {
	t.Helper()

	current, err := storage.load()
	if err != nil {
		t.Fatal(err)
	}

	return current
}

func gitFixture(t *testing.T, dir string, args ...string) string {
	t.Helper()

	command := exec.Command("git", append([]string{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.com"}, args...)...)
	command.Dir = dir
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}

	return string(out)
}

func writeFixture(t *testing.T, filename, data string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filename, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

type issuesFixture struct {
	issues []githubIssue
	edits  int
}

func mockIssues(t *testing.T) (githubAPI, *issuesFixture) {
	t.Helper()

	fixture := new(issuesFixture)
	api := fakeGitHub(func(w http.ResponseWriter, r *http.Request) {
		var body incidentBody
		switch {
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/issues"):
			_ = json.NewEncoder(w).Encode(fixture.issues)
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/labels/"):
			w.WriteHeader(http.StatusOK)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/issues"):
			_ = json.NewDecoder(r.Body).Decode(&body)
			fixture.issues = append(fixture.issues, githubIssue{Number: len(fixture.issues) + 1, Body: body.Body, State: "open"})
			w.WriteHeader(http.StatusCreated)
		case r.Method == "PATCH" && strings.Contains(r.URL.Path, "/issues/"):
			_ = json.NewDecoder(r.Body).Decode(&body)
			fixture.issues[len(fixture.issues)-1].Body = body.Body
			fixture.edits++
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	return api, fixture
}

type fixtureTransport struct {
	handler http.HandlerFunc
}

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	f.handler(recorder, r)

	return recorder.Result(), nil
}

func fakeGitHub(handler http.HandlerFunc) githubAPI {
	return githubAPI{base: "https://example.invalid", repository: "example/fixture", token: "test",
		client: &http.Client{Transport: fixtureTransport{handler: handler}}}
}
