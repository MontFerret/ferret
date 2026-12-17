# Reproduce OWN.X2k

The [initial draft](https://github.com/MontFerret/ferret/commit/4919854ab8ee6a7bc9aadc929d7d727c456547e5) and this revision touch only `docs/maintainers/architecture/own-x2k/`. Run from the repository root in one Bash session. The root `./...` wildcard skips the fixtures under `testdata`. The policy package uses P's compiler, VM, SDK and engine. The disposal test runs in two external modules, one adapter at a time.

## Fresh checks

Used Go 1.27.4 on linux/amd64, a C compiler, Git, Bash, GNU coreutils, shasum and Python 3. Use a fresh scratch directory outside the checkout. Warm the module cache in a disposable copy so `go doc` can resolve the full graph offline. Build caches can be reused. Every test uses `-count=1`.

```bash
set -euo pipefail
repo=$PWD
d=docs/maintainers/architecture/own-x2k
s=$(mktemp -d)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=4 CGO_ENABLED=1 GOFLAGS=
go version
mkdir "$s/prewarm"
cp go.mod go.sum "$s/prewarm"
(cd "$s/prewarm" && go mod download all && go mod verify)
export GOPROXY=off
pkg=./$d/testdata/cleanup
policy='^(TestHostToRaw|TestNativeRefusal|TestResultCustody|TestCancellation|TestPanicAndReporter|TestReporterAffinity|TestOutstandingDiagnostics|TestPrivateFailure|TestRawFailure)$'
existing='^(TestDetachedTerminalCleanup|TestResultClosesMixedResourceIdentities|TestDetachedResultDrainsPastCleanupPanic|TestTailCallEliminationFrameOwnedResourcesOnFailure|TestIsolatedAcquisitionSurvivesProtectedCall|TestProductionCallContextKeepsLegacyOwnership|TestSessionAfterRunFailurePreservesOutputAndResourceOwnership|TestSessionMsgpackEarlyAdoptionPreservesHookAndCleanupOrder|TestSessionCustomCodecRetainsOwnershipHook|TestManagedScopeRetainsAcceptedResourcesThroughErrorsAndPanics|TestAcquisitionRequiresIssuedAuthorityAndCapacity|TestAcquireRevokedWorkerRetainsChargeDuringRollback|TestAcquireCanceledFactoryRollback|TestBuildCollectionRollsBackOnErrorAndPanic)$'
gofmt -l "$d/testdata"
time go test -mod=readonly -v -count=1 -timeout=60s -run "$policy" "$pkg" >"$s/fixtures.log"
awk '/^=== RUN/{test=$3} /_test.go:[0-9]+: /{sub(/^.*_test.go:[0-9]+: /,""); print test, $0}' "$s/fixtures.log" >"$s/observations.txt"
diff -u "$d/observations.txt" "$s/observations.txt"
time go test -mod=readonly -v -count=1 -timeout=120s -run "$existing" . ./pkg/vm ./pkg/engine ./pkg/sdk ./pkg/sdk/sdktest ./pkg/runtime >"$s/existing.log"
time go vet -mod=readonly "$pkg"
time go test -mod=readonly -race -v -count=1 -timeout=90s -run "$policy" "$pkg" >"$s/policy-race.log"
for log in fixtures policy-race existing; do
    grep -E '^(--- PASS:|ok[[:space:]])' "$s/$log.log"
    if grep -E -- '--- (SKIP|FAIL):|no tests to run' "$s/$log.log"; then exit 1; fi
done
```

| Check | Recorded X2k.1 result | Wall time including builds |
|---|---|---|
| Policy package | Exit 0. All nine top-level names, 44 passing leaves, no skips. [Normalized observations](observations.txt) match the original byte for byte. | 23.15 s |
| Selected existing P tests | Exit 0. All 14 names in six packages, 59 passing events including parents, no skips. Adds `TestResultClosesMixedResourceIdentities` to the previous 13. | 9.12 s |
| Policy vet and formatting | Vet exit 0. No files listed by gofmt. | 3.54 s for vet |
| Policy race | Exit 0. Same nine names and 44 leaves. No race reported on these paths. | 50.26 s |

The [previous run](https://github.com/MontFerret/ferret/blob/4919854ab8ee6a7bc9aadc929d7d727c456547e5/docs/maintainers/architecture/own-x2k/verification.md) used Go 1.26.12. These times describe local verification only.

## F4 and F5 follow-up

The [preferred-policy fixture](testdata/cleanup/preferred_test.go) uses the
`join` route directly. The original selection above retains the historical
`TestPanicAndReporter` split controls and their recorded results.

Use the environment, `d`, `pkg` and scratch directory from the preceding
block. Run both selections with the race detector as well as ordinarily.

```bash
preferred='^(TestPreferredJoinFailure|TestPreferredJoinClose|TestPreferredJoinPropagatingPanic|TestPreferredJoinDistinctOperations)$'
go test -mod=readonly -v -count=1 -timeout=60s -run "$preferred" "$pkg" >"$s/preferred.log"
go test -mod=readonly -race -v -count=1 -timeout=90s -run "$preferred" "$pkg" >"$s/preferred-race.log"
awk '/^=== RUN/{test=$3} /_test.go:[0-9]+: /{sub(/^.*_test.go:[0-9]+: /,""); print test, $0}' "$s/policy-race.log" >"$s/race-observations.txt"
diff -u "$d/observations.txt" "$s/race-observations.txt"
for log in preferred preferred-race; do
    grep -E '^(--- PASS:|ok[[:space:]])' "$s/$log.log"
    if grep -E -- '--- (SKIP|FAIL):|no tests to run' "$s/$log.log"; then exit 1; fi
done
```

On Go 1.27.4 darwin/arm64, the new tests against the
[reviewed fixture](https://github.com/MontFerret/ferret/commit/0ec7d51fa7a8e74ed741e66fc7fbce416be11cdd)
failed in eight expected cases. Four found extra diagnostic attempts when the
drain supplied individual errors. Four found wrappers around sole errors.
The empty-drain, prejoined-drain and distinct-operation controls passed.

After the amendments, all four named preferred tests and their 21 leaves
passed ordinarily and under race. The nine historical tests and their 44
leaves passed in both modes, with observations matching byte for byte. No
tests were skipped. Focused vet and fixture formatting checks passed. The
other P, G and disposal results on this page record earlier runs.

## Frozen trees and disposal

Fetch missing [historical pins](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/baseline/generate.log) before making a shared scratch clone. The [X2g driver](https://github.com/MontFerret/ferret/blob/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g/replay.md#inputs) checks out its own X2f input inside scratch. Use only generation and freeze from [X2j's replay](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/replay.md). Do not overlay fixtures on P or G.

```bash
p=6c656a22056df37da4103596ba31510b4801c0f6
g=062bbe7f43944ce9718470e0f6fcac6caef68184
j=28dbd3b5fea2dd219b370510dbc59f4e306ca564
base=docs/maintainers/architecture
git fetch --no-tags origin refs/pull/{1189,1191,1192,1193,1194,1195,1197,1198,1200,1202,1205}/head
mkdir "$s/P" "$s/j"
git archive "$p" | tar -xf - -C "$s/P"
git archive "$j" "$base/own-x2j" | tar -xf - -C "$s/j" --strip-components=4
awk '$2 ~ /^[a-f0-9]{40}$/ {print $2}' "$s/j/evidence/baseline/generate.log" |
    while read -r pin; do git cat-file -e "$pin^{commit}" || git fetch --no-tags origin "$pin"; done
git clone --shared --no-checkout "$repo" "$s/ref"
git -C "$s/ref" checkout --detach "$g"
(cd "$s/ref/$base/own-x2g" && timeout 600 go run . "$s/w" >"$s/generate.txt" &&
    timeout 300 go run ./cmd/freeze "$s/w" >"$s/freeze.txt")
diff -u <(sed '/^go version /d' "$s/j/evidence/baseline/sources.txt") <(sed '/^go version /d' "$s/freeze.txt")
(cd "$s/w/G" && time go test -mod=readonly -count=1 -timeout=60s -v \
    -run '^(TestCX01CX02SameRunAndReuse|TestCatchPreservesCleanup)$' ./pkg/xqualification)
bash -n "$d/testdata/disposal/replay.sh"
time timeout 900 bash "$d/testdata/disposal/replay.sh" "$s/P" "$s/w/G" | tee "$s/disposal.log"
```

All source entries and the review policy matched. The toolchain line records a different host platform from X2j's darwin/arm64. The [replay script](testdata/disposal/replay.sh) independently hashes the clean P archive and generated G using sorted file hashes excluding `pkg/x2fbench`, then builds external consumers with local module replacements and `-mod=readonly`.

| Check | Observed result |
|---|---|
| Named G controls | Exit 0, 2.56 s. `TestCX01CX02SameRunAndReuse` and all three optimization levels of `TestCatchPreservesCleanup` passed their G assertions. See [authority](contract.md#authority-and-commit) and [recovery](cleanup.md#caught-traversal). |
| [Disposal replay](disposal.txt) | Script exit 0, 7.73 s with warm caches. Both source hashes matched. Public type present on P and absent on G. Both partner vet runs and formatting passed. |
| `TestObserved` and `TestMissingSiblingControl` | Exit 0 on each tree in ordinary and race runs, two named passes per run, no skips. The corrupted copy exposes a missing C on P and A on G. |
| `TestProposed` alone | Exit 1 on each tree as expected. P `[release-order]`. G `[B-identity typed-panic]`. [Why they differ](cleanup.md#proposed-disposal-and-disagreements). |

The script checks the named results under 60-second test deadlines, 90 seconds with the race detector. It accepts only the stated proposal failures on these two pins. Build errors, skips, empty selections, unexpected panics, timeouts or different mismatches are gaps requiring investigation. A future implementation must pass the proposal directly. The [raw log](disposal.txt) contains synthetic errors and stack-presence checks, without machine paths or stack contents.

## Historical inputs

Continue in the same shell to check the archived evidence and recount the compiled API inventories.

```bash
(cd "$s/j" && sha256sum -c evidence/SHA256SUMS)
python3 - "$s/j/evidence/api/surface" <<'PY'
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

Compare package-qualified top-level test declarations in P's Linux file selection against the union in [X2j's eight-package inventory](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/baseline/join/universe.tsv.gz). This is a source inventory. It runs no test suite.

```bash
(cd "$s/P" && go list -mod=readonly -f '{{.ImportPath}} {{.Dir}} {{join .TestGoFiles " "}} {{join .XTestGoFiles " "}}' \
    ./pkg/{runtime,sdk,vm,stdlib/collections,engine,engine/internal/session,encoding/json} ./test/integration/vm) >"$s/packages.txt"
python3 - "$s" <<'PY'
import csv, gzip, re, sys
from collections import Counter
from pathlib import Path
s = Path(sys.argv[1])
current = set()
for line in (s/'packages.txt').read_text().splitlines():
    pkg, directory, *files = line.split()
    for file in files:
        names = re.findall(r'^func (Test[A-Z0-9_]\w*)\(', (Path(directory)/file).read_text(), re.M)
        current.update(pkg.split('/v2/')[1] + ' ' + name for name in names)
with gzip.open(s/'j/evidence/baseline/join/universe.tsv.gz', 'rt') as rows:
    missing = current - {row['case'] for row in csv.DictReader(rows, delimiter='\t')}
print(len(current), len(missing), Counter(k.split()[0] for k in missing))
PY
```

Of 1,031 P names, 75 are absent. These comprise 37 runtime, 21 SDK, 10 VM, six engine/internal/session and one stdlib/collections. [Four VM examples](compatibility.md#separating-staging-from-guarantees) have fresh P controls. No omitted test was ported or reclassified.

## Review scope

The [initial review](https://github.com/MontFerret/ferret/blob/4919854ab8ee6a7bc9aadc929d7d727c456547e5/docs/maintainers/architecture/own-x2k/verification.md#review-scope) checked the policy controls. The critical distinctions are admission versus release, installed behavior versus test policy, and source compatibility versus actual disposal. During fixture development the first split check compared a joined SDK drain directly with a sentinel. The corrected check requires exactly one report, verifies the ordered causes and checks `errors.Is`. All three optimization levels passed. The native refusal check fixes the missing observation in [X2j's P probe](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/routes/codec-p.log) without changing that historical record.

**X2k.1 author review.** Reviewed the working changes on `4919854a` and the full PR diff against P under [REVIEW.md](../../../../REVIEW.md), policy blob `ea55dfae6dd7a99662b1492e4506011eafb567c2`. The original fixture and 44 observations are unchanged. Checked the new comparisons against the pinned sources, the table entries against the compiled partners and the physical checks against the raw traces. The initial offline documentation query warned about missing modules, so the replay now warms the full graph and rejects module errors. A nil recursive close could conceal a nested drain. C now verifies that reentry leaves the release trace unchanged and Root invalid. Both trees passed the strengthened baseline and control checks, with only the documented proposal failures.

Replayed the Bash blocks in order from fresh exports, then reran the disposal script after strengthening reentry. Checked all named outcomes, Markdown links and anchors, source line ranges, Bash syntax, `gofmt -l`, `git diff --check` and the path list. No further material finding remains in this research diff. The root formatting target skips these fixtures and rewrites unrelated packages.

No changes to public interfaces, FQL, the active specification, module files or production code. Broader qualification, provider runs, benchmarks and OWN.X3 remain outside scope. The [implementation gates](contract.md#what-would-lift-the-hold) remain open.

**F4 and F5 follow-up author review.** Checked the complete candidate diff
under [REVIEW.md](../../../../REVIEW.md) with the original observations,
frozen inputs and disposal fixture intact. The preferred fixture returns sole
errors unchanged and sends one ordered diagnostic for an escaping panic's
drain. Verified the expected failures on the reviewed fixture and their
resolution in both focused runs. Checked documentation links, formatting and
whitespace. See the [maintainer decision](README.md#decisions-for-maintainers)
for the current status.
