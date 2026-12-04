package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQualificationAndMissingSeries(t *testing.T) {
	storage := newStore(t.TempDir(), "unit")
	current := loadTestState(t, storage)
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	oldKey := fixturePackage + "#BenchmarkLookup/old"
	old := base.Rows[fixtureSeries]
	old.Name = "BenchmarkLookup/old"
	base.Rows[oldKey] = old
	storage.cache[base.ID] = base
	if err := current.bootstrap(base, policy{}, storage); err != nil {
		t.Fatal(err)
	}

	next := fixtureMeasurement(t, "101-1", "unit", "b", samples(135))
	newKey := fixturePackage + "#BenchmarkLookup/new"
	newRow := next.Rows[fixtureSeries]
	newRow.Name = "BenchmarkLookup/new"
	next.Rows[newKey] = newRow
	storage.cache[next.ID] = next
	var output bytes.Buffer
	p := policy{Renames: map[string]string{oldKey: newKey}}
	if err := screen(&output, p, storage, &current, next, map[string]string{"previous": base.ID}); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "Renamed") || !strings.Contains(output.String(), "new series; qualification pending") {
		t.Fatalf("qualification summary: %s", &output)
	}

	selection := rule{Package: fixturePackage, Family: fixtureFamily, Status: "qualified", Run: next.ID}
	p.Rules = []rule{selection}
	if qualified, _, err := qualifies(p, storage, current, newRow); err != nil || !qualified {
		t.Fatalf("family rule did not qualify the reviewed series: %t %v", qualified, err)
	}

	newRow.Method = "changed"
	if qualified, _, err := qualifies(p, storage, current, newRow); err != nil || qualified {
		t.Fatalf("changed methodology inherited qualification: %t %v", qualified, err)
	}

	selection.Status, selection.Reason = "disabled", "fixture"
	p.Rules = []rule{selection}
	if !p.disabled(newRow) {
		t.Fatal("disabled family was left enabled")
	}
}

func TestMethodologyTracksHelpersAndDeclaredInputs(t *testing.T) {
	root := t.TempDir()
	pkg := testPackage{Dir: root, ImportPath: fixturePackage, Families: make(map[string]string)}
	files := []string{"benchmark_test.go"}
	writeFixture(t, filepath.Join(root, "workload.fql"), "RETURN 1")
	p := policy{Rules: []rule{{Package: fixturePackage, Family: fixtureFamily, Inputs: []string{"workload.fql"}}}}
	render := func(value int, other string) string {
		return fmt.Sprintf("package fixture\nimport \"testing\"\nfunc BenchmarkLookup(b *testing.B) { helper() }\nfunc helper() int {return %d}\nfunc unrelated() string {return %q}\n", value, other)
	}

	fingerprint := func(value int, other string, p policy) string {
		writeFixture(t, filepath.Join(root, files[0]), render(value, other))
		if err := discoverFamilies(root, pkg, files, p); err != nil {
			t.Fatal(err)
		}

		return pkg.Families[fixtureFamily]
	}

	original := fingerprint(1, "old", p)
	p.Rules = append(p.Rules, rule{Package: fixturePackage, Family: fixtureFamily, Status: "qualified", Run: "100-1"})
	if got := fingerprint(1, "unrelated", p); got != original {
		t.Fatal("unrelated test or qualification configuration changed the method")
	}

	helper := fingerprint(2, "unrelated", p)
	if helper == original {
		t.Fatal("changed benchmark helper did not change method")
	}

	writeFixture(t, filepath.Join(root, "workload.fql"), "RETURN 2")
	if got := fingerprint(2, "unrelated", p); got == helper {
		t.Fatal("changed fixture did not change method")
	}
}

func TestMaintenanceRequiresApprovalAndAuditsCompatibleChanges(t *testing.T) {
	pages := t.TempDir()
	storage := newStore(pages, "unit")
	current := loadTestState(t, storage)
	p := policy{Epoch: "1"}
	base := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	newer := fixtureMeasurement(t, "101-1", "unit", "b", samples(140))
	for _, m := range []*measurement{base, newer} {
		if err := storage.write(m); err != nil {
			t.Fatal(err)
		}
	}

	if err := current.bootstrap(base, p, storage); err != nil {
		t.Fatal(err)
	}

	current.Previous[newer.Environment.cohort()] = newer.ID
	current.Measured[newer.Environment.cohort()+"/"+newer.SHA] = newer.ID
	confirmFixture(t, &current, base, newer, p, false)
	if err := storage.save(current); err != nil {
		t.Fatal(err)
	}

	request := maintenance{Operation: "accept", SourceRun: newer.ID, Series: "unit:" + fixturePackage + "#" + fixtureFamily,
		Reason: "Intentional allocation tradeoff", ActionRun: "200-1", Requester: "maintainer", At: newer.At.Add(time.Minute)}
	if err := applyMaintenance(pages, p, request); err == nil {
		t.Fatal("unapproved baseline operation succeeded")
	}

	request.Reviewer = "maintainer"
	request = previewFixture(t, pages, p, request)
	if err := applyMaintenance(pages, p, request); err != nil {
		t.Fatal(err)
	}

	retry := request
	retry.ActionRun = "200-2"
	retry = previewFixture(t, pages, p, retry)
	if retry.Preview != request.Preview {
		t.Fatal("completed named preview changed on retry")
	}
	if err := applyMaintenance(pages, p, retry); err != nil {
		t.Fatal("completed named operation failed on retry", err)
	}
	current = loadTestState(t, storage)
	if current.Accepted.Cohorts[newer.Environment.cohort()][fixtureSeries] != newer.ID || current.Findings[findingKey(newer.Rows[fixtureSeries], "ns/op", newer)].Latest.Outcome != "accepted" {
		t.Fatalf("explicit acceptance missing: %+v", current)
	}

	var recorded maintenance
	audit := filepath.Join(pages, storePath, "maintenance", "200-1.json")
	if err := readJSON(audit, &recorded); err != nil || len(recorded.Changes) != 1 ||
		recorded.Changes[0].OldSHA != base.SHA || recorded.Changes[0].NewSHA != newer.SHA || recorded.Reviewer != request.Reviewer {
		t.Fatalf("incorrect maintenance audit: %+v %v", recorded, err)
	}

	newHost := fixtureMeasurement(t, "102-1", "unit", "c", samples(145))
	newHost.Environment.CPU = "new host"
	if err := storage.write(newHost); err != nil {
		t.Fatal(err)
	}

	current.Measured[newHost.Environment.cohort()+"/"+newHost.SHA] = newHost.ID
	current.Previous[newHost.Environment.cohort()] = newHost.ID
	if err := storage.save(current); err != nil {
		t.Fatal(err)
	}
	request.SourceRun, request.ActionRun = newHost.ID, "201-1"
	if err := applyMaintenance(pages, p, request); err == nil {
		t.Fatal("accept crossed incompatible benchmark environments")
	}

	request.Operation = "reset"
	request = previewFixture(t, pages, p, request)
	if err := applyMaintenance(pages, p, request); err != nil {
		t.Fatal(err)
	}

	if got := loadTestState(t, storage).Accepted.Cohorts[newHost.Environment.cohort()][fixtureSeries]; got != newHost.ID {
		t.Fatalf("reset recorded %s, want %s", got, newHost.ID)
	}
	if err := writeJSON(filepath.Join(pages, storePath, "maintenance", "200-3.json"), recorded); err != nil {
		t.Fatal(err)
	}
	if _, err := completedMaintenance(pages, retry); err == nil || !strings.Contains(err.Error(), "ambiguous maintenance history") {
		t.Fatal("accepted multiple audits for one dispatch", err)
	}
}

func TestProtectedEnvironmentApproval(t *testing.T) {
	tests := []struct{ name, rules, approvals, want string }{
		{"valid", `[{"type":"required_reviewers","reviewers":[{}]}]`, `[{"state":"approved","user":{"login":"maintainer"},"environments":[{"id":41,"name":"benchmark-maintenance"}]}]`, "maintainer"},
		{"automatically created", "[]", "[]", ""},
		{"missing approval", `[{"type":"required_reviewers","reviewers":[{}]}]`, "[]", ""},
		{"different environment", `[{"type":"required_reviewers","reviewers":[{}]}]`, `[{"state":"approved","user":{"login":"maintainer"},"environments":[{"id":42,"name":"benchmark-maintenance"}]}]`, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api := fakeGitHub(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/environments/benchmark-maintenance"):
					fmt.Fprintf(w, `{"id":41,"protection_rules":%s}`, tc.rules)
				case strings.HasSuffix(r.URL.Path, "/runs/12/approvals"):
					fmt.Fprint(w, tc.approvals)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			})
			reviewer, err := api.maintenanceReviewer(context.Background(), "12")
			if reviewer != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("reviewer=%q err=%v, want %q", reviewer, err, tc.want)
			}
		})
	}
}

func TestCanonicalWorkflowGuards(t *testing.T) {
	t.Setenv("GITHUB_REPOSITORY", "example/fixture")
	t.Setenv("GITHUB_REF", "refs/heads/main")
	t.Setenv("GITHUB_EVENT_NAME", "workflow_dispatch")
	t.Setenv("GITHUB_WORKFLOW_REF", "example/fixture/.github/workflows/benchmark.yml@refs/heads/main")
	for _, command := range []string{"publish", "finish-chart", "maintenance", "report"} {
		if err := dispatch(context.Background(), []string{command}, io.Discard); err == nil || !strings.Contains(err.Error(), "trusted main") {
			t.Fatalf("diagnostics reached canonical %s: %v", command, err)
		}
	}

	t.Setenv("GITHUB_WORKFLOW_REF", "example/fixture/.github/workflows/benchmark-maintenance.yml@refs/heads/feature")
	t.Setenv("GITHUB_REF", "refs/heads/feature")
	if err := dispatch(context.Background(), []string{"maintenance"}, io.Discard); err == nil || !strings.Contains(err.Error(), "trusted main") {
		t.Fatalf("untrusted branch reached maintenance: %v", err)
	}
}

func TestIncompleteProductCannotBePublished(t *testing.T) {
	pages, folder := t.TempDir(), t.TempDir()
	m := fixtureMeasurement(t, "100-1", "unit", "a", samples(100))
	row := m.Rows[fixtureSeries]
	row.Values["ns/op"] = row.Values["ns/op"][:4]
	if err := newStore(filepath.Join(folder, "normalized"), "unit").write(m); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(folder, "product.json"), product{Run: m.ID, SHA: m.SHA, Suite: "unit", Role: "candidate", Measurement: m.ID}); err != nil {
		t.Fatal(err)
	}
	j := job{run: "100-2", sha: m.SHA, suite: "unit", role: "candidate", pages: pages}
	_, err := stagePublication(j, folder, "100-1", policy{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "incomplete ns/op") {
		t.Fatalf("invalid result: %v", err)
	}
	for _, id := range []string{"99-1", "100-3", "100-0", "101-1"} {
		if _, err := stagePublication(j, folder, id, policy{}, io.Discard); err == nil || !strings.Contains(err.Error(), "producer") {
			t.Fatalf("accepted invalid provenance %s: %v", id, err)
		}
	}
	if _, err := os.Stat(newStore(pages, "unit").filename(m.ID)); !os.IsNotExist(err) {
		t.Fatal("incomplete suite changed state")
	}
}

func TestNightlyRawCollectionAndExactCommitReuse(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	gitFixture(t, root, "init", "--initial-branch=main", source)
	writeFixture(t, filepath.Join(source, "go.mod"), "module "+fixtureModule+"\n\ngo 1.26.0\n")
	writeFixture(t, filepath.Join(source, "pkg/example/example_test.go"), `package example

import "testing"

func BenchmarkLookup(b *testing.B) {}
`)
	writeFixture(t, filepath.Join(source, "uapi/example.go"), "package uapi\n")
	// The sampler uses the production Make entry point with deterministic synthetic Go output.
	writeFixture(t, filepath.Join(source, "Makefile"), "bench-config-unit:\n\t@echo 500ms 55m ./pkg/... ./uapi/...\nbench-unit:\n\t@printf '%s\\n' 'pkg: "+fixturePackage+"' 'BenchmarkLookup/small-4 500 100 ns/op 64 B/op 2 allocs/op'\n")
	script, err := os.ReadFile("../../scripts/combine-benchmark-samples.sh")
	if err != nil {
		t.Fatal(err)
	}

	writeFixture(t, filepath.Join(source, "scripts/combine-benchmark-samples.sh"), string(script))
	policyFile := filepath.Join(source, ".github/benchmark-policy.json")
	writeFixture(t, policyFile, `{"epoch":"1"}`)
	gitFixture(t, source, "add", ".")
	gitFixture(t, source, "commit", "-m", "synthetic benchmark fixture")
	sha := strings.TrimSpace(gitFixture(t, source, "rev-parse", "HEAD"))

	j := job{source: source, pages: filepath.Join(root, "pages"), output: filepath.Join(root, "first"), suite: "unit",
		role: "candidate", scheduled: time.Now(), policyFile: policyFile, sha: sha, run: "100-1", runURL: "https://example.invalid/actions/runs/100", samples: sampleCount}
	ctx := context.Background()
	var report bytes.Buffer
	if err := j.execute(ctx, &report, true); err != nil {
		t.Fatal(err)
	}

	var first product
	if err := readJSON(filepath.Join(j.output, "product.json"), &first); err != nil || first.Measurement != j.run {
		t.Fatalf("first product: %+v, %v", first, err)
	}

	rawFiles, err := filepath.Glob(filepath.Join(j.output, "raw", "benchmark-output-main-unit-*", "*.txt"))
	if err != nil || len(rawFiles) != sampleCount {
		t.Fatalf("expected five raw sample artifacts, got %v, %v", rawFiles, err)
	}

	writeFixture(t, chartPath(j.pages, j.suite), chartPrefix+`{"entries":{}}`)
	if _, err := stagePublication(j, j.output, j.run, policy{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	j.run, j.output = "101-1", filepath.Join(root, "second")
	report.Reset()
	if err := j.execute(ctx, &report, true); err != nil {
		t.Fatal(err)
	}
	var second product
	if err := readJSON(filepath.Join(j.output, "product.json"), &second); err != nil {
		t.Fatal(err)
	}
	if second.Measurement != first.Measurement || !strings.Contains(report.String(), "Reusing complete") {
		t.Fatalf("reuse: %+v %s", second, report.String())
	}
}

func previewFixture(t *testing.T, pages string, p policy, r maintenance) maintenance {
	t.Helper()
	hash, err := previewMaintenance(pages, p, r, filepath.Join(t.TempDir(), "preview.json"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	r.Preview = hash
	return r
}
