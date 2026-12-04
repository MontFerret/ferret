package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in replay uses the archived five-sample artifact directories and the action
// checkout pinned in benchmark-suite.yml. All writes stay in temporary Git history.
func TestArchivedChartReplay(t *testing.T) {
	archive, action := os.Getenv("BENCH_REPLAY_ARCHIVE"), os.Getenv("BENCH_REPLAY_ACTION")
	if archive == "" || action == "" {
		t.Skip("set BENCH_REPLAY_ARCHIVE and BENCH_REPLAY_ACTION for hosted archive replay")
	}
	pagesRef := os.Getenv("BENCH_REPLAY_PAGES_REF")
	if pagesRef == "" {
		pagesRef = "origin/gh-pages"
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	source := os.Getenv("BENCH_REPLAY_SOURCE")
	if source == "" {
		source = root
	}
	tmp := t.TempDir()
	pages := filepath.Join(tmp, "pages")
	gitFixture(t, tmp, "init", "--initial-branch=gh-pages", pages)
	sha := strings.Repeat("f", 40)
	event := filepath.Join(tmp, "event.json")
	writeFixture(t, event, `{"head_commit":{"id":"`+sha+`"}}`)
	t.Setenv("GITHUB_EVENT_PATH", event)
	t.Setenv("GITHUB_REPOSITORY", "MontFerret/ferret")
	for _, suite := range []string{"unit", "integration"} {
		file := filepath.Join("dev", "bench", suite, "data.js")
		data, err := exec.Command("git", "-C", root, "show", pagesRef+":"+file).Output()
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, filepath.Join(pages, file), string(data))
	}
	gitFixture(t, pages, "add", ".")
	gitFixture(t, pages, "commit", "-m", "original charts")
	ctx := context.Background()
	for _, suite := range []string{"unit", "integration"} {
		old := readChartFixture(t, chartPath(pages, suite)).Entries[chartName(suite)]
		j := job{policyFile: filepath.Join(root, ".github/benchmark-policy.json"), suite: suite, run: "100-1", role: "candidate", pages: pages, sha: sha, output: tmp}
		p, err := loadPolicy(j.policyFile)
		if err != nil {
			t.Fatal(err)
		}
		p.config, err = readSuiteConfig(ctx, j.policyFile, suite)
		if err != nil {
			t.Fatal(err)
		}
		w, err := inventory(ctx, source, suite, p)
		if err != nil {
			t.Fatal(err)
		}
		name := "benchmark-" + suite + "-output.txt"
		m := &measurement{At: time.Now(), ID: j.run, Module: w.Module, SHA: sha, Suite: suite, Samples: sampleCount}
		for i := 1; i <= sampleCount; i++ {
			f := filepath.Join(archive, fmt.Sprintf("benchmark-output-main-%s-%d", suite, i), name)
			rows, err := parseFile(f, "", w)
			if err != nil {
				t.Fatal(err)
			}
			if err := validateInventory(w, p, rows); err != nil {
				t.Fatal(err)
			}
			if err := m.addSample(rows, i); err != nil {
				t.Fatal(err)
			}
		}
		j.scheduled = m.At
		folder := filepath.Join(tmp, suite)
		if err := newStore(filepath.Join(folder, "normalized"), suite).write(m); err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: m.ID, SHA: sha, Suite: suite, Measurement: m.ID, Role: j.role}); err != nil {
			t.Fatal(err)
		}
		combined := filepath.Join(folder, name)
		if err := runCmd(ctx, root, io.Discard, "bash", "scripts/combine-benchmark-samples.sh", archive, suite, combined); err != nil {
			t.Fatal(err)
		}
		if ok, err := stagePublication(j, folder, m.ID, p, io.Discard); err != nil || !ok {
			t.Fatalf("stage %s: %v", suite, err)
		}
		chart := filepath.Join(tmp, suite+".json")
		out, err := exec.Command("node", "testdata/replay-chart.cjs", action, chartName(suite), combined, chart).CombinedOutput()
		if err != nil {
			t.Fatalf("action: %s %v", out, err)
		}
		if err := saveChart(pages, chart, m); err != nil {
			t.Fatal(err)
		}
		points := readChartFixture(t, cohortChartPath(pages, suite, m.Environment.cohort())).Entries[chartName(suite)]
		legacy := readChartFixture(t, cohortChartPath(pages, suite, "legacy")).Entries[chartName(suite)]
		if len(points) != 1 || len(legacy) != len(old) || digest(legacy) != digest(old) {
			t.Fatalf("lost historical window for %s", suite)
		}
		prior, next := benchNames(t, old[len(old)-1]), benchNames(t, points[len(points)-1])
		custom := 0
		for n := range prior {
			if !next[n] {
				t.Errorf("archived series missing from %s chart: %s", suite, n)
			}
			if strings.HasSuffix(n, " - MB/s") || strings.HasSuffix(n, " - output-B") {
				custom++
			}
		}
		t.Logf("%s: %d normalized workloads, %d chart names, %d custom throughput/output names", suite, len(m.Rows), len(next), custom)
		gitFixture(t, pages, "add", ".")
		gitFixture(t, pages, "commit", "-m", "publish "+suite)
	}
}

func benchNames(t *testing.T, point chartPoint) map[string]bool {
	t.Helper()
	var benches []struct{ Name string }
	if err := json.Unmarshal(point.Benches, &benches); err != nil {
		t.Fatal(err)
	}
	names := make(map[string]bool)
	for _, b := range benches {
		names[b.Name] = true
	}
	return names
}
