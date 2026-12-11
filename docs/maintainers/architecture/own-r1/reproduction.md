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

All 30 leaf names passed three times. The retention controls assert the scalar result, the acquired count, eventual one-close-per-handle counts and zero closes of the ledger's loan. Their log captures peak handles and open counts at the recorded release phases. [Named repetitions](evidence/positive-controls.txt)

**Reading the matrix.** “Preserve target” is an intentionally red assertion against the desired outcome; “preserve control” is a passing observable guarantee. “Reverse defect assertion” is a *green historical description* whose bad behavior must change. Keep its original fixture and add a separate candidate oracle. “Implementation observation” describes timing or storage specific to the old design. “Decide contract” identifies cases with an uncommunicated grant, host precondition, or competing compatibility expectations. A row with multiple properties records the consequential difference in its oracle column. The OW index includes original findings outside the fifteen confirmed defects.

## OWN.R1a focused checks

Use the PR checkout for this bundle and extract isolated source trees from the two pinned commits. The source used by each command comes from the named commit and the overlays add test files only. The recorded run used Go 1.27.4 on Darwin arm64 with CGO enabled and cached dependencies. Set `GOPROXY=off` if dependencies are already available and an offline run is desired. The initial default-cache attempt hit a sandbox permission error. Setting a scratch `GOCACHE` allowed all four focused commands to run successfully. [Named passes and probe readouts](evidence/r1a-controls.txt)

```sh
bundle="$PWD/docs/maintainers/architecture/own-r1"
scratch=$(mktemp -d)
mkdir "$scratch/integration" "$scratch/teardown"
git archive 7ddea06439c4110e5ae54be0cfb09849d267fc7b | tar -x -C "$scratch/integration"
git archive 8a328d479cdc6884420767fca009d9ba7d6b99c0 | tar -x -C "$scratch/teardown"
export GOWORK=off GOTOOLCHAIN=local GOCACHE="$scratch/gocache"
```

### R1-01 — Detached materializer admission

The integration-base selector also covers R1-02's context and authority baseline and R1-04's capacity and identity controls.

```sh
cd "$scratch/integration"
selection='^(TestMaterializerAdmission|TestResultAdmissionBoundaries|TestOverlappingDetachedResults|TestLateMaterializerFactoryRollsBack|TestDetachedDecoratedMaterializer|TestDetachedEncodingHonorsCursorGrants|TestProductionCallContextKeepsLegacyOwnership|TestCallContextParentAndAuthority|TestScopedAdoptionIdentity|TestCapacityReservationAndConversion|TestAcquisitionRequiresIssuedAuthorityAndCapacity|TestAcquireRefundsFailedFactoryAndAccessor|TestRevokeFactoryAndHoldChargeThroughRollback)$'
go test -race -count=1 -json -run "$selection" ./pkg/internal/materialization \
  ./pkg/engine/internal/session ./pkg/vm ./pkg/internal/invocation ./pkg/internal/ownership ./pkg/sdk \
  > "$scratch/integration.jsonl"
```

`TestMaterializerAdmission` covers success, ordinary error, and panic after successful acquisition. It shows that the fresh grant spends the inherited account, an over-capacity factory never runs, admission expires, and both inherited and fresh grants remain until disposal. The copied result shares once-only disposal. `TestLateMaterializerFactoryRollsBack` shows that an unjoined factory that completes after revocation cannot commit and holds its slot until rollback completes. The decorated encoder fails after accepting a fresh managed grant, preserves the caller's loan and settles the grant on result close. A private encoder cursor instead settles at encoder exit. These are staged managed paths. The production CallContext control still rejects managed admission in ordinary and debug VM execution. [Staged result tests](https://github.com/MontFerret/ferret/blob/7ddea06439c4110e5ae54be0cfb09849d267fc7b/pkg/internal/materialization/result_test.go) · [Legacy raw result](https://github.com/MontFerret/ferret/blob/7ddea06439c4110e5ae54be0cfb09849d267fc7b/pkg/vm/result.go) · [Decorated materializer](https://github.com/MontFerret/ferret/blob/7ddea06439c4110e5ae54be0cfb09849d267fc7b/pkg/engine/internal/session/detached_output_test.go)

### R1-02 — Retained diagnostic attribution

```sh
cd "$scratch/teardown"
selection='^(TestRetainedHostAttemptsCannotReachNextAttempt|TestOverlappingCleanupRoutesSettleTheirOwnFailures|TestSuccessfulHostBackedOperationDefersCleanupToResult|TestSuccessfulHostCleanupSurvivesUnrelatedRetry|TestSuccessfulHostCallDefersCleanupToDetachedResult)$'
go test -race -count=1 -json -run "$selection" ./pkg/vm ./test/integration/vm \
  > "$scratch/teardown.jsonl"
```

The pinned retained-attempt control tests both an already exposed scope and a first lookup after return. Both late deposits reach the originating reporter while the active attempt finishes without a secondary error. The overlapping-routes control also isolates two runs with a shared parent. The integration-base tests establish ordinary context forwarding and managed admission revocation. The late reporter and the successful-result cleanup delivery controls belong to the unmerged teardown revision. [Pinned VM tests](https://github.com/MontFerret/ferret/blob/8a328d479cdc6884420767fca009d9ba7d6b99c0/pkg/vm/cleanup_boundary_test.go) · [Pinned integration controls](https://github.com/MontFerret/ferret/blob/8a328d479cdc6884420767fca009d9ba7d6b99c0/test/integration/vm/vm_cleanup_delivery_test.go)

### R1-03 — Deferred cleanup occurrences

```sh
cd "$scratch/teardown"
jq -n --arg target "$PWD/test/integration/vm/own_r1a_cleanup_test.go" \
  --arg source "$bundle/testdata/deferred_cleanup_test.go.txt" \
  '{Replace:{($target):$source}}' > "$scratch/cleanup-overlay.json"
go test -race -count=1 -json -overlay="$scratch/cleanup-overlay.json" \
  -run '^TestR1aDeferredCleanupOccurrences$' ./test/integration/vm > "$scratch/cleanup.jsonl"
```

The Go probe uses the pinned private traversal fixtures. One callback recovers each read panic and returns scalar `42`. Every cursor opens and completes one release attempt returning its error before disposal. First result close returns one error for one traversal, 256 distinct errors for 256 traversals, and 256 occurrences over 129 distinct error instances for the mixed repeated-identity case. The probe compares the leaves directly against the original error instances in occurrence order. Neither Run nor VM close delivers those errors to the caller or configured reporter. The detached scalar stays usable after VM close. First result close invalidates it and delivers the errors, repeat close returns nil, and neither close retries any private release. [Probe](testdata/deferred_cleanup_test.go.txt) · [Readouts](evidence/r1a-controls.txt)

### R1-04 — Provider lease budget

```sh
cd "$scratch/integration"
jq -n --arg target "$PWD/pkg/internal/ownership/own_r1a_budget_test.go" \
  --arg source "$bundle/testdata/shared_backend_test.go.txt" \
  '{Replace:{($target):$source}}' > "$scratch/budget-overlay.json"
go test -race -count=1 -json -overlay="$scratch/budget-overlay.json" \
  -run '^TestR1aSharedBackendBudget$' ./pkg/internal/ownership > "$scratch/budget.jsonl"
```

With capacity one, the Go probe opens a lease over a single backend and adopts a copied handle to that same lease at capacity. The second independent lease would use the same backend, but its factory is never started. One settlement makes capacity available. A factory failure returns its reservation, and a subsequent lease on that same backend has a separate obligation and settles once. The integration controls cover conversion of a reservation and holding the charge through a blocked rollback. [Probe](testdata/shared_backend_test.go.txt) · [Identity and budget specification](../resource-ownership.md#budget-and-early-release)

### R1-05 and R1-06 — Immutable replay evidence

The original fixtures directly return the supplied input in raw PASS_HANDLE, VM ECHO, and FQL IDENTITY_HOST. Across `none`, `basic`, and `full`, the three raw and three VM green descriptions record a defect to reverse, and the three failing FQL loan-safety leaves record a target to preserve. The prospective oracle requires the caller's input to remain usable after result close with zero Ferret closes. Legacy callback provenance communication remains open. The fixture blobs, original test outcomes and archived event stream stay fixed. [Raw fixture](../resource-ownership-evidence/embedding_test.go.txt) · [VM fixture](../resource-ownership-evidence/vm_test.go.txt) · [FQL fixture](../resource-ownership-evidence/fql_test.go.txt) · [Replay matrix](evidence/replay.tsv)

Read the archived events without executing the corpus:

```sh
gzip -dc "$bundle/evidence/historical-replay.jsonl.gz" |
  jq -r 'select(.Action == "output" and ((.Test // "") | test("/retention_(16|64|256)$")) and
    (.Output | contains("peak="))) | [.Test, (.Output | sub("^.*acquired="; "acquired=") | rtrimstr("\n"))] | @tsv'
```

At all three optimization levels the archived `acquired`, `peak` and `open` fields were 16, 64 or 256 for the corresponding loop size. The `after-result` and `after-vm` fields were zero in every case. The fixture asserts scalar `7`, the total acquisition count and eventual close counts after both boundaries. The log documents when those releases happened in the historical implementation. An architecture that proves the handles have no remaining permitted uses and settles each once earlier could pass the same semantic controls while recording lower peaks.

All 275 archived package, leaf and outcome tuples match the updated matrix after excluding parent events, with 195 passes and 80 failures. All five original fixture blobs and the compressed event archive match the reviewed revision.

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

The original qualification covers the pinned historical FQL/Go behavior and isolated research code. OWN.R1a ran only the focused checks above and validated the references and research diff. The historical corpus, full performance campaign, and million-call retention experiment are preserved as prior evidence. The corrections change maintainer research and opt-in probes. Production APIs, FQL semantics and hosted qualification are outside this research validation.

The independent timing and closed-heap observations in [performance.md](performance.md#independent-review-observations) come from the independent review supplied with the OWN.R1a brief. Its raw timing logs and original reviewer-local probe files were unavailable in the PR. The focused overlay independently reproduces the cleanup observation and records its own procedure and outcomes. Earlier view-retention measurements have pinned raw logs. Integrated candidate performance, external-module behavior and the cause of the isolated timing discrepancy remain unverified.
