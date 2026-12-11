# Reproducing OWN.R1

The historical code and the fixtures come from different commits. Run tests in a clean detached worktree at `8a2f8ac06c404919aff0ca89d48bde1334ccfcca`, using the unchanged fixtures from the research checkout. The runner checks the historical HEAD and the five Git blob IDs from the [original audit](https://github.com/MontFerret/ferret/pull/1145), builds an overlay under a new scratch directory, and records each command's JSON events. Nothing is copied into a production Go package. Go ignores the research sources in `testdata` during normal package discovery.

## Historical replay

Starting in the research checkout with Go, Git and the baseline module dependencies available:

```sh
bundle="$PWD/docs/maintainers/architecture/own-r1"
scratch=$(mktemp -d)
git worktree add --detach "$scratch/historical" 8a2f8ac06c404919aff0ca89d48bde1334ccfcca
cd "$scratch/historical"
export GOWORK=off
go run "$bundle/testdata/replay.go" "$bundle" "$scratch/replay"
overlay="$scratch/replay/overlay.json"
```

The driver contains the nine exact Go test selectors and package lists. It runs the five original suites with the overlay, then the audit's four companion selections on unmodified historical packages. It compares sorted tuples of package, full leaf path, and outcome with the [275-row matrix](evidence/replay.tsv). Every parent with a deeper named outcome is excluded from the leaf count. Both expected failing package exits must still have the correct individual outcomes. An empty replay, skipped replay leaf, altered fixture, or substituted passing leaf fails verification. [Driver](testdata/replay.go) · [Run summary](evidence/controls.txt) · [Captured replay events, gzip JSONL](evidence/historical-replay.jsonl.gz)

| Selection | Observed leaf outcomes |
| --- | --- |
| FQL | 30 passed, 63 target assertions failed, exit 1 |
| Iterator contracts | 4 passed, 17 target assertions failed, exit 1 |
| VM descriptions | 69 passed, exit 0 |
| Public embedding and admission | 79 passed, exit 0 |
| Reviewer factory/materializer fault pairs and debug inspection | 13 passed, exit 0 |
| Companion VM/memory controls | 133 leaves passed, exit 0 (the audit also counted parents) |
| Companion owner selection | 111 passed, one explicit SDK skip, exit 0 |
| Companion codec/debug selection | 67 passed, exit 0 |
| Tail-call failure controls | Six passed, exit 0 |

The SDK skip is `TestDecodeIteratorFailuresAndCancellation/collection_length_overflow`. On darwin/arm64 native int represents every runtime.Int. The broad owner selection matched no tests in the JSON and MsgPack packages. The narrower codec/debug command exercised both. These companion selections overlap and must not be added to the 275. The original independent #1124 recorder was an external overlay. The checked-in FQL fixture contains the durable discard/escape and direct-control equivalents. [Original evidence notes](../resource-ownership-review.md#14-verification-and-independent-review)

Repeat the FQL controls independently:

```sh
go test -overlay="$overlay" ./test/integration/vm \
  -run '^TestOwnershipReviewFQL$/(none|basic|full)/^(direct|direct_borrowed|borrowed_load_index|borrowed_load_key|borrowed_iteration|udf_direct|closure_cell|retention_16|retention_64|retention_256)$' \
  -count=3 -json > "$scratch/positive.jsonl"
```

All 30 leaf names passed three times. The retention controls pin a historical peak, which a different architecture could improve. [Named repetitions](evidence/positive-controls.txt)

**Reading the matrix.** “Preserve target” is an intentionally red assertion against the desired outcome; “preserve control” is a passing observable guarantee. “Reverse defect assertion” is a *green historical description* whose bad behavior must change. Keep its original fixture and add a separate candidate oracle. “Implementation observation” describes timing or storage specific to the old design. “Decide contract” identifies cases with an uncommunicated grant, host precondition, or competing compatibility expectations. A row with multiple properties records the consequential difference in its oracle column. The OW index includes original findings outside the fifteen confirmed defects.

## Throughput, allocation, live handles and heap

Run the following commands from the same historical directory after the overlay has been generated. All benchmarks use five samples and one CPU. The baseline worktree and Go cache were already populated; benchmark timers exclude compilation. The additional VM probes run only through the overlay. The model tests compile as a standalone file using the standard library.

```sh
go test ./pkg/vm -run '^$' \
  -bench '^BenchmarkCancellationSafepoint$/(Backedge|HostCallSequence)$/Background$' \
  -benchmem -count=5 -benchtime=200ms -cpu=1
go test ./test/benchmarks -run '^$' \
  -bench '^(BenchmarkDirectMutation_BindingNumeric_Full|BenchmarkCollectProjection_Custom_Full|BenchmarkFunctionCall0_Full)$' \
  -benchmem -count=5 -benchtime=200ms -cpu=1
go test -overlay="$overlay" ./pkg/vm -run '^$' -bench '^BenchmarkR1' \
  -benchmem -count=5 -benchtime=200ms -cpu=1
go test -overlay="$overlay" ./pkg/vm -run '^TestR1DetachedHeap$' -v -count=3 -cpu=1
go test -race -v -count=10 "$bundle/testdata/model_test.go"
go test -run '^$' -bench '^BenchmarkDispatch$' -benchmem -benchtime=200ms \
  -count=5 -cpu=1 "$bundle/testdata/model_test.go"
```

Each benchmark, heap and race command exited zero. Exact benchmark outputs, heap samples, environment, medians, units and exclusions are in [performance.md](performance.md). The detached heap experiment uses process-wide post-GC HeapAlloc and runtime.KeepAlive, so small signed deltas around zero are expected. Conservative storage that keeps a whole execution alive would require a separate object-retention/profile control on an implemented candidate.

## Validation scope

The local qualification covers the pinned historical FQL/Go behavior, isolated research code, reference integrity, and the research diff. No production package, public API, grammar or FQL semantics changed. The normal hosted qualification suite was not requested for the experiments. There is no integrated candidate, operating-system handle benchmark, multi-platform timing sample, or external-module execution in this study. Review findings and their disposition are recorded in the draft PR.
