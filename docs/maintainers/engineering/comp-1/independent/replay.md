# Replaying the independent #1089 comparison

Start at this report revision in a full Ferret clone. Use Bash, the pinned
toolchain, an idle host and a directory on a volume with room for test
binaries and profiles. Nothing below changes the source checkout. Fetch the
contributor's object in the temporary clone only if missing. The
[original commit](https://github.com/DabbleLabs-UK/ferret/commit/4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e)
already includes the benchmark.

## Measurement conditions

* Native macOS 26.7.3 (25G342), Apple M2 Max, eight performance and
  four efficiency cores, 96 GiB RAM, AC power. Go 1.26.9 darwin/arm64,
  `CGO_ENABLED=1`, `GOWORK=off`, `GOFLAGS='-p=2 -mod=readonly'` and
  `GOGC=100` except in a separate [GC control](cache-gc.csv).
  At most two build jobs. `GOMAXPROCS=2` with `-test.cpu=1`
  for timings. Profiling and stage probes set `GOMAXPROCS=1`. The GC
  memory target was 12 GiB during native measurement and 4 GiB for
  ordinary verification.
* Linux/arm64 in Docker Desktop on the same computer. Kernel
  `7.0.14-linuxkit`, four guest CPUs, 12,527,104,000 guest bytes,
  image `python:3.13-slim-bookworm`,
  `sha256:e7eb637a371cde6969075753238611dfda78dc9eeea4b5790708ebf4f1addee7`.
  A stand-alone Go 1.26.9 binary ran as UID 65534 in each container.
  Container setup and image startup fall outside the benchmark clock.

The [measurements](measurements.csv) cover all 7,199 initial native and
120 Linux process runs, with no resource stops. The largest sampled native
resident size was 11,081 MiB. The lowest starting idle fraction was
0.8402 and the minimum free plus inactive memory was 56.1 GiB. We used
Mach processor ticks on the host for both cohorts. When no ticks advanced,
the idle reading was zero. A preflight reading then required a fresh
window. The rule below also retried long comparisons on a zero reading.
Short processes can finish before counters advance.

Before the cache lifetime follow-up, 19,526 sequential processes contributed data.
They include the 7,319 initial runs, 269 native stage and profile runs,
26 Linux CPU profiles, 768 retention runs, 128 high-water measurements
and 11,016 small-query checks. We archived and repeated 190 additional
groups (457 processes). Of those, 182 had a zero idle reading during
a long process and eight had a positive reading below 70%. None crossed
a resource stop or changed power source. We checked the start and end
times of all 19,983 processes for overlap.

The [cache comparison](cache.csv) added 1,120 processes,
[confirmation](cache-confirmation.csv) added 3,672 and the GC control
added 192 timings and 96 separate traces. We repeated 49 more groups
(162 processes), 47 after a zero reading and two after a low nonzero
reading. No resource stop occurred. The combined audit including
retries found no overlaps in 25,225 processes. Independent reviewer
replays are separate.

## Reconstruct the trees

```bash
set -euo pipefail
src=$PWD
work=$(mktemp -d)
base=57927983c2074eeb133f5be4cee1cac598c99af2
fork=4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e
now=0566c89c75888673ded22505dcbf9aacc4c4d98d
git clone -q --no-checkout --shared "$src" "$work/pins"
cd "$work/pins"
git cat-file -e "$fork^{commit}" 2>/dev/null ||
  git fetch --no-tags https://github.com/DabbleLabs-UK/ferret.git "$fork"
test "$(git rev-parse "$fork^")" = "$base"
test "$(git rev-parse "$fork^{tree}")" = 0d101f2f6cc272701c01b935415b7af7081081c5
git diff --stat "$base" "$fork"

opt=pkg/compiler/internal/optimization
git diff --binary "$base" "$fork" -- test/benchmarks > "$work/00.patch"
git diff --binary "$base" "$fork" -- pkg/compiler/internal/{binding_compiler,concat_plan,core/symbols,type_facts}.go test/integration/vm > "$work/A.patch"
git diff --binary "$base" "$fork" -- "$opt"/{interference,interference_test,pass_register_coalescing}.go > "$work/B.patch"
git diff --binary "$base" "$fork" -- "$opt"/{coalescing,live_after,live_after_test,register_pool,renumbering}.go > "$work/C.patch"
git diff --binary "$base" "$fork" -- "$opt"/{const_fold,const_state,const_state_test,pass_constant_propagation}.go > "$work/D.patch"

for arm in base candidate A B C D BC ABC ABD ACD BCD parent current mainA mainD mainAD Bhelper allHelper; do
  dir="$work/$arm"
  git clone -q --no-checkout --shared "$work/pins" "$dir"
  rev=$base
  if [[ $arm == parent ]]; then rev=$now^; fi
  if [[ $arm == current || $arm == main* ]]; then rev=$now; fi
  git -C "$dir" checkout -q --detach "$rev"
  git -C "$dir" apply --index "$work/00.patch"
  parts=$arm
  if [[ $arm == candidate || $arm == allHelper ]]; then parts=ABCD; fi
  for p in A B C D; do
    if [[ $parts == *"$p"* ]]; then git -C "$dir" apply --index "$work/$p.patch"; fi
  done
  if [[ $arm == Bhelper || $arm == allHelper ]]; then
    git -C "$dir" restore --worktree --staged --source="$now" -- \
      "$opt"/{interference,pass_register_coalescing}.go
  fi
  git -C "$dir" diff --cached --check
  echo "$arm $(git -C "$dir" write-tree)"
done
test "$(git -C "$work/base" write-tree)" = 75d2c231fc2c677b0145013bf5e0204307a60019
test "$(git -C "$work/candidate" write-tree)" = 0d101f2f6cc272701c01b935415b7af7081081c5
```

Each arm includes 00, even the main pin. The 18 files in the supplied archive
were checked against the Git modes and blobs before adding probes. The
[tree manifest](trees.csv) uses Git tree IDs because the patch arms retain
the upstream commit as HEAD. The arm called `current` pins the main
revision tested here. Its first parent, `parent` (8822c9f9), isolates
the change merged in #1259.

## Verify before adding fixtures

```bash
export GOWORK=off GOMAXPROCS=2 GOFLAGS='-p=2 -mod=readonly' CGO_ENABLED=1
export GOMEMLIMIT=4GiB GOGC=100
focus=(./pkg/compiler/... ./pkg/vm/... ./test/integration/compiler
       ./test/integration/optimization ./test/integration/vm)
for v in go1.26.9 go1.27.5; do
  export GOTOOLCHAIN=$v
  go version
  for arm in candidate base; do
    (cd "$work/$arm"
     go test -count=1 -json "${focus[@]}" > "$work/$arm.$v.jsonl"
     go test -count=1 -race -json "${focus[@]}" > "$work/$arm.$v.race.jsonl")
  done
done
export GOTOOLCHAIN=go1.26.9
(cd "$work/candidate" && make verify-full)
```

The Makefile sets CGO to 0 for its own build and check recipes.
Use the [verification prerequisites](../../verification.md) and versions in
the pinned Makefile. Keep verification, profiling and measurements separate.

## Build once and run one leaf per process

The investigation used `go test -overlay` for extra test files. Copying
the same fixtures into **disposable** trees after checking the tree
identities is equivalent. The [scaling workload builders](../../../../../test/integration/compiler/compiler_scaling_workloads_test.go)
and [cold and warm loops](../../../../../test/integration/compiler/compiler_scaling_bench_test.go)
come from the main pin. The extra two sizes make the valid inputs exactly
16,384 bytes. The ordinary-query tag keeps the new leaves out of the existing
benchmark inventory.

```bash
export GOMEMLIMIT=12GiB
for arm in base candidate A B C D BC ABC ABD ACD BCD parent current mainA mainD mainAD Bhelper allHelper; do
  (
    cd "$work/$arm"
    ic=test/integration/compiler
    for f in compiler_scaling_{bench,semantics,workloads} compiler_snapshot{,_generator} compiler_evaluation_order; do
      git -C "$src" show "$now:$ic/${f}_test.go" > "$ic/${f}_test.go"
    done
    cp "$src/test/benchmarks/bench_compiler_ordinary_test.go" test/benchmarks/
    cp "$src/pkg/compiler/internal/concat_binding_test.go" pkg/compiler/internal/
    cat > "$ic/independent_exact_test.go" <<'GO'
package compiler_test

func init() {
    compilerScalingSizes = append(compilerScalingSizes, 4095)
    compilerScalingSumSizes = append(compilerScalingSumSizes, 5458)
}
GO
    go test -tags=compilercontrols -c -o "$work/$arm.compiler" "./$ic"
    go test -tags=compilercontrols -c -o "$work/$arm.benchmarks" ./test/benchmarks
  )
done
cd "$work"
run_leaf() {
  "$1" -test.run='^$' -test.bench="$2" -test.count=1 -test.cpu=1 \
    -test.benchmem -test.benchtime="${3}x" -test.timeout=4m
}
run_leaf ./base.benchmarks '^BenchmarkCompilerScaling$/^ArithmeticChain$/^n=500$' 1
run_leaf ./candidate.compiler '^BenchmarkCompilerScalingCold$/^ArithmeticChain$/^n=500$/^Full$' 1
run_leaf ./candidate.benchmarks '^BenchmarkCompilerOrdinary$/^Trivial$/^Warm$' 1000
for round in 1 2 3 4 5 6; do
  arms=(base candidate)
  if (( round % 2 == 0 )); then arms=(candidate base); fi
  for arm in "${arms[@]}"; do
    run_leaf "./$arm.compiler" '^BenchmarkCompilerScalingWarm$/^ArithmeticChain$/^n=4000$/^Full$' 2
  done
done
```

The [measurement table](measurements.csv) is also a run list. Group by
`series,platform,shape,level,regime,n`. For each round run the `vs` arm
first on odd rounds and last on even rounds. The reference row has an empty `vs`. Use `ops` per
process and `samples + censored` processes per arm. A cold run is always
one compile. A warm run first compiles the same source once outside the
timed loop. Keep only a successful process with a single matching name,
the requested iteration count, `PASS` and all three Go metrics.

| Series | Selection |
| --- | --- |
| `supplied` | The exact five contributor benchmarks on the two 00 trees, default Full. One cold screening pair per cell. |
| `primary`, `limits` | Both regimes on the historical trees. Short controls use the seven `BenchmarkCompilerOrdinary` leaves. Other cells use `BenchmarkCompilerScaling{Cold,Warm}/shape/n=N/level`. |
| `levels`, `trivial-levels` | Additional warm None and Basic points. Full is in `primary`. For `trivial-levels` use the scaling binary for **all** levels at `n=1`. |
| `cost-*`, `isolate-*` | Common historical baseline independently paired with each named component or BC. |
| `drop-*` | All four against an arm missing one change. The suffix names the **retained** changes. |
| `merged` | The main pin against its immediate parent with identical 00 and test inputs. |
| `now`, `now-*` | Historical base vs the main pin, then that pin vs A, D, AD or one alternative applied there. |
| `choice-*`, `wide` | Experimental alternatives below. For `wide` alternate current, mainD, mainLive with the reverse order. |
| `linux` | A separate Linux/arm64 cohort. |

`ns`, `bytes` and `allocs` are per-compile medians across processes.
`p25` and `p75` use linear interpolation at (sample count − 1) × quantile.
Growth divides medians at exactly n and n/2 in the same series. A missing
denominator stays blank. `time_pct` is the median of
100 × (arm time / paired reference time − 1). `delta_B` and `delta_allocs`
are median paired differences. `faster` counts pairs with lower time.
`ref_first_pct` and `ref_last_pct` split the median time change by
process order. For short queries we flag a consistent time direction when
the paired middle half is entirely on one side of zero and the medians
for both orders point the same way. This is a descriptive check on order
sensitivity. It sets no new regression threshold. A single screening
pair gives no estimate of repeatability. Source bytes count UTF-8 bytes
of the full query. Each ordinary control is one complete query.

First screen each `supplied`, `primary` and `limits` cell once. Finish the
repetitions and additional contrasts in separate runs. Use one timed
process at a time. The native runner waits for at least
84% idle CPU, AC power and 18 GiB free plus inactive memory before each
benchmark (0.35 s below n=1,000, 1 s otherwise). If a successful
process lasts at least 250 ms and idle CPU falls below
70% over the process, or power changes, archive the interrupted comparison
and rerun both sides in the original order. Keep resource stops as censored.
The runner checks resident size about every 80 ms and stops a process at 180 seconds,
16 GiB RSS or less than 6 GiB available with the process above 1 GiB.
The Go memory limit is soft. `max_rss_sample_MiB` is the largest observed
sample, a lower bound that can be absent for short processes.
`min_idle_before` and `mid_idle_during` are idle fractions. The latter
includes benchmark load. Preserve all observations and leave incomplete
comparisons without a speedup estimate. The supplied conditional-declaration workload itself exceeds 64 KiB.
There is no separate 64 KiB stress series.

For Linux, cross-build `./test/integration/compiler` with `GOOS=linux`,
`GOARCH=arm64` and `CGO_ENABLED=0`. Mount that binary read-only in an
isolated Linux/arm64 container, without a network or writable root. Use
two CPUs, a 6 GiB memory and swap-total cap and `GOMEMLIMIT=4GiB`. Pass
the same test arguments. Keep Linux measurements separate from native
results. A container memory cap does not measure peak RSS.

### Confirm small penalties

[Confirmation runs](confirmation.csv) use a fresh set of processes. Select
every comparison with `n ≤ 256`, at least three samples per arm, no resource
stop and positive `pct_p25`, `ref_first_pct` and `ref_last_pct` in
[measurements.csv](measurements.csv). This includes ordinary queries,
the bounded probes and the main and removal comparisons. In addition,
repeat all seven **warm ordinary** controls in `primary`, `cost-*`,
`merged` and `now-*` regardless of direction. This second selection
covers the individual changes, the complete branch, the landed work
and the initial experiments on main. The `selection` column records
`slowdown`, `ordinary` or `both`. Overlapping rows run just once.

For each selected row keep the platform, binaries, query, level, regime,
operation count and host rules unchanged. Run **36 triples**. Use one
process for the reference R, another invocation of the identical binary
S, and one for the compared arm T. Cycle through RTS, RST, TRS, TSR,
SRT and STR six times. Visit all selected rows in CSV order once per
round. Repeat a disturbed triple in full. Keep a resource stop as censored.

The `ref`, `same` and `test` medians refer to R, S and T. The `test`,
`repeat` and `control` comparisons measure T against R, T against S and
S against R respectively. Columns show the median paired percent time
change, quartiles, medians when the respective reference came earlier
or later, count of slower comparisons and median paired allocation
differences. `repeated` means the slowdown met the original directional
check against **both** references, with no consistent direction on the
identical-binary comparison. A control with a consistent direction leaves
the attribution unresolved. This is a follow-up to a screen across many
cells. It supplies no confidence bound or guarantee of zero overhead.

### Check peak memory on wide branches

For [peaks.csv](peaks.csv) the tree-building loop gives `Bhelper` the patches
for `B` and `allHelper` those for `candidate`. It then replaces just
`pkg/compiler/internal/optimization/{interference,pass_register_coalescing}.go`
in each index and worktree with those files from `$now`. Inspect the two
diffs. They replace the graph-selection closure with a named function
taking the current CFG, liveness and register count.

Run `LiveAcrossBranches` at 500, Full, for eight rounds in each regime.
In every round run cold first, then warm. In each regime use these pairs
in order, reversing the two arms within each pair on even rounds.

| Comparison | Reference | Test |
| --- | --- | --- |
| `isolated` | base | B |
| `helper` | B | Bhelper |
| `all` | candidate | allHelper |
| `landed` | parent | current |

Use the same gates, stop rules and invocation as the primary series.
Read `ru_maxrss` from `wait4` for each individual child on Darwin, in
bytes. It covers the whole process, including startup and the warm-up,
and differs from cumulative allocation per operation. Sample RSS every
20 ms for the protective stop in these runs. `peak_B` and `peak_pct`
are paired changes in maximum RSS. `higher` counts increases and both
order splits are percentages for peak RSS. `time_pct` still measures
time per compile.

## Validate behavior

Run the [same-node test](../../../../../pkg/compiler/internal/concat_binding_test.go)
in both disposable trees. Use the [snapshot fixture](../../../../../test/integration/compiler/compiler_snapshot_test.go)
with the same [generator](../../../../../test/integration/compiler/compiler_snapshot_generator_test.go)
on each arm. Run the base twice with label names retained **before**
considering display-name normalization.

```bash
for arm in base candidate current; do
  (cd "$work/$arm"
   go test -race -count=1 -run '^(TestConcatInferenceFollowsBinding|TestCompilerSnapshotsConcurrent)$' \
     ./pkg/compiler/internal ./test/integration/compiler)
  FERRET_COMPILER_SCALING_SIZES=4000 "$work/$arm.compiler" \
    -test.run='^TestCompilerScalingWorkloadSemantics$/^VariadicCall$/^n=4000$' -test.v
done

snapshot() {
  FERRET_COMPILER_SNAPSHOT_COUNT=1200 FERRET_COMPILER_SNAPSHOT_SEED=20261228 \
  FERRET_COMPILER_SNAPSHOT_LABELS=names FERRET_COMPILER_SNAPSHOT_PROGRAMS=1 \
  FERRET_COMPILER_SNAPSHOT_OUT="$work/$2.jsonl" \
    "$work/$1.compiler" -test.run='^TestCompilerSnapshots$' -test.v -test.timeout=30m
}
```

After adding the cases below, rebuild `$work/$arm.compiler`. Run
`snapshot base first`, `snapshot base second`, `snapshot candidate fork`
and `snapshot current main` separately. With `set -e`, use
`status=0` and `snapshot base first || status=$?` for each historical
run, resetting the status each time. Expect test exit 1 for the 36
historical cross-level differences and exit 0 for main. Inspect every
failure and require a complete file. Compare each
source and mode **between revisions** as well as against None within a
revision. The direct fixture without the extra cases covers 3,303 IDs.

For the extra 1,536 cases, add these lines after `generatedSnapshotCases`
in `TestCompilerSnapshots` in **each disposable tree** and rebuild the
compiler test binary. These are adjacent valid and damaged cases. The
generator can also produce a syntactically valid mutation. Count the actual
outcomes. Compare by ID and mode because the order of the scaling and
evaluation-order groups does not affect matching.

```go
for i := range 128 {
    n := i + 1
    for j, text := range []string{
        fmt.Sprintf("VAR x='s' RETURN [(FOR i IN [1] x = %d RETURN 1)[0] * (x+1) + 0, x]", n),
        fmt.Sprintf("LET x=%d FUNC outer(y) { FUNC inner(z) => T(1,x+y+z) RETURN inner(2) } RETURN [outer(3),x+'é']", n),
        fmt.Sprintf("LET a=%d RETURN (FOR x IN [1,2,3] LET a='s' COLLECT k=x %% 2 RETURN [k,a+1])", n),
        fmt.Sprintf("RETURN ARGS(T(1,%d),T(2, %d),T(3, %d))", n, n*5, n*7),
        fmt.Sprintf("LET v = (T(1,%d) + FAIL(2)) ON ERROR RETURN T(3,9) RETURN [v, T(4,FALSE) AND T(5,TRUE)]", n),
        fmt.Sprintf("VAR s=%d FOR x IN [1,2,3] { s += T(x,x) } RETURN s", n),
    } {
        id := fmt.Sprintf("extra/%d/%d", j, i)
        cases = append(cases, snapshotCase{id: id, query: text, execute: true, mustRun: true},
            snapshotCase{id: "damage/" + id, query: text + " +"})
    }
}
```

The following check uses Python 3. Compare the two raw base files first
by replacing `fork.jsonl` with `second.jsonl` on the first line.
If display names vary, verify every affected program with only the name
removed. An unchanged pair is possible. Repeat the small reproducer in
[the label audit](validation.md#what-the-programs-did) if necessary.
The empty query has an omitted
`source` field. Program hashes include display names, so verify each hash
before looking at the underlying text. Preserve every instruction and
**every label PC**.

```bash
python3 - "$work/first.jsonl" "$work/fork.jsonl" <<'PY'
import hashlib, itertools, json, re, sys
def read(path):
    for line in open(path):
        r = json.loads(line)
        for key in ['source', 'program']:
            if key == 'source' or key in r:
                assert hashlib.sha256(r.get(key, '').encode()).hexdigest() == r.pop(key + 'Sha256')
        yield r
seen = set()
names = 0
for a, b in itertools.zip_longest(read(sys.argv[1]), read(sys.argv[2])):
    assert a and b
    key = a['id'], a['mode']
    assert key not in seen
    seen.add(key)
    if a != b:
        for row in (a, b):
            row['program'] = re.sub(r'(?m)^label (\d+) ".*"$', r'label \1', row['program'])
        assert a == b, key
        names += 1
assert len(seen) == 19356
print(len(seen), names)
PY
```

To challenge the comparison, in a fresh copy of the candidate fixture
reverse the arguments recorded by `ARGS` and, separately, return
`len(args)+1` from `F`. Require both the comparison and the corresponding
execution assertion to fail. For the historical discrepancies, repeat
only the affected IDs with `pass_peephole.go` from
[the two jump-target checks](https://github.com/MontFerret/ferret/commit/a321eb9f1fbc48420496a046d6c27827b2fa0125)
as the sole production-file substitution in each disposable checkout.
Require equality with that revision's original None result and call trace.

## Probe the compiler

Use disposable copies for the following checks. Keep the timed binaries
pristine. The production edits below describe experiments only.

* **A**. Run `TestConcatInferenceFollowsBinding` after removing just
  the revision test, then after removing just the table identity test
  from `inferConcatAtomType`. Preserve the original passing control.
  Run `TestConcatTypeAfterSubqueryAssignment` on the candidate and
  `TestCompilerEvaluationOrder` across arms. For a debugger check, compile
  `VAR running=1 FUNC get() => running+1 running=2 RETURN get()` and the
  variant `FUNC get() { running += 1 RETURN running }` with debug enabled
  before each requested optimization level. Check for a result of 3,
  effective None, bounded PCs, spans and registers, and outer and inner
  bindings. Only the writer needs shared cells.
* **B**. After each choice of interference graph (including the rebuild),
  recompute liveness and construct both graphs. Walk instructions directly
  for distinct register pairs from `OpMove` and `OpMoveTracked`. Compare
  both edge directions and the entire `findCoalesceCandidates` map.
  Require the actual graph to equal the restricted one on linear CFGs
  and the full one elsewhere.
* **C**. At each index construction collect the registers in uses, defs
  and live-out plus zero. Start a reference set at live-out. Walk backward,
  compare every `live(i,r)` **before** removing defs and inserting uses.
  At every `lowest` scan from 1, skipping pinned and in-use registers.
  Run the original `applyLinearRenumbering` on copied instructions and UDF
  entries with the same pins. Compare the modified flag, instructions,
  function entries and register count. Separately pin 1 and 2, claim 9,
  release 9 and ask for the lowest free register.
* **D**. Use seven independently mutable tables and seven plain maps.
  For each maximum below, restart Go `math/rand.NewSource(1089)`. For
  1,800 steps draw three indices `i,j,k`, a register up to the maximum,
  a value and an operation with `Intn`, in that order. Draw from the
  listed sets uniformly. Operations 0–2 write to `i`, 3 deletes from `i`,
  4 clones `i` into `k`, 5 intersects `i,j` into `k` and 6 joins released
  copies of `i,j,k` as predecessors into `k`. Include identical indices.
  Compare presence, concrete values including float bits, root size and
  non-reflexive count across all seven tables, equality with `j` and
  absence at −1 after each step. Intersect by value equality, including
  the first predecessor compared with itself.

  Registers are `0,1,7,14,15,16,17,31,32,127,254,255,256,257,4095,4096,65535,65536,1<<24,1<<30,MaxInt`.
  Values in order are Int 0 and 1, Float 1, NaN, negative zero, Duration 5,
  None, String "1", true and false. In a separate synthetic CFG set a
  32-sweep stop inside the pass. Load a Float constant into register `r`
  and return it. Repeat with `Incr(r+1)` and a conditional back edge to
  the increment testing `r+2` between load and return. Compare 3.5 and NaN
  at 1, 15, 16, 255, 256, 4095, 4096, 65535 and 65536.

  Probe the write precondition with maxima of 15, 255, 4095 and
  65535. Write 7 at zero and 42 one past the maximum. Read both
  slots, then repeat in a fresh table sized to include both registers.

  For a separate FQL check, compile and execute `RETURN` with each of
  `NaN`, `1e400`, `0.0 / 0.0`, `0.0 % 0.0`, `1e300 * 1e300`, `'NaN'`
  and `7.0 / 2.0`. The first two should fail compilation (undefined
  variable and out-of-range literal), the next three should fail at
  execution, and the controls should return the string `"NaN"` and
  the number 3.5. In every mode check the effective level and validate
  each compiled program and the finiteness of every Float constant. We
  ran all 28 checks on each historical arm, current, mainD and mainLive.
  The [lexer](../../../../../pkg/parser/antlr/FqlLexer.g4) requires decimal
  digits and [native arithmetic](../../../../../pkg/runtime/number_arithmetic.go)
  checks non-finite results.

For adverse controls omit `OpMoveTracked` in `movePairs`, change the next
mention search from `>` to `>=` in `liveAfterIndex.live`, or keep the
clone's old owner in `constTable.clone`. Test each corruption separately.
Use the 82-input subset described below for B and C and the seven-table
model for D.

### Alternatives on the main pin

Make two additional temporary clones using the procedure above. For
`mainCut` start from `mainA` and bypass both cache lookup and insertion
in `inferConcatAtomType` when both endpoint tokens exist and the stop
token index minus the start token index is below 32. Call
`inferConcatOperatorType` directly in that case, keeping the candidate's
symbol changes. For `mainLive` start from `current`. In
`ConstantPropagationPass.Run` compute `computeLiveness(ctx.CFG)` once
before `buildConstIndex` only when `len(ctx.CFG.Blocks) > 64`. When
that map exists, delete entries of `state` absent from the block's
`LiveOut` immediately before the `statesEqual(out[block.ID], state)`
test. Apply `gofmt` and stage the edited file in each clone for the
tree check. Use the same fixtures and flags as above. Both thresholds
are experimental choices.

To reproduce the tree hashes, in `mainCut` use `start` and `stop` in the
new conditional just before `symbols`. In `mainLive` use `live` and `r` as
the map and register names. The liveness declaration and guard are
contiguous with `constIndex`. Leave a blank line after each early
return or removal guard.

### Check cache lifetime

Use two fresh copies of `mainA`. Drop the `symbols` field of
`concatTypeFact`, its initializer and the per-entry identity comparison.
Keep the `revision` and `typ` fields and the revision check.

* In `mainScope` restore `type_facts.go` from `current`. Immediately
  before `concatTypeFact` in the same type group define `concatTypeCache`
  as `map[fql.IExpressionAtomContext]concatTypeFact`. Separate the types
  by a blank line. Add `concat concatTypeCache` before `FunctionID` in
  `FunctionContext`. Set `function.concat = nil` immediately after
  `function := *c` in `fork`. Replace `facts.concat` with
  `ctx.Function.concat` and allocate with `make(concatTypeCache)`.
* In `mainOne` keep the map on `TypeFacts` and add
  `active *core.SymbolTable` immediately after `session`. In the first
  `if facts != nil` block before lookup, if `facts.active != symbols`,
  assign `facts.active = symbols` then `facts.concat = nil`. Leave a
  blank line before lookup.

Format and stage as above. Compare with [trees.csv](trees.csv) before
adding fixtures. Run the same corpus and execution checks. Repeat the A
tests above and `TestCompilerSnapshotsConcurrent` under `-race` on both
Go versions. In separate builds remove just the assignment to nil or just
the revision check. Expect both lengths of the binding test to fail.

For [fork-lifetime.csv](fork-lifetime.csv), generate `names` lines
`LET x%d = 1\n` with indices starting at zero. Append
`RETURN MATCH 0 { 0 => 0, ` then `omitted` copies of `%d => x0%s, `
with indices starting at one. Both fragments end in one space.
Substitute ` + 1` repeated `additions_per_arm` times for `%s`.
Finish with `_ => 0 }` without a newline. Check the byte count against
the table. Add these workload names and sizes to the
scaling fixture, expecting `0` and no calls. Compare the full snapshots
for all four modes, with and without the following probe.

In each separate single-threaded build record a `weak.Make` pointer
to the new symbol table on every `FunctionContext.fork`. Immediately
after `v.Frontend.UDFs.CompileAll()` run `runtime.GC()` twice. Count
unique weak pointers, non-nil `Value()` results and the sum of
`len(st.VisibleVariables())` on those tables, then call
`runtime.KeepAlive(v.Frontend)`. Clear the probe after each compilation.
For the `hold` control on main, also hold strong pointers through the
count. Verify all modes give the same counts before combining them.

For [cache.csv](cache.csv), remove probe instrumentation and use the
same native Full and [peak memory](#check-peak-memory-on-wide-branches)
protocols. In each round visit the distinct shape, size and regime
combinations in file order. Use the eight balanced orders described
below on `current, mainA, mainScope, mainOne`. The `current_` and `A_`
prefixes denote paired differences against the corresponding reference.
Order splits refer to compile time. For [the separate confirmation](cache-confirmation.csv)
repeat the [triple protocol](#confirm-small-penalties) on all warm
ordinary contrasts with `current`. Also check directional slowdowns at
`n ≤ 256` for any of the three caches against `current` and for either
repair against `mainA`. Visit rows in file order, checking `current`
before `mainA`. Keep these runs separate from the original confirmation.

For [cache-gc.csv](cache-gc.csv), repeat warm Full on the same four
arms at `OmittedAdd` 256 and 512 and `OmittedRead` 256, in that order.
Run each group of four at `GOGC=100` and then `GOGC=off`, reversing
the settings on even rounds. Preserve the 12 GiB memory target and
process limits. Use the same eight balanced orders and peak measurements.
Here the reference is `mainA`. In **separate** runs enable
`GODEBUG=gctrace=1` and use the four rotations without reversals.
Count collection lines on stderr over the entire process, separating
those marked `(forced)`. Record minimum, median and maximum counts across
the four processes. Discard their timings. This is a bounded sensitivity
check. All primary results use ordinary collection.

### Test the cost of discarding constants

[Retention results](retention.csv) are a separate follow-up on main.
For `mainLast` start with `current`, using the
`mainLive` placement, threshold and names except `last` in place of
`live`. Call `forwardLastUse(ctx.CFG)`. Delete a register from `state`
only if `last != nil` and `last[r] <= block.End`. Append
`func forwardLastUse(cfg *ControlFlowGraph) map[int]int` to the same
file. Start with an empty `last` map and walk `cfg.Blocks`. For each
`block`, first walk its successors. Return nil on any
`succ != cfg.Exit && succ.Start <= block.End`. Otherwise walk the
instructions `inst`, take `uses, _ := instructionUseDef(inst)`
and assign `last[r] = max(last[r], block.End)` for each use `r`.
Return `last`. Keep a blank line between the two inner loops and
before the last return. Format and stage as above.

Use the ordinary fixtures unchanged. In each disposable scaling fixture
add two shapes. `LiveConstants` substitutes `= 1` for every `= @p`
in `compilerScalingLiveAcrossBranches(n)`. Expect the result `1`.
`LoopAnd` replaces the `AndChain` prefix with
`LET a = 1 RETURN FOR i IN [1,2] RETURN `, retaining the trailing space and
the original repeated predicate. Expect `[true,true]`. Both have zero
host calls. Use the shape/size pairs from the CSV. Run the 17 scaling
selections through the semantic checks and full program comparison in
all four modes. Also compile `mainLast` separately with assertions that
no register removed is in the same CFG's backward `LiveOut` and count
the forward and fallback paths.

For timing, keep the original warm Full settings. Use eight rounds,
indexing the arms `current, mainD, mainLive, mainLast` from zero.
Start with `0,1,3,2`. Run this order and its reverse, then add one to
each index modulo four and repeat until each arm has occupied every
position twice. Rerun a disturbed group of four. `current_` and `D_`
prefix paired statistics against `current` and `mainD` respectively.

### Profiles and stage attribution

[profiles.csv](profiles.csv) gives the sample totals and operation counts.
Start a new process for each arm, shape and metric family. Use one untimed
compile, run GC, start `runtime/pprof.StartCPUProfile`, compile `ops`
times, then stop the profile. For allocations use a separate process with
`-test.memprofilerate=16384`, force two GCs and write
`pprof.Lookup("allocs")` before and after the loop. Use the same compiler
and source each time. Keep successful, expected-error and setup paths
separate. For example, with the three files named by their suffixes,
inspect cumulative attribution with

```bash
go tool pprof -top -cum "$prefix.cpu"
go tool pprof -top -cum -alloc_space -base "$prefix.before" "$prefix.after"
go tool pprof -top -cum -alloc_objects -base "$prefix.before" "$prefix.after"
```

The [Linux CPU profiles](linux-cpu.csv) repeat this on the same
Linux cohort as the benchmarks. Use the separate operation counts in
that CSV with `GOMAXPROCS=1`. Stream each profile from an in-memory
buffer after stopping the profiler. There is no writable host mount.
This is a separate check on attribution since macOS put a large share
of sampled time in runtime polling and memory management.

The cumulative rows can overlap. For the CSV, read `go tool pprof -raw`
with the same base subtraction, resolve each sample's locations including
inline frames, and take the **first row below** with a substring match
anywhere on that stack. Each sample contributes once. The totals use CPU
nanoseconds or the allocation profile's first two columns (objects,
bytes). `sample_total` excludes the profiler itself. Divide a group by
that total for its share and by `ops` for its estimated cost per compile.
Some allocations have truncated or runtime-only stacks and samples can
be sparse. Use timing benchmarks for absolute allocation totals.

| Column | Stack substrings |
| --- | --- |
| `excluded_pprof` | `runtime/pprof.`, `compress/flate.` |
| `concat` | `inferConcatAtomType`, `inferConcatOperatorType`, `inferConcatExpressionType`, `isConcatCompatibleAdditive`, `collectConcatAtomParts`, `appendConcatAtomPart` |
| `graph` | `buildInterferenceGraph`, `buildMoveInterference`, `movePairs` |
| `fold_moves` | `foldMovesIntoDefs` |
| `renumber` | `applyLinearRenumbering`, `computeLinearLiveAfter`, `computeRegisterRenumbering`, `computeLiveIntervals`, `applyRenumbering` |
| `coalesce_other` | `(*RegisterCoalescingPass).Run`, `registerPool`, `newLiveAfterIndex` |
| `constant` | `(*ConstantPropagationPass).Run`, `optimization.meetPreds`, `optimization.copyState`, `optimization.statesEqual`, `optimization.applyConst`, `optimization.(*constTable)`, `optimization.meetConst`, `optimization.equalConst`, `optimization.maxDefinedRegister` |
| `liveness` | `computeLiveness`, `(*LivenessAnalysisPass).Run` |
| `tail` | `(*TailCallEliminationPass).Run` |
| `peephole` | `(*PeepholePass).Run` |
| `cfg` | `optimization.(*Builder).Build` |
| `lex` | `(*BaseLexer).NextToken`, `(*FqlLexer).NextToken`, `LexerATNSimulator`, `commonTokenFactory`, `(*CommonTokenFactory).Create`, `(*CommonTokenStream).fetch`, `(*BaseLexer).Emit`, `antlr/v4.NewInputStream` |
| `predict` | `(*ParserATNSimulator)`, `(*ATNConfigSet)`, `(*PredictionContextCache)` |
| `tree` | `(*BaseParserRuleContext).Add`, `(*BaseParserRuleContext).add`, `antlr/v4.NewTerminalNode`, `antlr/v4.NewBaseParserRuleContext`, `antlr/v4.InitBaseParserRuleContext`, `(*BaseParser).addContextToParseTree` |
| `parse_other` | `/parser/fql.(*FqlParser).`, `/parser.(*Parser).Program`, `/parser/diagnostics.`, `antlr/v4.(*BaseParser).` |
| `semantic` | `(*CaptureAnalyzer)`, `(*UDFCatalogBuilder)`, `(*NameCollisionValidator)`, `(*ForwardBinding`, `(*Visitor).VisitHead` |
| `lower_other` | `(*StatementCompiler)`, `(*UDFCompiler)`, `(*ExprCompiler)`, `(*Visitor).VisitProgram` |
| `gc` | `runtime.gcBgMarkWorker`, `runtime.gcDrain`, `runtime.gcMarkDone`, `runtime.scanobject`, `runtime.sweepone` |
| `runtime_os` | `runtime.kevent`, `runtime.madvise`, `runtime.netpoll`, `runtime.epollwait`, `runtime.epollWait` |
| `residual` | All other stacks |

[Ordinary allocation sites](ordinary-sites.csv) use the same allocation
procedure with `-test.memprofilerate=1` on the ordinary fixture sources.
This requests every allocated block at high overhead. The object counts
can differ from the benchmark totals, for example when small objects
share blocks. Use these for site attribution. Columns are already
divided by `ops`. Keep these processes separate from timing.

For [stages.csv](stages.csv), run one instrumented process per tree,
shape, size and tree-building option. Report one first compile and the
median of three further iterations. The times are nanoseconds. Use
`time.Now` and `time.Since` around these calls.

| Column | Boundary |
| --- | --- |
| `lex`, `parse` | After attaching the normal listener and token tracker, prefill `commonTokens.Fill()`, then time `Program()` separately. |
| `predict`, `predictions` | Sum and count calls to `AdaptivePredict` in generated parser code. Included in parse. |
| `tree=off` | For valid inputs only, disable `BuildParseTrees` and stop at EOF with no errors. Compare parser times with the tree on. Contexts and recognizer work remain. |
| `frontend`, `lower` | In `VisitProgram` separate heads, UDF catalogue, forward bindings, collision and capture analysis from statement and UDF compilation, including semantic checks during lowering. |
| `infer_calls` | Count entries to `inferConcatAtomType`, including cache hits. |
| `cfg`, `blocks` | Pipeline CFG builds and first block count. |
| Named passes, `sweeps` | Time each `pass.Run` and count fixed-point iterations in constant propagation. |
| `fold`, `graph`, `renumber` | Inside register coalescing time move folding, both graph constructions and renumbering separately. |

Several columns are nested. `elapsed` also includes work outside these
boundaries. Instrumentation changes absolute time. Prefilling changes
when lexing occurs, the tree experiment changes what the parser retains,
and small differences can change sign. Never add nested timers or treat
`Analyze` as a parser-only measurement.

## Interpreting the checks

* [Focused suite results](checks.csv) count package exits and named Go
  test events, including subtests. Each of eight uncached runs passed
  13 packages. All had the same 21 named skips. They were
  `TestObjectSnapshotOversizedHint` (one 32-bit case),
  `TestForWhileDistinct` (6), `TestForWhileNested` (4),
  `TestLiteralsSyntaxErrors` (5), `TestSyntaxErrors` (1) and
  `TestArrayComparisonOperator` (4 deferred cases). The 16 loop and
  syntax skips were already marked in the fixtures.
* The contributor's five tests passed on the combined tree. They cover
  `TestConcatTypeAfterSubqueryAssignment`, `TestMoveInterferenceMatchesFullGraph`,
  `TestLiveAfterIndexAgainstLiveSets`, `TestRegisterPoolHandsOutTheLowestFreeRegister`
  and `TestConstTableAgainstMapModel` in `./test/integration/vm` and
  `./pkg/compiler/internal/optimization`. `make verify-full` passed on
  that same tree without any overlays. It had no failures requiring
  a second full run on the baseline. Assertions from later main,
  including the known wrong-result tests, are a separate check.
* In [differential.csv](differential.csv), `changed` counts raw record
  differences, `label_only` is its display-only subset, `code` counts
  other program changes and `behavior` counts any other field differences.
  `cross_level` compares each mode with None on the target arm, ignoring
  bytecode, debug data and level. An execution reporting an error contributes
  to `failures` even when required by the test. `oracle` is the combined
  candidate with the B/C assertions above. `base-fix` and `candidate-fix`
  cover just the 18 inherited cases on the two corrected trees.
  `candidate-diff` is the matching 82-input subset for the intentionally
  wrong `control-order` and `control-result` arms. It contains the 41 order
  cases and variants, the last 24 extra and damaged cases and 17 scaling
  controls.
* For a base-only audit of the permitted names, collect a sorted list at
  each PC in `Emitter.Labels`. In `remapLabels` concatenate and sort lists
  that land on a shared instruction. Keep every other field fixed and
  check that each name observed on both historical arms belongs to
  the corresponding baseline list. Repeat on the parent of #1259 for
  current and its variants. Both lists covered 227,329 entries per
  arm. These diagnostic builds stayed outside all measurements.
* The [same-node fixture](../../../../../pkg/compiler/internal/concat_binding_test.go)
  runs in regular Go tests. The [ordinary controls](../../../../../test/benchmarks/bench_compiler_ordinary_test.go)
  require `-tags=compilercontrols`. To check inventory isolation, compare
  `go list -f '{{.TestGoFiles}} {{.XTestGoFiles}}' ./test/benchmarks`
  on the report and its parent, then repeat with the tag.

## Select a matched set from the CSV

This prints the exact native commands for one selection in run order.
We matched all 574 native selections against all 7,199 process arguments
in the original run, allowing for the binary locations.
Change the five selector fields to replay a different row. Use the
serial scheduling and host limits above. `-test.timeout` alone does
not enforce the outer wall-time and memory limits.

```bash
python3 - "$src/docs/maintainers/engineering/comp-1/independent/measurements.csv" \
    "$work" isolate-A ArithmeticChain 4000 Warm Full <<'PY'
import csv, pathlib, shlex, sys
path, work, series, shape, n, regime, level = sys.argv[1:]
fields = ('series', 'shape', 'n', 'regime', 'level')
rows = [r for r in csv.DictReader(open(path))
        if r['platform'] == 'mac' and [r[k] for k in fields] == sys.argv[3:]]
assert len(rows) >= 2
by_arm = {r['arm']: r for r in rows}
arms = [r['arm'] for r in rows if not r['vs']] + [r['arm'] for r in rows if r['vs']]
if series == 'wide':
    arms = ['current', 'mainD', 'mainLive']
counts = {int(r['samples']) + int(r['censored']) for r in rows}
assert len(counts) == 1
if series == 'supplied':
    binary, name = 'benchmarks', f'BenchmarkCompilerScaling/{shape}/n={n}'
elif n == '1' and series != 'trivial-levels':
    binary, name = 'benchmarks', f'BenchmarkCompilerOrdinary/{shape}/{regime}'
else:
    binary, name = 'compiler', f'BenchmarkCompilerScaling{regime}/{shape}/n={n}/{level}'
selector = '/'.join('^' + part + '$' for part in name.split('/'))
for i in range(counts.pop()):
    for arm in (arms if i % 2 == 0 else arms[::-1]):
        exe = pathlib.Path(work) / (arm + '.' + binary)
        print(shlex.join([str(exe), '-test.run=^$', '-test.bench=' + selector,
                          '-test.count=1', '-test.cpu=1', '-test.benchmem',
                          '-test.benchtime=' + by_arm[arm]['ops'] + 'x',
                          '-test.timeout=4m']))
PY
```
