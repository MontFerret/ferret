# Replaying COMP.4

Use two clean checkouts of this repository. Keep output outside both.
The reference is the merge of #1263. The candidate is the revision under
review. The [compiler fixtures](../../../../test/integration/compiler),
[ordinary controls](../../../../test/benchmarks/bench_compiler_ordinary_test.go)
and [monitored family](../../../../test/benchmarks/bench_compiler_scaling_test.go)
must match.

```bash
set -euo pipefail
work=$(mktemp -d)
before=b9777458a3820eaa859772c873de59002ddb2ce8
after=$(git rev-parse HEAD)
git diff --exit-code "$before" "$after" -- test/integration/compiler test/benchmarks test/internal/compilerscaling
git worktree add --detach "$work/base" "$before"
git worktree add --detach "$work/candidate" "$after"
export GOWORK=off CGO_ENABLED=1 GOFLAGS='-p=3 -mod=readonly'
export GOTOOLCHAIN=go1.26.9 GOMAXPROCS=3 GOGC=100 GOMEMLIMIT=4GiB
unset FERRET_COMPILER_SNAPSHOT_{SEED,COUNT,OUT,PROGRAMS,QUERIES,LABELS,JOINS}
unset FERRET_COMPILER_SCALING_SIZES
```

## Check the measured code

For the original timing layout use production revision
`9d25d77a27b174417a90861943e77887b99d245b`. For behavior checks use the
current candidate, including the added unit tests. To compare the two
layouts, run the following from the repository root.

```bash
git worktree add --detach "$work/measured" 9d25d77a27b174417a90861943e77887b99d245b
pkg=github.com/MontFerret/ferret/v2/pkg/compiler/internal/optimization
for target in linux/amd64 linux/386 darwin/arm64; do
  for v in go1.26.9 go1.27.5; do
    for arm in measured candidate; do
      GOOS="${target%/*}" GOARCH="${target#*/}" GOTOOLCHAIN="$v" CGO_ENABLED=0 \
        go build -C "$work/$arm" -gcflags="$pkg=-S" ./pkg/compiler/internal/optimization \
        2> "$work/$arm-${target%/*}-${target#*/}-$v.asm"
    done
  done
done
```

Compare the `STEXT` sections by symbol within each target and Go version.
Exclude zero-size symbols and strip source positions from instruction
lines. Require identical sets of nonempty symbols, instructions, byte
dumps and relocations. This checks generated code before linking.
The recorded timing and profile runs used the original layout.

## Check behavior

From that shell, use the current default cases for **both** compilers.
The [snapshot harness](../../../../test/integration/compiler/compiler_snapshot_test.go)
keeps label destinations, omits display-only label names and records
floating-point bits. An empty source may omit the source field.

```bash
for arm in base candidate; do
  (
    cd "$work/$arm"
    test -z "$(git status --porcelain)"
    for mode in compact programs; do
      if [[ "$mode" == programs ]]; then export FERRET_COMPILER_SNAPSHOT_PROGRAMS=1; fi
      out="$work/$arm.$mode.jsonl"
      echo "$out"
      FERRET_COMPILER_SNAPSHOT_SEED=1089 FERRET_COMPILER_SNAPSHOT_COUNT=2000 \
        FERRET_COMPILER_SNAPSHOT_OUT="$out" go test -count=1 -timeout=60m \
        -run '^TestCompilerSnapshots$' ./test/integration/compiler
      python3 - "$out" <<'PY'
import json, sys
keys = [(r['id'], r['mode']) for r in map(json.loads, open(sys.argv[1]))]
assert len(keys) == len(set(keys)) == 19612
assert len(set(i for i,m in keys)) == 4903
assert set(m for i,m in keys) == {'none', 'basic', 'full', 'debug'}
PY
    done
  )
done
for mode in compact programs; do
  cmp "$work/base.$mode.jsonl" "$work/candidate.$mode.jsonl"
done
```

Run the [focused checks](../../../../pkg/compiler/internal/optimization/const_dataflow_test.go)
and the affected packages. Count mode leaves in the JSON output. Require
31 evaluation-order cases in all four modes and no skipped parent or leaf.
The #1255 cases are `TestPeephole_AddConstRewriteCases`,
`TestPeephole_DoesNotRewriteComparisonWhenJumpIsTargeted` and
`TestPeepholeKeepsAdditionOperandAcrossBranches`. Check
`TestCompilerSnapshotsConcurrent` and both `TestCompilerCompileConcurrent`
tests under the race detector.

```bash
cd "$work/candidate"
go test -count=1 -run '^(TestConstTable|TestConstantPropagation)' ./pkg/compiler/internal/optimization
focus=(./pkg/compiler/... ./pkg/vm/... ./test/integration/compiler
       ./test/integration/optimization ./test/integration/vm)
for v in go1.26.9 go1.27.5; do
  export GOTOOLCHAIN="$v"
  for arm in base candidate; do
    (
      cd "$work/$arm"
      go test -count=1 -timeout=20m -json -race=false "${focus[@]}" > "$work/$arm.$v.normal.jsonl"
      go test -count=1 -timeout=20m -json -race "${focus[@]}" > "$work/$arm.$v.race.jsonl"
    )
  done
  go vet ./pkg/compiler/internal/optimization
  GOMAXPROCS=4 GOMEMLIMIT=5GiB make compile-32bit
done
export GOTOOLCHAIN=go1.26.9 GOMAXPROCS=4 GOMEMLIMIT=5GiB
make fmt
git diff --exit-code
make verify-full
git diff --check "$before" "$after"
```

Use the [Makefile](../../../../Makefile) tool versions and the
[verification prerequisites](../verification.md). The full target includes
lint. The cross-compile target uses `-exec=true`. Verify actual
execution in the two hosted Linux/386 jobs at the
[run step](../../../../.github/workflows/build.yml) for `make test-32bit`.

### Independent controls

Use the [seven-map model, numeric cases and bounded CFGs](../comp-1/independent/replay.md#probe-the-compiler)
for D. Call `a.meet(&b)` and `a.equal(&b)` for the table operations.
Use `clone` when publishing each predecessor to the output map, even
if indices coincide. Use `maps.Equal` for the map model's equality
and Go value equality for the model's intersections. For storage
check presence, concrete type and `math.Float64bits` independently
of equality. Count each non-reflexive entry and compare with
`root.odd`. Give both disposable passes the same 32-sweep limit,
applied before starting sweep 33.

Start from a clean worktree for each of these test-only edits to
[the table](../../../../pkg/compiler/internal/optimization/const_state.go).
Require the named test to pass unmodified and fail with the edit.

| Single edit | Test | Expected failure |
| --- | --- | --- |
| Drop the range check in `set` | `TestConstTableRadixBoundaries` | r0 becomes 42 |
| Keep the owner in `clone` | `TestConstTableCloneIsolation` | Removing r1 changes the clone |
| Compare a leaf with itself instead of its counterpart in `meet` | `TestConstTablePredecessors` | Int 1 survives a Float 1 conflict |
| Accept any shared node in `equal` | `TestConstTableSharedNaN` | NaN compares equal |
| Accept any shared node in `meet` | `TestConstTableSharedNaN` | NaN survives the join |

For a separate folding comparison, overlay the base folding functions
and map operations under private, distinct names in the candidate.
Keep an independent copy of the bytecode and constants. At each block,
compute the map intersection, copy it and compare the input and change
flag with the table. At each PC apply each folding rule to its own copy of the instruction.
Compare definitions, coverage, modified flags, instructions and all facts
including bit patterns. Compare output change flags and final instructions
and constants. Run Basic and Full on the same sources as the compact
comparison, requiring each resulting record to match its baseline.
For the large inputs, repeat with the base operand classifier and
collector also copied under private names. Compare directly against
the saved retention records, including display label names. Independently
compare both collectors to the base for each byte opcode and the Cartesian
product of `NoopOperand` (0), −1, −2, 1, 7, 15, 16, 255, 256 and 257
in the three operand positions. Keep these probes separate from timing.

## Measure

Run on an idle host with enough space for fresh binaries and large
compilations. Use the same two clean checkouts. Add the
[retention workloads](../comp-1/independent/replay.md#test-the-cost-of-discarding-constants)
only through Go test overlays. The existing `AndChain` builder already
supports 500 and 2,000 terms. From the same shell, build both binaries for
each Go line.

```bash
cd "$work"
python3 - <<'PY'
import json, pathlib, subprocess
root = pathlib.Path.cwd()
ic = pathlib.Path('test/integration/compiler')
edits = [
  ('compiler_scaling_workloads_test.go', '{name: "NestedParentheses"', '''
        {name: "LiveConstants", sizes: []int{125,250,500}, build: func(n int) string {
            return strings.ReplaceAll(compilerScalingLiveAcrossBranches(n), "= @p", "= 1")
        }},
        {name: "LoopAnd", sizes: []int{32,256,1000}, build: func(n int) string {
            return "LET a = 1 RETURN FOR i IN [1,2] RETURN " + compilerscaling.Join(n, "a == 1", " AND ")
        }},
        '''),
  ('compiler_scaling_semantics_test.go', 'case "AndChain":', '''case "LoopAnd": return compilerObserved{result:"[true,true]"}
        case "LiveConstants": return compilerObserved{result:"1"}
        ''')]
for name, marker, extra in edits:
    src = (root/'base'/ic/name).read_text()
    assert src.count(marker) == 1
    (root/name).write_text(src.replace(marker, extra.lstrip() + marker))
    subprocess.run(['gofmt', '-w', name], check=True)
for arm in ['base','candidate']:
    paths = {str(root/arm/ic/f): str(root/f) for f,_,_ in edits}
    (root/(arm+'.json')).write_text(json.dumps({'Replace': paths}))
PY
for v in go1.26.9 go1.27.5; do
  export GOTOOLCHAIN="$v"
  for arm in base candidate; do
    go test -C "$arm" -tags=compilercontrols -c -overlay="$work/$arm.json" \
      -o "$work/$arm.$v.compiler" ./test/integration/compiler
    go test -C "$arm" -tags=compilercontrols -c \
      -o "$work/$arm.$v.benchmarks" ./test/benchmarks
  done
done
export GOMEMLIMIT=12GiB GOMAXPROCS=2
for v in go1.26.9 go1.27.5; do
  for arm in base candidate; do
    FERRET_COMPILER_SCALING_SIZES=125,250,500 \
      "./$arm.$v.compiler" -test.run='^TestCompilerScalingWorkloadSemantics$/^LiveConstants$' -test.v
    FERRET_COMPILER_SCALING_SIZES=32,256,1000 \
      "./$arm.$v.compiler" -test.run='^TestCompilerScalingWorkloadSemantics$/^LoopAnd$' -test.v
  done
done
```

Check results and zero calls before timing. For the 76-record comparison,
iterate the 19 distinct Full retention shape/size pairs from
[the results](measurements.csv) through `snapshotModes`. For each, call
`takeSnapshot` with ID `retention/<shape>/<n>`, execution required,
`programs` and `labelNames` true. Check `compilerScalingWant` with
`checkCompilerObserved` and compare the JSON lines in matching order.
Keep the instrumentation in a separate test build.

### Timed processes

```bash
run_leaf() {
  "$1" -test.run='^$' -test.bench="$2" -test.count=1 -test.cpu=1 \
    -test.benchmem -test.benchtime="${3}x" -test.timeout=4m
}
for round in {1..12}; do
  arms=(base candidate)
  if ((round % 2 == 0)); then arms=(candidate base); fi
  for arm in "${arms[@]}"; do
    run_leaf "./$arm.go1.26.9.compiler" \
      '^BenchmarkCompilerScalingWarm$/^LiveConstants$/^n=500$/^Full$' 3
  done
done
```

Use one row of [measurements.csv](measurements.csv) per selection,
in file order within each round. The `go` column gives the toolchain
version. Each process must pass, match one exact name and report the
listed `ops` and `src-B` (source_B) with positive `ns/op`, `B/op`
and `allocs/op`. Cold uses exactly one timed compilation. Warm begins
with one untimed compilation of the same source.

| Series | Binary | Anchored name components |
| --- | --- | --- |
| retention, levels, long | compiler | `BenchmarkCompilerScaling<regime>/<shape>/n=<n>/<level>` |
| comp5 | benchmarks | `BenchmarkCompilerScalingWarm/<shape>/n=<n>/Full` |
| ordinary | benchmarks | `BenchmarkCompilerOrdinary/<shape>/<regime>` |

On Linux, first replace the controller process image with a small
launcher in the subprocess. Have the launcher `fork`, `exec` the selected
binary in its child and call `wait4` on that child. Convert maximum RSS
from KiB to bytes. This includes startup and warm-up. Forking directly
from a large measurement driver can make its resident memory the minimum
reported peak. Check this with a driver holding 96 MiB and three witness
processes writing one byte per page across 8, 32 and 64 MiB buffers.
The launcher must report all three peaks within 5 MiB of the requested
sizes. Compare with a direct launch from the same driver.

Use the [resource limits](README.md#reading-the-measurements) and sample
`VmRSS` about every 13 ms for the external stop. Before each process,
require 10 GiB available and at least 84% idle across the four-CPU
quota for 350 ms (one second for n ≥ 1,000). Calculate the idle fraction
as `1 − Δusage_usec / (4 × Δwall_usec)` from cgroup `cpu.stat`.
Count available memory as the lower of `MemAvailable` and cgroup
headroom plus inactive file cache. Stop waiting after 150 seconds.

Archive and repeat the whole group in the same order if the limits,
memory event counts or throttle count change, or if less than 70% of
the quota remains idle during a process lasting at least 250 ms.
A single fully busy CPU leaves 75% idle. Keep incomplete groups apart.
For [confirmation](confirmation.csv) follow the
[36 balanced triples](../comp-1/independent/replay.md#confirm-small-penalties)
with R and S separate invocations of the same base binary and T the
candidate. Include every warm ordinary query, every monitored COMP.5
size on both Go versions and any row showing a consistent slowdown at
any size. Retain the Go 1.26.9 cases flagged in earlier runs even if
they do not recur. These were cold Trivial, cold LoopAnd 256, warm
LiteralAdditionOpen 2,000 and warm SumArgumentsOpen 4,000. Include warm
LoopAnd 1,000 to check loop cost. Use Full for these selections.

### Attribution

For pass times use separate test binaries at Go 1.26.9, Full and `GOMAXPROCS=1`.
For each [stage row](stages.csv) count the CFG blocks including the
virtual exit, increment the sweep count just inside `for changed` and
time the entire constant propagation pass. Run three pairs of processes,
alternating the first arm. In each process compile once cold, then three
times warm. Retain the nine warm pass measurements per arm.

Count work separately on one compile. In the reference, add `len(in)` at
each map copy and `len(base)` at each nonempty predecessor intersection.
In the candidate, count allocations in `writable`, distinguishing copies
of existing nodes from new paths. Count successful pointer shortcuts in
node intersection and equality, and the occupied value pairs inspected.
Use before/after [allocation profiles](../comp-1/independent/replay.md#profiles-and-stage-attribution)
at 16,384 bytes per sample for one warm compile of AndChain at 4,000
and LiveConstants at 500. Profiling allocations are excluded from the
timing matrix.

For short-query allocation profiles run the prebuilt benchmarks for
Trivial, Call, Concat and Mixed separately on each toolchain. Keep the
same warm selector and use `-test.benchtime=31x -test.memprofilerate=1`
and a unique `-test.memprofile` path. Inspect both `alloc_space` and
`alloc_objects` with `go tool pprof -top -cum` filtered to stacks
through `ConstantPropagationPass.*Run`. Account for the untimed compile
when interpreting these profiles.

### Peak memory follow-up

Include LiveAcrossBranches at 500 in both regimes on both Go versions.
Also check any Full row at n ≥ 500 where paired peak RSS increases have
a positive lower quartile and positive medians in both orders. Apply
the same 36-triple procedure to peak RSS. Reuse an existing confirmation
group if the timing screen already selected the row. The
[peak table](peaks.csv) reports paired high-water changes separately
from changes in bytes allocated per operation.

For LiveAcrossBranches at 500, instrument the Full pipeline
immediately before and after each pass with `runtime.ReadMemStats` and
read the process high-water mark with `getrusage` after each pass. Compare
the total allocation counter across each call. Repeat in fresh processes
with one explicit `runtime.GC` just after constant propagation. Record
`HeapAlloc` after that collection. Use four alternating pairs for each
configuration and Go version. Compile once cold and twice warm per process
with `GOMAXPROCS=1`. Keep these instrumented runs out of the main timings.
