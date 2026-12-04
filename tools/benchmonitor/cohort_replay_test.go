package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The Dec 3 and Dec 4 Pages commits are independent oracles for the published
// references, chart points and pending work. All changes go to temporary files.
func TestDecemberCohortReplay(t *testing.T) {
	archive, action := os.Getenv("BENCH_REPLAY_DEC4"), os.Getenv("BENCH_REPLAY_ACTION")
	if archive == "" || action == "" {
		t.Skip("set BENCH_REPLAY_DEC4 and BENCH_REPLAY_ACTION for the December archive")
	}
	const before = "8aae39024047952dc9557aec082ab667c215814c"
	const after = "a7f408d2f71187cf54525927dfa24b0ec3691370"
	const first = "47059780561-1"
	const second = "47289740535-1"
	root := t.TempDir()
	t.Setenv("GITHUB_REPOSITORY", "MontFerret/ferret")
	for _, suite := range []string{"unit", "integration"} {
		t.Run(suite, func(t *testing.T) {
			input := filepath.Join(archive, "nightly-candidate-"+suite+"-1")
			m, err := newStore(filepath.Join(input, "normalized"), suite).get(second)
			if err != nil {
				t.Fatal(err)
			}
			event := filepath.Join(root, "event-"+suite+".json")
			writeFixture(t, event, `{"head_commit":{"id":"`+m.SHA+`"}}`)
			t.Setenv("GITHUB_EVENT_PATH", event)
			p, err := loadPolicy("../../.github/benchmark-policy.json")
			if err != nil {
				t.Fatal(err)
			}
			for _, cut := range []string{before, after} {
				pages := t.TempDir()
				prefix := filepath.Join(storePath, suite)
				files := []string{filepath.Join(prefix, "state.json"), filepath.Join(prefix, "measurements", first+".json.gz"), filepath.Join("dev", "bench", suite, "data.js")}
				if cut == after {
					files = append(files, filepath.Join(prefix, "measurements", second+".json.gz"))
				}
				for _, path := range files {
					blob, err := exec.Command("git", "show", cut+":"+path).Output()
					if err != nil {
						t.Fatal(err)
					}
					writeFixture(t, filepath.Join(pages, path), string(blob))
				}
				stateFile := filepath.Join(pages, prefix, "state.json")
				var original map[string]json.RawMessage
				if err := readJSON(stateFile, &original); err != nil {
					t.Fatal(err)
				}
				var legacy map[string]string
				if err := json.Unmarshal(original["Accepted"], &legacy); err != nil {
					t.Fatal(err)
				}
				output := t.TempDir()
				j := job{role: "candidate", suite: suite, scheduled: m.At, sha: m.SHA, run: m.ID, pages: pages, output: output}
				var report bytes.Buffer
				chart, err := stagePublication(j, input, m.ID, p, &report)
				if err != nil || chart != (cut == before) {
					t.Fatal("staging", chart, err)
				}
				if chart {
					file := filepath.Join(output, suite+".json")
					combined := filepath.Join(input, "benchmark-"+suite+"-output.txt")
					if out, err := exec.Command("node", "testdata/replay-chart.cjs", action, chartName(suite), combined, file).CombinedOutput(); err != nil {
						t.Fatalf("chart extraction: %s %v", out, err)
					}
					if err := saveChart(pages, file, m); err != nil {
						t.Fatal(err)
					}
				}
				storage := newStore(pages, suite)
				c := loadTestState(t, storage)
				amd, err := storage.get(first)
				if err != nil {
					t.Fatal(err)
				}
				if digest(c.Accepted.Cohorts[amd.Environment.cohort()]) != digest(legacy) || len(c.Accepted.Cohorts) != 1 {
					t.Fatal("original accepted references changed")
				}
				if c.Previous[m.Environment.cohort()] != second {
					t.Fatal("wrong previous successful run")
				}
				historical := readChartFixture(t, cohortChartPath(pages, suite, "legacy")).Entries[chartName(suite)]
				legacyCount := 18
				if cut == before {
					legacyCount = 19
				}
				if len(historical) != legacyCount {
					t.Fatal("legacy points", len(historical), legacyCount)
				}
				points := readChartFixture(t, cohortChartPath(pages, suite, m.Environment.cohort())).Entries[chartName(suite)]
				if len(points) == 0 || points[len(points)-1].Date != m.At.UnixMilli() {
					t.Fatal("missing attributable point")
				}
				if cut == after {
					if !strings.Contains(report.String(), "| previous | Not reassessed | 0 |") {
						t.Fatal("replayed candidate claimed a previous reference", report.String())
					}
					var migrated map[string]json.RawMessage
					if err := readJSON(stateFile, &migrated); err != nil {
						t.Fatal(err)
					}
					delete(original, "Accepted")
					delete(migrated, "Accepted")
					if digest(original) != digest(migrated) {
						t.Fatal("migration changed state outside accepted references")
					}
				}
				if suite == "integration" {
					if len(c.Pending) != 6 || len(legacy) != 548 || len(points) != 2 {
						t.Fatal("lost integration checks, accepted baselines or AMD history", len(c.Pending), len(legacy), len(points))
					}
					continue
				}
				if len(points) != 1 || len(legacy) != 1399 || !strings.Contains(report.String(), "unavailable for 1399 qualified benchmarks") || report.Len() > 3000 {
					t.Fatal("incorrect unit summary or charts", report.String())
				}
				amdPoints := readChartFixture(t, cohortChartPath(pages, suite, amd.Environment.cohort())).Entries[chartName(suite)]
				if len(amdPoints) != 1 || amdPoints[0].Date != amd.At.UnixMilli() {
					t.Fatal("lost AMD chart")
				}
				op := maintenance{Operation: "establish-missing", Suite: "unit", SourceRun: m.ID, Requester: "owner", Reviewer: "reviewer", ActionRun: "500-1", Reason: "archived Intel onboarding"}
				preview := previewFixture(t, pages, p, op)
				if err := applyMaintenance(pages, p, preview); err != nil {
					t.Fatal(err)
				}
				c = loadTestState(t, storage)
				intel := c.Accepted.Cohorts[m.Environment.cohort()]
				if len(intel) != 1399 || digest(c.Accepted.Cohorts[amd.Environment.cohort()]) != digest(legacy) {
					t.Fatal("onboarding changed AMD or lost Intel benchmarks")
				}
				for key := range legacy {
					if intel[key] != m.ID {
						t.Fatal("wrong Intel accepted run", key, intel[key])
					}
				}
				var audit maintenance
				if err := readJSON(filepath.Join(pages, storePath, "maintenance", "500-1.json"), &audit); err != nil || len(audit.Changes) != 1399 || len(audit.Excluded) != 0 {
					t.Fatal("incomplete audit", err)
				}
				if err := applyMaintenance(pages, p, preview); err != nil {
					t.Fatal("repeat approval", err)
				}
				t.Logf("%s: 1,399 AMD and 1,399 Intel accepted references; %d legacy points; %d summary bytes", cut[:8], len(historical), report.Len())
			}
		})
	}
}

func TestConcurrentSuitePublicationAndFailedChart(t *testing.T) {
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	gitFixture(t, root, "init", "--bare", "--initial-branch=gh-pages", origin)
	clone := func(name string) string {
		p := filepath.Join(root, name)
		gitFixture(t, root, "clone", origin, p)
		return p
	}
	seed := clone("seed")
	for _, suite := range []string{"unit", "integration"} {
		writeFixture(t, chartPath(seed, suite), chartPrefix+`{"entries":{}}`)
	}
	gitFixture(t, seed, "add", ".")
	gitFixture(t, seed, "commit", "-m", "initial")
	gitFixture(t, seed, "push", "origin", "HEAD")
	unit, intg := clone("unit"), clone("integration")
	u := fixtureMeasurement(t, "101-1", "unit", "a", samples(100))
	i := fixtureMeasurement(t, "101-1", "integration", "a", samples(100))
	// Stage on two snapshots of the same published head, then race their pushes.
	publishFixture(t, root, unit, u)
	publishFixture(t, root, intg, i)
	gitFixture(t, unit, "push", "origin", "HEAD")
	if err := exec.Command("git", "-C", intg, "push", "origin", "HEAD").Run(); err == nil {
		t.Fatal("stale writer overwrote unit publication")
	}
	retry := clone("retry")
	publishFixture(t, root, retry, i)
	gitFixture(t, retry, "push", "origin", "HEAD")
	failed := clone("failed")
	before := gitFixture(t, failed, "rev-parse", "HEAD")
	bad := fixtureMeasurement(t, "102-1", "unit", "b", samples(150))
	folder := filepath.Join(root, "failed-input")
	if err := newStore(filepath.Join(folder, "normalized"), "unit").write(bad); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: bad.ID, Role: "candidate", Suite: "unit", SHA: bad.SHA, Measurement: bad.ID}); err != nil {
		t.Fatal(err)
	}
	j := job{run: bad.ID, role: "candidate", sha: bad.SHA, suite: "unit", pages: failed, output: root, scheduled: bad.At}
	if ok, err := stagePublication(j, folder, bad.ID, policy{}, io.Discard); err != nil || !ok {
		t.Fatal("stage failed", err)
	}
	if err := saveChart(failed, filepath.Join(root, "unit.json"), bad); err == nil {
		t.Fatal("accepted unfinished chart")
	}
	fresh := clone("published")
	if gitFixture(t, fresh, "rev-parse", "HEAD") != before {
		t.Fatal("failed chart published a partial transaction")
	}
	for _, m := range []*measurement{u, i} {
		c := loadTestState(t, newStore(fresh, m.Suite))
		if len(c.Measured) != 1 || c.Previous[m.Environment.cohort()] != m.ID || c.Accepted.Cohorts[m.Environment.cohort()][fixtureSeries] != m.ID {
			t.Fatal("lost committed suite", m.Suite)
		}
	}
}

func TestLargeCohortCoverageSummary(t *testing.T) {
	s := newStore(t.TempDir(), "unit")
	c := loadTestState(t, s)
	a := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	b := fixtureMeasurement(t, "101-1", "unit", "b", samples(130))
	a.Environment, b.Environment = archivedEnvironments(t)
	row := a.Rows[fixtureSeries]
	clear(a.Rows)
	clear(b.Rows)
	for i := range 1399 {
		row.Name = fmt.Sprintf("BenchmarkLookup/%d", i)
		a.Rows[row.key()] = row
		b.Rows[row.key()] = row
	}
	s.cache[a.ID] = a
	if err := c.bootstrap(a, policy{}, s); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	r, closeReport, err := newScreeningReport(t.TempDir(), &out)
	if err != nil {
		t.Fatal(err)
	}
	defer closeReport()
	if err := screen(r, policy{}, s, &c, b, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.coverage(policy{}, s, c, b, new(string), true); err != nil {
		t.Fatal(err)
	}
	if out.Len() > 3000 || strings.Contains(out.String(), "BenchmarkLookup/") || !strings.Contains(out.String(), "unavailable for 1399") || !strings.Contains(out.String(), a.Environment.CPU+" → "+b.Environment.CPU) {
		t.Fatal(out.String())
	}
}
