# Review and disposition

One independent review followed author inspection of the generated and checked-in changes. The base and review policy were main `6c656a22056df37da4103596ba31510b4801c0f6`. The reviewer received the complete staged tree `2703834905a3c805a4886a39b3b1aa7a522a9b03`, the [first freeze](evidence/review/initial-sources.txt), generated trees, probe assertions, workload comparisons and raw evidence. The [final freeze](evidence/sources.txt) and [four-file correction](evidence/review/corrections.patch.gz) identify the subsequent changes to the implementation and tests.

## Two material findings, both reproduced and fixed

1. Conversion following a resource-free run had no existing ledger. An issuer could release a publication accepted during that conversion. Root construction now identifies result custody before the first reservation. The result bit moves out of the lazy account and into padding on the root. TestFirstConversionPublication exercises a new acquisition and a checked transfer. Each release is refused during conversion, then attempted once by result Close.
2. A terminal between final Append and completion could drain the destination, leaving no staged record. The consumer then returned success with dead backing. Active completion now checks liveness under the root mutex before looking for the stage. Publication still checks liveness and cancellation at commit. TestTerminalBeforeCompletion requires expiration, no returned list and one release of each duty.

[The three failed assertions](evidence/review/before.txt) were observed against the original X. The reviewer independently reproduced them with the final test file overlaid on the first export. The changes preserve the compact representation, empty fast path and allowed interfaces. The reviewer reported no other material finding in structural unwind, concurrency, generator inputs, native allowlists, test assertions, regression accounting or paired cost attribution.

## Commands and coverage

From the research directory the reviewer ran the following with `w=/tmp/frozen`, before the corrections. All checks passed except the explicitly failing three-leaf reproduction.

```sh
git diff --cached --check
go test -count=1 ./...
go run ./bench "$w" analyze <evidence/samples.txt | diff -u evidence/summary.tsv -
go run ./cmd/inventory | diff -u evidence/regressions.tsv -
bash freeze.sh "$w" | diff -u evidence/sources.txt -
module=$PWD
cd "$w/X"
go test -count=1 -timeout=120s ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification
go test -race -count=1 -timeout=180s -skip 'LiveChurn|Retention' ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification
printf '{"Replace":{"%s/pkg/xqualification/corrected_test.go":"%s/testdata/overlay/pkg/xqualification/corrected_test.go"}}\n' "$PWD" "$module" |
  go test -overlay=/dev/stdin -count=1 -run '^Test(FirstConversionPublication|TerminalBeforeCompletion)$' -v ./pkg/xqualification
```

Author checks included the [replay commands](replay.md), complete generated B0 to X comparison, final X to N and X to M inspection, and the four changed source files since review. X to N changes only Automatic. X to M changes 17 test files. Earlier development also exposed a caught read fault lost on a continuation at CLOSE. TestCatchPreservesCleanup initially saw only the closed-pipe error at all three optimization levels. The interval now excludes the CLOSE target and the test requires both causes.

The final focused run passed 46 top-level tests (184 including subtests). Three race repetitions passed 546 test events, omitting the two churn and retention tests run normally. Nonfinite JSON and the three value-materialization diagnostics passed. Research-module `go test -count=1 ./...` and `go vet ./...` passed. Only the analyzer package has module-local tests. The runtime tests live in the exports.

Generated vet has four pre-existing debugpoint copylock findings. The same warnings appear on B0. The comparison used [these results](evidence/review/vet.txt) with the following commands in the respective exports.

```sh
go vet ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/runtime ./pkg/engine ./pkg/stdlib/collections ./pkg/encoding/json ./pkg/review ./pkg/xqualification
go vet ./pkg/vm
```

The [regression selection](qualification.md) retains all 87 top-level failures on X and records the reasons and the separate M results. No full repository, downstream or production qualification was attempted. [Cost evidence](performance.md) includes the review-triggering increases of 77.18% for automatic host scanning and 54.37% for automatic host reversal against N. Maintainers still own the policy and cost decisions.
