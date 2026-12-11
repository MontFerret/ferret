// Run from the pinned Ferret worktree. See reproduction.md.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const baseline = "8a2f8ac06c404919aff0ca89d48bde1334ccfcca"

type suite struct {
	name, selector, packages string
	exit                     int
}

var suites = []suite{
	{"fql", "^TestOwnershipReviewFQL$", "./test/integration/vm", 1},
	{"iterator", "^TestOwnershipAudit(RuntimeIterators|FQLIterators)$", "./test/integration/vm", 1},
	{"vm", "^TestOwnershipAuditVM", "./pkg/vm", 0},
	{"embedding", "^TestOwnershipAudit(Embedding|PooledResults|SessionClosePanic)$", ".", 0},
	{"reviewer", "^TestOwnershipAudit(Factory|Materializer)Panic$|^TestIndependentOwnershipDebugInspection$", ".", 0},
	{"vm-controls", "Test(Lifecycle_|TailCallElimination|UnwindToProtected_|ReturnToCaller_|StreamGroup|SubscribeStreamGroup|Run_DefaultMode|VMCloseReturns|DebugExecutionClose|ResourceKeyOf|OwnedResources|CloserSet|CanTrackValue|IteratorTracking)", "./pkg/vm ./pkg/vm/internal/mem", 0},
	{"owner-controls", "Acquisition|Rollback|Materialize|Ownership|Retained|InspectionOccurrenceLifetime|AdmittedResumeReleasesStoppedValues|Pool|Closer|CloseLifecycleStates|RealOutputEagerExecution|Iterator", "./pkg/engine/internal/session ./pkg/engine/internal/resource ./pkg/engine ./pkg/debugger ./pkg/encoding/internal/codecutil ./pkg/encoding/json ./pkg/encoding/msgpack ./pkg/sdk ./pkg/vm ./uapi", 0},
	{"codec-controls", "TestCodec(BorrowsSelfIterators|Iterator)|TestJSONWritesIterable|TestMsgpack(Adoption|CachesAdoption)|TestDebugTerminationRetainsResourceCleanupFailures|TestVMCloseReturnsAndCaches|TestDebugExecutionTermination|TestInspectionOccurrenceLifetime|TestAdmittedResumeReleasesStoppedValues|TestRejectedResumePreservesStopReferences|TestMaterializeCanceledRoot|TestCodecDiscoversStoredMutation|TestSessionAfterRunFailure|TestRunPanicClosesMaterialized|TestLifecycle_Materialize|TestResultCloseReleasesClosersAdopted|TestNativeCapacityWait|TestRealOutputEagerExecution|Iterator", "./pkg/encoding ./pkg/encoding/json ./pkg/encoding/msgpack ./pkg/engine ./pkg/engine/internal/session ./pkg/debugger ./pkg/vm ./uapi", 0},
	{"tail-controls", "^TestTailCallEliminationFrameOwnedResourcesOnFailure$", "./pkg/vm", 0},
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func git(args ...string) string {
	data, err := exec.Command("git", args...).Output()
	must(err)
	return strings.TrimSpace(string(data))
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: replay.go BUNDLE-DIR NEW-SCRATCH-DIR")
	}
	root, err := os.Getwd()
	must(err)
	bundle, err := filepath.Abs(os.Args[1])
	must(err)
	scratch, err := filepath.Abs(os.Args[2])
	must(err)
	if git("rev-parse", "HEAD") != baseline {
		log.Fatal("historical HEAD mismatch")
	}
	// Fixture blob IDs come from the original audit PR head e67f8952.
	fixtures := []struct{ name, target, blob string }{
		{"fql", "test/integration/vm/ownership_review_test.go", "8b784f4f39f301a0d2299c4cd70c36157734d749"},
		{"iterator", "test/integration/vm/ownership_audit_iterator_test.go", "9138118d8414598e0b6ab2a8a79e6f8e64326e61"},
		{"vm", "pkg/vm/resource_ownership_audit_test.go", "a85689decec5187d7098d9d90f0b9f840b60bcb0"},
		{"embedding", "ownership_audit_embedding_test.go", "4830d391816daa2722275ddd5ced580fc5eaf917"},
		{"panic", "ownership_audit_panic_test.go", "17e83c2f880eb1735d626134319921b94b9ceb84"},
	}
	must(os.Mkdir(scratch, 0755))
	replace := map[string]string{}
	for _, fixture := range fixtures {
		filePath := filepath.Join(bundle, "../resource-ownership-evidence", fixture.name+"_test.go.txt")
		if git("hash-object", filePath) != fixture.blob {
			log.Fatalf("fixture %s changed", fixture.name)
		}
		replace[filepath.Join(root, fixture.target)] = filePath
	}
	replace[filepath.Join(root, "pkg/vm/own_r1_bench_test.go")] = filepath.Join(bundle, "testdata/baseline_test.go.txt")
	data, err := json.Marshal(map[string]any{"Replace": replace})
	must(err)
	overlay := filepath.Join(scratch, "overlay.json")
	must(os.WriteFile(overlay, data, 0644))
	var observed []string
	for i, s := range suites {
		args := []string{"test", "-json", "-count=1", "-run", s.selector}
		if i < 5 {
			args = append(args, "-overlay="+overlay)
		}
		args = append(args, strings.Fields(s.packages)...)
		cmd := exec.Command("go", args...)
		// Keep stderr separate from the machine-readable go test stream.
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		code := 0
		if err != nil {
			var ee *exec.ExitError
			if !errors.As(err, &ee) {
				log.Fatal(err)
			}
			code = ee.ExitCode()
		}
		must(os.WriteFile(filepath.Join(scratch, s.name+".jsonl"), out, 0644))
		if code != s.exit {
			log.Fatalf("%s: got exit %d, want %d; inspect JSONL", s.name, code, s.exit)
		}
		names := map[string]string{}
		parents := map[string]bool{}
		packages := map[string]string{}
		for _, line := range bytes.Split(bytes.TrimSpace(out), []byte("\n")) {
			var e struct{ Action, Package, Test string }
			must(json.Unmarshal(line, &e))
			if e.Action != "pass" && e.Action != "fail" && e.Action != "skip" {
				continue
			}
			if e.Test == "" {
				packages[e.Package] = e.Action
				continue
			}
			key := e.Package + "\t" + e.Test
			if _, seen := names[key]; seen {
				log.Fatalf("duplicate outcome %s", key)
			}
			names[key] = e.Action
			// Go may include intermediate path components without running a parent of that name.
			for prefix := e.Test; ; {
				pos := strings.LastIndex(prefix, "/")
				if pos < 0 {
					break
				}
				prefix = prefix[:pos]
				parents[e.Package+"\t"+prefix] = true
			}
		}
		var lines []string
		packageLeaves := map[string]int{}
		counts := map[string]int{}
		for key, outcome := range names {
			if parents[key] {
				continue
			}
			lines = append(lines, key+"\t"+outcome)
			counts[outcome]++
			pkg, _, _ := strings.Cut(key, "\t")
			packageLeaves[pkg]++
		}
		slices.Sort(lines)
		must(os.WriteFile(filepath.Join(scratch, s.name+".tsv"), []byte(strings.Join(lines, "\n")+"\n"), 0644))
		fmt.Printf("%s exit=%d leaves=%d pass=%d fail=%d skip=%d packages=%v\n", s.name, code, len(lines), counts["pass"], counts["fail"], counts["skip"], packages)
		for _, pkg := range strings.Fields(s.packages) {
			path := "github.com/MontFerret/ferret/v2" + strings.TrimPrefix(pkg, ".")
			if packageLeaves[path] == 0 {
				fmt.Printf("  empty package selection: %s\n", pkg)
			}
		}
		if i < 5 {
			observed = append(observed, lines...)
		}
		if len(lines) == 0 || (i < 5 && counts["skip"] > 0) {
			log.Fatal("empty or skipped suite")
		}
	}

	manifest, err := os.ReadFile(filepath.Join(bundle, "evidence/replay.tsv"))
	must(err)
	var want []string
	for _, line := range strings.Split(strings.TrimSpace(string(manifest)), "\n")[1:] {
		fields := strings.Split(line, "\t")
		if len(fields) != 6 {
			log.Fatal("invalid replay matrix row")
		}
		want = append(want, strings.Join(fields[:3], "\t"))
	}
	slices.Sort(want)
	slices.Sort(observed)
	if len(want) != 275 || len(slices.Compact(slices.Clone(want))) != 275 || !slices.Equal(observed, want) {
		log.Fatal("named replay outcomes differ from the published matrix")
	}
	fmt.Println("verified all 275 named historical outcomes")
}
