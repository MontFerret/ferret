# Replaying the compiler scaling checks

[Results and qualification](README.md) · [Benchmark policy](../workflow.md#thresholds-and-qualification)

Use Bash from the repository root at the COMP.5 revision. Use a full clone,
Go 1.26.9 on `PATH` and a quiet host. Keep raw files outside the checkout.
The monitor runs child commands with `GOTOOLCHAIN=local`. Confirm that
`go version` selects the intended binary. For the local comparisons use
one logical worker, default GC and no CPU profiling.

```bash
set -euo pipefail
root=$PWD
work=$(mktemp -d)
export GOWORK=off CGO_ENABLED=0 GOTOOLCHAIN=local GOMAXPROCS=1 GOGC=100
unset GOFLAGS GOEXPERIMENT GOMEMLIMIT GODEBUG
go version
make -s bench-config-integration
go -C tools/benchmonitor test -count=1 -run '^TestCompilerScalingWarmInventory$' -v .
FERRET_COMPILER_SCALING_SIZES=256,500,1000 go test -count=1 -v \
  -run '^TestCompilerScalingWorkloadSemantics$/^(LiteralAddition|LiteralAdditionOpen|SumArguments|SumArgumentsOpen|VariadicCall)$/^n=(256|500|1000)$' \
  ./test/integration/compiler
```

Expect `1s`, `55m` and `./test/benchmarks/...`. Check 60 passing mode leaves
with no skips. For the larger controls use `FERRET_COMPILER_SCALING_SIZES=4000`,
add `ArithmeticChain|ArgumentList` to the shape group and replace the final
component by `^n=4000$`. Expect 28 mode leaves. Keep the selector exact.
The size override can expand unrelated tests too.

## Five independent samples

```bash
for i in 1 2 3 4 5; do
  dir="$work/raw/benchmark-output-main-integration-$i"
  mkdir -p "$dir"
  make -s bench-integration BENCH_FILTER=BenchmarkCompilerScalingWarm \
    BENCH_COUNT=1 BENCH_TIME=1s BENCH_TIMEOUT=55m \
    > "$dir/benchmark-integration-output.txt"
done
bash scripts/combine-benchmark-samples.sh "$work/raw" integration \
  "$work/benchmark-integration-output.txt"
```

Check each exit and each file separately against the
[expected names and source sizes](README.md#monitored-series). The combiner
checks for output in five files. It cannot detect a leaf absent in all five.
Use the [inventory test](../../../../tools/benchmonitor/compiler_scaling_test.go)
for a single-iteration smoke check of the real entry point. For a complete
inventory diff, run `make -s bench-integration BENCH_TIME=1x BENCH_COUNT=1`
on the unmodified base and on the candidate and compare names, metric keys
and method digests. Ignore the timing from discovery.

For incremental cost use a separate **unmodified** base checkout at
`5f0b36bf`. Alternate five pairs of the filtered Make command above and
five pairs of `go -C tools/benchmonitor test -v -count=1 -run '^TestCompilerScalingWarmInventory$' .`
with populated build caches. Expect empty selections only on that base.
Record elapsed time and maximum RSS per invocation (Darwin `wait4`).
Subtract each paired base value before taking the median. For build-cache
sensitivity repeat the inventory test for three pairs, each invocation with
`GOCACHE=$(mktemp -d)` and `GOPROXY=off` after fetching dependencies.

To check the builder contribution locally, call
[`discoverFamilies`](../../../../tools/benchmonitor/workloads.go) with
the same test package and a temporary root for the policy inputs. Copy the
inputs into that root. Compare the family digests before and after editing
`SUM` in the temporary builder. Repeat from the original inputs with only
the new phase removed from a policy copy. Only the new family should change
in either comparison. Check qualification against the same read-only Pages
snapshot using [`qualifies`](../../../../tools/benchmonitor/analysis.go).

## Rebuild the two regressions

The earlier revision plays the regressed candidate in each pair. Put the
same two files on all four revisions in disposable clones. The existing
`mustNewCompiler` helper must also match. The unmodified `5f0b36bf` compiler
with these fixtures supplies the main side of the current comparison.

```bash
for rev in 8822c9f9 0566c89c 8e0b64da 5f0b36bf; do
  dir="$work/$rev"
  git clone -q --no-checkout --shared "$root" "$dir"
  git -C "$dir" checkout -q --detach "$rev"
  git -C "$dir" log -1 --format='%H %P'
  mkdir -p "$dir/test/internal/compilerscaling"
  for f in test/internal/compilerscaling/sources.go \
           test/benchmarks/bench_compiler_scaling_test.go; do
    cp "$root/$f" "$dir/$f"
    cmp "$root/$f" "$dir/$f"
  done
  cmp test/benchmarks/compiler_test.go "$dir/test/benchmarks/compiler_test.go"
  go -C "$dir" test -c -o "$work/$rev.test" ./test/benchmarks
done
go test -c -o "$work/candidate.test" ./test/benchmarks
```

Use one process at a time from the benchmark package directory. In each
round run the reference first on odd pairs and second on even pairs.
Use different output directories for the two drills and the same-binary
control. The following helper also works for the fixed-work comparison.

```bash
paired_runs() {
  local label=$1 fixed=$2 older=$3 pairs=$4 duration=$5 filter=$6
  local i side arm dir
  mkdir -p "$work/$label"
  for ((i=1; i<=pairs; i++)); do
    for side in $((1-i%2)) $((i%2)); do
      arm=$fixed
      if ((side)); then arm=$older; fi
      dir="$work/$arm"
      if [[ $arm == candidate ]]; then dir=$root; fi
      (cd "$dir/test/benchmarks" && "$work/$arm.test" \
        -test.run='^$' -test.bench="$filter" -test.benchmem \
        -test.count=1 -test.timeout=55m -test.benchtime="$duration") \
        > "$work/$label/$i-$side.txt"
    done
  done
}
family='^BenchmarkCompilerScalingWarm$'
paired_runs args 0566c89c 8822c9f9 5 1s "$family"
paired_runs add 5f0b36bf 8e0b64da 5 1s "$family"
paired_runs control 5f0b36bf 5f0b36bf 5 1s "$family"
```

For a descriptive check with the version of `benchstat` from
`make install-tools`, run the following in the same shell.

```bash
for label in args add control; do
  cat "$work/$label/"*-0.txt > "$work/$label-first.txt"
  cat "$work/$label/"*-1.txt > "$work/$label-second.txt"
  benchstat "first=$work/$label-first.txt" "second=$work/$label-second.txt"
done
```

For the isolated monitor replay, use a temporary test in the
[monitor module](../../../../tools/benchmonitor). Load the candidate policy
and integration config, then call `inventory` for each source tree. Require
the same method for this family and equal `currentEnvironment` cohorts.
Use `parseFile` and `measurement.addSample` on each set of five. First verify
that `screen` leaves the new rows unqualified. Only in the local test, bind
the family to the fixed measurement as a reviewed run and screen against
that single `previous` reference. Use fresh temporary storage per comparison.
`screenMetric` skips identical SHAs. Give the two control samples distinct
local commit IDs with the same tree and use the same binary on both sides.

For every requested selector run [16 alternating pairs](../../../../tools/benchmonitor/confirmation.go)
with the same `1s` duration. Seed `pairRunner` with the prepared roots and
binaries, then call `collectConfirmations` and `reconcileConfirmations`.
Require every pending check to finish before interpreting the family.
The next example replays timing for one selector and measures growth
with fixed iteration counts.

```bash
paired_runs args1000 0566c89c 8822c9f9 16 1s \
  "$family/^SumArguments$/^n=1000$/^Full$"
for shape in LiteralAddition SumArguments; do
  for n in 256 500 1000; do
    filter="$family/^$shape$/^n=$n$/^Full$"
    paired_runs "now-$shape-$n" 5f0b36bf candidate 10 10x "$filter"
    if [[ $shape == LiteralAddition ]]; then
      paired_runs "add-$n" 5f0b36bf 8e0b64da 10 10x "$filter"
    else
      paired_runs "args-$n" 0566c89c 8822c9f9 10 10x "$filter"
    fi
  done
done
```

## First compilation and large cases

Build `./test/integration/compiler` separately on each arm. Its opt-in
[scaling benchmarks](../../../../test/integration/compiler/compiler_scaling_bench_test.go)
offer many more cases under the same warm name. Select exactly one leaf
per fresh process, with no tests or other benchmarks. The cold invocation
includes the first compile. The warm invocation compiles once before timing.

```bash
go test -c -o "$work/scaling.test" ./test/integration/compiler
for regime in Cold Warm; do
  duration=1x
  if [[ $regime == Warm ]]; then duration=3x; fi
  (cd test/integration/compiler && "$work/scaling.test" -test.run='^$' \
    -test.bench="^BenchmarkCompilerScaling$regime$/^LiteralAddition$/^n=4000$/^Full$" \
    -test.benchtime="$duration" -test.benchmem -test.count=1 -test.timeout=55m)
done
```

Repeat six alternating pairs per regime and shape. Select `LiteralAdditionOpen`,
`SumArguments`, `SumArgumentsOpen`, `ArithmeticChain` and `ArgumentList` in
turn. For the single-iteration contrast, use this cold binary and the monitored
warm binary at `1x` per leaf, each in its own process. For the longer
warm `ArgumentList` and `SumArguments` check at 4,000 use 16 alternating
pairs at `10x` in the opt-in harness on the base and PR. Keep profiling,
larger inputs and `-tags compilercontrols` out of routine collection.
See the [archived profiling method](../comp-1/independent/replay.md#profiles-and-stage-attribution).

## Hosted qualification

For the [December 30 review](README.md#after-merge), start a new Bash
shell at the root of the COMP.5a checkout with Go 1.26.0 and the
`gh-pages` history.
Save the [candidate](https://github.com/MontFerret/ferret/actions/runs/52703344314/artifacts/18226675619)
and [screening](https://github.com/MontFerret/ferret/actions/runs/52703344314/artifacts/18226631001)
ZIPs as `18226675619.zip` and `18226631001.zip` in an empty directory
outside Git. Set `archive` to its absolute path.

```bash
set -euo pipefail
pages=ea64120f46ab7389ee5632ac3ace2cf7e810c060
cohort=59d0b54ca48199487693aae6b4f42abdce37b8783c623be1d1ae9871719d2b22
file=dev/bench/monitor/v1/integration/measurements/52703344314-1.json.gz
(cd "$archive" && sha256sum -c <<'SUMS'
f89e88ddc7d275d2346d2653fbf7a6fb8199648cf10c9927fd7a213e65a1df9d  18226675619.zip
75835511539da95ba07e708a57ec9ae38142ce505af1fde3ba87bc6853794e81  18226631001.zip
SUMS
)
work=$(mktemp -d)
unzip -q "$archive/18226675619.zip" -d "$work/candidate"
unzip -q "$archive/18226631001.zip" -d "$work/screen"
git show "$pages:$file" | cmp - "$work/candidate/normalized/$file"
git show "$pages:dev/bench/integration/cohorts/$cohort.js" > "$work/chart.js"
git archive "$pages^" dev/bench/monitor/v1 dev/bench/integration | tar -x -C "$work"
git show d07c4a3abf4a1a505a89d55434f2a59871549e6c:.github/benchmark-policy.json > "$work/before.json"
gzip -dc "$work/candidate/normalized/$file" | jq -r '
  .Rows[] | select(.Family == "BenchmarkCompilerScalingWarm") |
  [.Name, .Method, .Values["src-B"][0], (.Values["ns/op"] | sort | .[2])] | @tsv'
grep BenchmarkCompilerScalingWarm "$work/screen/screening-details.md"
```

Check `candidate/product.json` for integration candidate `52703344314-1`.
Recompute the [cohort](../benchmark-cohorts.md) with `m.Environment.cohort()`
using all recorded settings except the image revision. Parse the
chart assignment as JSON after removing its prefix. Match commit
`ff58195cabe1955af7c649a0c0443893627081fc` and scheduled date
`1798615756000` (milliseconds). Match each raw sample to the normalized
and chart values, including iterations and `src-B`. Require each
[Full leaf](README.md#monitored-series) once per sample with method
`ee42f0223356fd000bcd33b152c18df6bf3663b7d4261863688bac413f326c96`.

In a temporary [monitor test](../../../../tools/benchmonitor/cohort_replay_test.go),
use `inventory` and `parseFile` to regenerate the rows. Call
`stagePublication` on separate copies of the parent state with each
policy. The old policy must reproduce `screen/screening-details.md`.
Only the six warm exclusions change to missing accepted baselines.
For a **simulation**, use the resulting state and a new candidate ID,
later timestamp and different SHA. Double only the three screened metrics
on each warm leaf. Expect 18 confirmation requests against previous
`52703344314-1` for this family. Reusing the published SHA must yield
zero fresh previous comparisons. Keep simulations out of hosted evidence.
