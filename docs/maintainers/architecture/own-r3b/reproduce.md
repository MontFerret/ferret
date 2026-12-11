# Reproduction and review

Use the committed OWN.R3b checkout and Go 1.27.4 for comparison with the recorded Darwin/arm64 samples. The base is `a13768556283b5e218db5dfc03b56af88ff90f2c`. The overlay generator checks the tracked production, module and previous-experiment inputs against that revision. It runs the pinned R3a generator, composes the new dispatch, scoped publication and witnesses in a temporary directory, and does not install an alternate runtime. Experimental Go sources are confined to this research bundle. [Overlay generator](testdata/overlay.go)

From the repository root with Go dependencies available:

```sh
root=$(pwd)
bundle="$root/docs/maintainers/architecture/own-r3b"
out=$(mktemp -d)
(cd "$bundle" && go run testdata/overlay.go "$root" "$out")
go test -c -overlay "$out/overlay.json" -o "$out/vm.test" ./pkg/vm
go test -race -c -overlay "$out/overlay.json" -o "$out/race.test" ./pkg/vm
"$out/vm.test" -test.run '^TestR3' -test.skip '^(TestR3Heap|TestR3bHeap)$' -test.v -test.cpu=1 -test.count=1 > "$out/probes.txt"
"$out/race.test" -test.run '^TestR3' -test.skip '^(TestR3Heap|TestR3bHeap)$' -test.count=3 -test.v > "$out/race.txt"
"$out/vm.test" -test.run '^TestR3bHeap$' -test.count=3 -test.cpu=1 -test.v > "$out/heap.txt"
go test -v -count=1 ./docs/maintainers/architecture/own-r3b/testdata/author
go test -v -count=1 -run '^(TestCallContextAfterFunc|TestCallContextWithoutAfterFunc|TestAcquireRevokedWorkerRetainsChargeDuringRollback|TestMaterializerAdmission|TestOverlappingDetachedResults|TestLateMaterializerFactoryRollsBack)$' ./pkg/internal/invocation ./pkg/internal/materialization ./pkg/sdk
(cd "$bundle" && go run testdata/campaign.go "$out/vm.test") > "$out/bench.txt"
(cd "$bundle" && go run testdata/summary.go < "$out/bench.txt") > "$out/medians.tsv"
```

The regular run passed 28 top-level probes, with 84 top-level passes across three race repetitions. Three non-race heap runs passed. The external registration test executed both ordinary and producing branches. The six existing controls executed across invocation, materialization and SDK. The Go summarizer requires five samples per cohort and 49 distinct cohorts. Comparing the committed raw samples and regenerated TSV should yield an empty diff. Timings on a new run will vary. [Behavior](evidence/probes.txt) · [Race](evidence/race.txt) · [Heap](evidence/heap.txt) · [External author test](evidence/author.txt) · [Integration controls](evidence/controls.txt)

## Review

The review policy and working-tree basis are `a13768556283b5e218db5dfc03b56af88ff90f2c`. Review covered the complete additions, benchmark controls and physical lifecycle assertions. The earlier R3a research, its independent review and its historical evidence are preserved. [Prior review](../own-r3a/reproduce.md#review-and-verification) · [Review policy](../../../../REVIEW.md)

The independent review identified two gaps in the initial candidate. The initial publication path sampled a distinct resume context before taking the account lock. The revised overlay checks both contexts and transfers custody under one lock. The inherited R3a panic-propagation driver discarded the enclosing drain error. The operation-mode driver now reports that error and rethrows the original payload. A VM-level test verifies one private cleanup diagnostic, then one published-resource cleanup diagnostic, and exact primary panic identity. A narrower comparison separates scope issue/expiry on an existing account from full setup/handoff, and the capture benchmark uses the same operation body on both sides. The published samples use these revised paths. [Publication](testdata/publication.txt) · [Panic and domain witnesses](testdata/comparison.txt) · [Components](testdata/cost.txt)

The independent reviewer inspected the complete 26-file staged diff, reran the final research race probes and external registration test, and independently reproduced every metric median and timing range from 245 raw records. No material findings remained. The final wording distinguishes database/sql lifecycle coverage from SQLite storage I/O. All relative links and anchors resolved, Go formatting was clean, and the staged diff passed whitespace verification.

The focused campaign reuses selected R3a controls. Whole-project performance, cross-platform timings, the full historical replay and a production cutover are outside this qualification. Website documentation follows the accepted production contract.
