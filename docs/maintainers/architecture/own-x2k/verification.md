# Reproduce OWN.X2k

The working diff is confined to `docs/maintainers/architecture/own-x2k/` on P `6c656a22056df37da4103596ba31510b4801c0f6`. The comparison uses the root module and P's real compiler, VM, SDK and engine. All Go files are test files under `testdata`. The root `./...` wildcard skips them. Use the explicit package path.

## Fresh checks

From the repository root in Bash with a C compiler for the race build, Go 1.26.12 on linux/amd64, root dependencies downloaded, warm build cache and fresh test executions. The times below describe verification only.

```bash
set -euo pipefail
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=4 CGO_ENABLED=1
go mod download
export GOPROXY=off
d=docs/maintainers/architecture/own-x2k
pkg=./$d/testdata/cleanup
scratch=$(mktemp -d)
gofmt -l "$pkg"
go test -count=1 -timeout=60s -v "$pkg" > "$scratch/fixtures.log"
awk '/^=== RUN/{test=$3} /_test.go:[0-9]+: /{sub(/^.*_test.go:[0-9]+: /,""); print test, $0}' "$scratch/fixtures.log" > "$scratch/observations.txt"
diff -u "$d/observations.txt" "$scratch/observations.txt"
go test -race -count=1 -timeout=90s "$pkg"
go vet "$pkg"
go test -count=1 -timeout=120s -v -run '^(TestDetachedTerminalCleanup|TestDetachedResultDrainsPastCleanupPanic|TestTailCallEliminationFrameOwnedResourcesOnFailure|TestIsolatedAcquisitionSurvivesProtectedCall|TestProductionCallContextKeepsLegacyOwnership|TestSessionAfterRunFailurePreservesOutputAndResourceOwnership|TestSessionMsgpackEarlyAdoptionPreservesHookAndCleanupOrder|TestSessionCustomCodecRetainsOwnershipHook|TestManagedScopeRetainsAcceptedResourcesThroughErrorsAndPanics|TestAcquisitionRequiresIssuedAuthorityAndCapacity|TestAcquireRevokedWorkerRetainsChargeDuringRollback|TestAcquireCanceledFactoryRollback|TestBuildCollectionRollsBackOnErrorAndPanic)$' . ./pkg/vm ./pkg/engine ./pkg/sdk ./pkg/sdk/sdktest ./pkg/runtime
```

| Check | Result |
|---|---|
| Explicit test package | Exit 0, 1.51 s. Nine top-level tests, 44 passing leaves, no skips. [Normalized observations](observations.txt) retain the case and logged output. Read the assertions for error identity, physical reads and counts. |
| Race build and execution | Exit 0, 3.88 s. No race reported for the exercised paths. This does not qualify an integrated concurrent owner. |
| Vet and formatting | Vet exit 0, 0.15 s. No files listed by gofmt. |
| Existing P contracts | Exit 0, 1.42 s. All 13 selected top-level tests ran in six packages, 56 passing events including parents, no skips. |

The commands use an external temporary directory for observations. Preserve the exit of `go test` separately from log normalization. In particular, an empty output file cannot prove a clean run.

## Historical inputs

With the X2j object from [#1205](https://github.com/MontFerret/ferret/pull/1205) available in the same clone, continue in the same shell. These commands only read saved evidence.

```bash
j=28dbd3b5fea2dd219b370510dbc59f4e306ca564
mkdir "$scratch/j"
git archive "$j" docs/maintainers/architecture/own-x2j | tar -xf - -C "$scratch/j" --strip-components=4
(cd "$scratch/j" && sha256sum -c evidence/SHA256SUMS)
python3 - "$scratch/j/evidence/api/surface" <<'PY'
import gzip, sys
from pathlib import Path

def inventory(name):
    with gzip.open(Path(sys.argv[1]) / (name + ".tsv.gz"), "rt") as rows:
        return dict(row.rstrip("\n").split("\t", 1) for row in rows)

for group in ("eight", "compat"):
    a, p, g = [inventory(group + "-" + ref) for ref in ("alpha", "P", "G")]
    for before, after in [(a, p), (a, g), (p, g)]:
        same = len(before.items() & after.items())
        changed = len(before.keys() & after.keys()) - same
        print(group, same, len(after.keys()-before.keys()), len(before.keys()-after.keys()), changed)
PY
```

All 138 entries verified. Compare the printed same, added, removed and changed counts with the [matrix](compatibility.md#baseline). The comparison reuses the [compiled inventories](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/surface.log), [fresh G and migrated outcomes](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/migration/join.log), [physical frame probe](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/migration/recheck.log) and [cost report](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/cost.md). It does not rerun historical qualifications or infer a new performance result.

## Review scope

Author review covered the complete diff against P under [REVIEW.md](../../../../REVIEW.md). The critical distinctions are admission versus release, installed behavior versus test policy, and source compatibility versus actual disposal. During fixture development the first split check compared a joined SDK drain directly with a sentinel. The corrected check requires exactly one report, verifies the ordered causes and checks `errors.Is`. All three optimization levels passed. The native refusal check fixes the missing observation in [X2j's P probe](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/routes/codec-p.log) without changing that historical record.

Review also separated physical release order from error order, checked P settlement before VM close and added a panicking fallback control. The final local checks passed. No material finding remains in the research diff. The release decision stays with maintainers. There are no changes to the root build, public documentation, FQL, generated sources, benchmark policy or dependencies. The full root suite, hosted qualification, provider builds, live services and benchmarks are outside the evidence here. A passing policy fixture does not close the [implementation gates](contract.md#what-would-lift-the-hold).
