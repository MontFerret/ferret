# PERF.1 evidence and replay

[Decision report](README.md) · [Findings](findings.csv) · [Hosted](hosted.csv) · [Diagnostics](diagnostics.csv) · [Artifact digests](artifacts.csv)

## Provenance

[Run 51747632387](https://github.com/MontFerret/ferret/actions/runs/51747632387)
used workflow revision `57927983c2074eeb133f5be4cee1cac598c99af2`.
The confirmation job ran on AMD EPYC 9V74. Its separate nightly candidate
used EPYC 7763, and screening reported no accepted reference for these
selectors. The latest successful candidate at the cutoff was
[51915684827](https://github.com/MontFerret/ferret/actions/runs/51915684827)
on Xeon Platinum 8573C. Its confirmation job on Xeon 6975P-C deferred all
six pending recovery checks. The latest compatible candidate was
[51276375787](https://github.com/MontFerret/ferret/actions/runs/51276375787),
also on pinned main.

| Paired comparison | Measurement runs (attempt 1) | Findings on this reference |
| --- | --- | ---: |
| `7ddea064 → 6c656a22` | 48737381658 → 49489286354 | 7 |
| `49c1ad8c → a9fe980b` | 47059780561 → 47494294344 | 10 |
| `01b3ee1a → a9fe980b` | 47289740535 → 47494294344 | 5 |
| `49c1ad8c → 57927983` | 47059780561 → 51276375787 | 10 original + 5 alternate references |

The [pre-confirmation state](https://github.com/MontFerret/ferret/blob/c263fc2ab0e45a890069d442674c30916cfe703f/dev/bench/monitor/v1/integration/state.json)
had 148 pending checks and zero checkpoints. The replay matched all requests,
94 sets of 32 files, 85 complete correction groups and the six recovery
requests in the [published state](https://github.com/MontFerret/ferret/blob/64fd6cb0cc4ae551cf9318d3bd2f0a7278907f3b/dev/bench/monitor/v1/integration/state.json).
The [cutoff state](https://github.com/MontFerret/ferret/blob/668af78058c7aa781e29351854cd6e427aa944eb/dev/bench/monitor/v1/integration/state.json)
retained those six. All 22 live issue sections matched the input IDs,
references and rounded results. The monitor can retain an earlier
`Reported` result when `Latest` changes. Tied results can select different
references during replay. We matched each actual published reference to
its recomputed family member and preserved its anchor.

All ZIP digests, requested series, cohorts, methods, passes and pair counts
matched. Six initial Git object misses in the diagnostics were followed by
successful fetches and checkouts. No failed, duplicate, missing or visibly
reversed samples appeared. ZIP times distinguish the expected order for
1,060 pairs and tie for 444. The raw files cannot independently attest
binary identities or order within ties. We used the monitor's alternating
schedule. Removing pair 8 for #1238 failed the count check. Substituting the
accepted checkpoint for previous bytes with identical medians failed
`reconcileConfirmations` on the baseline SHA.

## Reading the numbers

Hosted pairs use Linux/amd64, Ubuntu 24, AMD EPYC 9V74, four logical CPUs,
Go 1.26.0, epoch 1. The confirmation image was `20261129.29.1`. The accepted
measurement used `20261122.23.1`. [Cohort identity](../benchmark-cohorts.md)
excludes image revision. Hosted power state was unavailable.

[Findings](findings.csv) separates five-sample screens against each original
reference from 16-pair decisions. Zero `main_pairs` means matching hosted
pairs are unavailable. `local_comparison` points to the diagnostic selector.
Both pair tables include all three metrics. `delta` is candidate median
minus baseline median. Percentages use the baseline median and are blank
at zero. Order columns repeat this calculation for eight pairs per order.
Blank test fields are descriptive.

We used the producing [monitor](../../../../tools/benchmonitor/confirmation.go)
and [policy](../../../../.github/benchmark-policy.json) on raw observations.
Regression requires increases of at least one unit and at least 25%.
For recovery the warning condition (at least one unit and at least 10%)
must be false. The [one-sided sign test](../../../../tools/benchmonitor/analysis.go)
counts positive, tied and negative differences and excludes ties from its tail.
Recovery tests use `max(1, 0.10 × baseline) − (candidate − baseline)`
per pair. Both decisions require Holm p < 0.05 within candidate measurement,
package and exact family, including all requested references and metrics.
A confirmed increase takes precedence. Other complete comparisons are
inconclusive. Changed workloads or incompatible cohorts cannot substitute.

Historical families contain one latency test, two COUNT_DISTINCT tests or
four TRIM tests. On main, accepted COUNT_DISTINCT has one and TRIM two.
The hosted table includes alternate historical references for all affected
families. The local table uses separate families per experiment and selector.
It tests the recovery margin for the seven direct latency comparisons,
increases for latency controls, allocations for COUNT_DISTINCT and both
memory metrics for TRIM. Local outcomes describe that host only.

## Replay the hosted checks

From a full checkout containing the report, with GitHub Actions read access,
run the following in Bash while artifacts are retained.

```bash
set -eu
report=docs/maintainers/engineering/perf-1
e=$(mktemp -d)
tail -n +2 "$report/artifacts.csv" |
while IFS=, read -r run id name sha
do
  gh api "repos/MontFerret/ferret/actions/artifacts/$id/zip" > "$e/$id.zip"
  printf '%s  %s\n' "$sha" "$e/$id.zip" | shasum -a 256 -c -
done
unzip -q "$e/17840829137.zip" -d "$e/confirm"
git fetch origin gh-pages
path=dev/bench/monitor/v1/integration
git show "c263fc2ab0e45a890069d442674c30916cfe703f:$path/state.json" > "$e/before.json"
git show "64fd6cb0cc4ae551cf9318d3bd2f0a7278907f3b:$path/state.json" > "$e/after.json"
```

Join `before.json` Pending keys to `confirm/product.json` Progress.
The hosted selector is the first 16 hex digits of SHA-256 over Go JSON
`[Base, Candidate, Series]` from the request. Read
`confirm/confirmation/<selector>/pair-NN-{baseline,candidate}.txt` in
numeric order. The [monitor](../../../../tools/benchmonitor/confirmation.go#L286-L307)
computes each paired result before Holm adjustment. For #1251,
`0add2d262757078b` has medians 1,666,613 and 2,344,795.5 ns/op.
All 16 differences are positive, giving p = 1/65,536 in a one-test family.

## Repeat a comparison

Use a fresh directory and an idle machine. This Bash example checks #1251
against pinned main. Select the other full SHAs and names from the findings.
Compile each revision once, then finish all builds before collecting pairs.

```bash
set -eu
root=$(mktemp -d)
export GOTOOLCHAIN=go1.26.0 GOWORK=off CGO_ENABLED=0 GOMAXPROCS=4 GOAMD64=v1 GOFLAGS='' GOEXPERIMENT=''
go version
git worktree add --detach "$root/baseline" 7ddea06439c4110e5ae54be0cfb09849d267fc7b
git worktree add --detach "$root/candidate" 57927983c2074eeb133f5be4cee1cac598c99af2
for arm in baseline candidate
do
  (cd "$root/$arm" && go test -p=2 -c -o "$root/$arm.test" ./test/benchmarks)
  shasum -a 256 "$root/$arm.test"
done
name=BenchmarkGlobalCollectAggregateLarge_Basic
for i in {1..16}
do
  if ((i%2)); then order="baseline candidate"; else order="candidate baseline"; fi
  for arm in $order
  do
    file=$(printf '%s/pair-%02d-%s.txt' "$root" "$i" "$arm")
    status=0
    (cd "$root/$arm/test/benchmarks" && "$root/$arm.test" -test.run='^$' \
      -test.bench="^$name$" -test.benchmem -test.count=1 -test.benchtime=1s \
      -test.timeout=55m) > "$file" 2>&1 || status=$?
    echo "$i $arm $status" >> "$root/order.log"
    test "$status" = 0
    grep -qx PASS "$file"
    test "$(grep -c "^$name-4 " "$file")" = 1
    test "$(grep -c '^Benchmark' "$file")" = 1
  done
done
```

## Local evidence

The local host was an Apple M2 Max, Darwin 25.6.0 arm64, 12 logical CPUs,
AC power, mode 0, Go 1.26.0, GOARM64 v8.0. Other flags matched the example
above. No runner image applied. Builds finished before timing and only one
benchmark process ran at a time. Other applications were active (34–76%
idle CPU in snapshots before each comparison), so these timings lack idle-host isolation.

`direct` uses each missing original baseline against main. `aa` puts the
same baseline binary in both arms. `history` replays the historical builds.
`boundary` compares `b4c281cd` and `93541bfb` on the two Basic probes.
`hunk` compares `7ddea064` to the same tree with just
`pkg/encoding/json/encoder.go` overlaid from `6c656a22`. In diagnostics,
the selector is the local log directory name.

Separate overlays stopped timing for output checks. FQL, parameters, level,
setup, seeded context, run and close matched. Both TRIM forms returned
`value`, COUNT_DISTINCT returned 8, MATCH returned 10 and WAITFOR returned
`[1]`. The UDF returned 2 through 501. The aggregate gave count 10,000,
sum 50,005,000, min 1, max 10,000 and mean 5,000.5.

For each of the nine memory selectors at each of the five revisions in the
report, we profiled 20,000 iterations outside the experiment. For example,
use the candidate from the preceding commands to check TRIM on main.
We read the profiles with Go 1.27.4.

```bash
binary="$root/candidate.test"
profile="$root/trim.pprof"
name=BenchmarkStdlibTrimChars_Basic
(cd "$root/candidate/test/benchmarks" && "$binary" -test.run='^$' -test.bench="^$name$" -test.count=1 -test.benchmem \
  -test.benchtime=20000x -test.memprofilerate=1 -test.memprofile="$profile")
GOTOOLCHAIN=local go tool pprof -alloc_objects -list=NewDirectCallContext "$binary" "$profile"
```

The maintainer-local evidence copy is under
`~/Work/evidence/ferret/perf-1-57927983-20261226/`. Its `REPLAY.md` gives
the complete commands for the Go overlay, negative controls, profiles and
CSV export. Verify the directory with `shasum -a 256 -c SHA256SUMS`.
The SHA-256 of that manifest is
`28c23c79295093f86d27e154cd7982f30f556a448c3fd1eee0b373e7fa52539b`. Raw logs, build identities, profiles, binaries and experimental
overlays stay outside the PR.
