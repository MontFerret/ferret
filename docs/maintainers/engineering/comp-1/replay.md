# COMP.1 evidence and replay

[Decision report](README.md) · [Measurements](measurements.csv) · [Stages](stages.csv) · [Behavior checks](differential.csv)

## Provenance

The base is [`57927983`](https://github.com/MontFerret/ferret/commit/57927983c2074eeb133f5be4cee1cac598c99af2),
tree `15af27968743d053b61a7c9185745a2fd291bb44`, the head of `main` when the
measurements were taken. The proposal is the single commit
[`4e61a179`](https://github.com/DabbleLabs-UK/ferret/commit/4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e)
on `DabbleLabs-UK/ferret:perf/compiler-scaling-1089`, whose parent is the base
and whose tree is `0d101f2f6cc272701c01b935415b7af7081081c5`. Every tree below
was verified before any instrumentation was added.

The commit changes 18 files. For the component comparison they were grouped
into five patches without editing their content. Every arm is the base plus
the benchmark file plus the listed files, so the paths rebuild each arm from
the public commit. The three tables use these arm names.

| Arm | Files taken from the commit | Tree |
| --- | --- | --- |
| `baseline` | `test/benchmarks/bench_compiler_scaling_test.go` | `75d2c231fc2c677b0145013bf5e0204307a60019` |
| `A` | `pkg/compiler/internal/{binding_compiler,concat_plan,type_facts}.go`, `pkg/compiler/internal/core/symbols.go`, `test/integration/vm/vm_concat_type_cache_test.go` | `653c72aee57f4c02d9486bf9929e22350d826ce5` |
| `B` | `pkg/compiler/internal/optimization/{interference,interference_test,pass_register_coalescing}.go` | `031a53097c95127632ce23d466f0b5fe0a7f2164` |
| `C` | `pkg/compiler/internal/optimization/{coalescing,live_after,live_after_test,register_pool,renumbering}.go` | `7e4f7472c498f541a77ff1450fd12418da4a1106` |
| `D` | `pkg/compiler/internal/optimization/{const_fold,const_state,const_state_test,pass_constant_propagation}.go` | `b1ea7b35abf6c70d93ed4fff309d5bdbc2e2ea47` |
| `BC` | B and C | `35c72ca3be15ba0028deb3f85eaffe19e1880dc6` |
| `candidate` | all 18 files | `0d101f2f6cc272701c01b935415b7af7081081c5` |

Four more arms are not parts of the commit. `fixbase` and `fixcandidate` are
the base and the proposal with the six original fixtures from
[`99b6a0a1`](https://github.com/MontFerret/ferret/commit/99b6a0a16b2d9cfdfd0a23fcee8b1af589ee2f44).
`Dalt` is arm `D` with the simpler constant table that was tried in its
place. `Bfunc` is arm `B` with its closure replaced by a function that takes
`cfg` and `liveness` as arguments. Their trees are in the evidence archive.

The tables record that study. For the revised fixtures after #1255, see
[Replay COMP.1a](#replay-comp1a).

## Environment

Apple M2 Max (Mac14,6), 8 performance and 4 efficiency cores, 96 GB, macOS
26.7.3 (25G342), on mains power in the automatic power mode. Go 1.26.9
darwin/arm64 with `GOTOOLCHAIN=go1.26.9 GOWORK=off CGO_ENABLED=0
GOFLAGS=-mod=readonly GOARM64=v8.0 GOMAXPROCS=4`, and `GOGC`, `GOMEMLIMIT`
and `GODEBUG` unset. Test binaries were built once per arm with
`go test -p=2 -trimpath -c`. No memory limit applied to a process other than
the watchdog below.

The host was shared with other work. The driver ran one benchmark process at
a time, alternated which arm went first from pair to pair and waited up to
120 s for at least 75% idle CPU before each process. Seven of the 1,858
published samples started below that mark; the `below_idle` column counts
them per row. A process was bounded by a timeout of 120 to 900 s and by
16 GiB of resident memory, 8 GiB for the limit probes. No sample was
censored.

## Reading the numbers

One row of [measurements.csv](measurements.csv) is one experiment, benchmark
and arm.

| Column | Meaning |
| --- | --- |
| `family` | `BenchmarkCompilerScalingWarm` compiles once untimed and then `benchtime` times. `BenchmarkCompilerScalingCold`, and the contributor's `BenchmarkCompilerScaling` at `1x`, time the first compilation of a fresh process |
| `samples` | Benchmark processes behind the row; each statistic is over them |
| `censored` | Samples stopped by the timeout or the memory watchdog; 0 in every row |
| `below_idle` | Samples that started with less than 75% idle CPU |
| `source_bytes` | Size of the compiled text; blank where the benchmark does not report it |
| `ns_per_op_*` | Time of one compilation |
| `bytes_per_op_*`, `allocs_per_op_*` | Bytes and objects allocated by one compilation. Allocation is not peak memory |
| `max_rss_bytes_median` | Peak resident memory of the whole benchmark process |
| `wall_s_median` | Wall time of the whole benchmark process |

| Experiment | Arms | Pairs | What it holds |
| --- | --- | ---: | --- |
| `headline-warm`, `headline-cold` | `baseline`, `candidate` | 5, 7 | The three headline cases at n = 4,000 |
| `headline-supplied-default` | `baseline`, `candidate` | 5 | The contributor's benchmark at the default one second |
| `small-warm`, `small-cold` | `baseline`, `candidate` | 7, 11 | `RETURN 1` and the headline shapes at 32 and 256 |
| `existing-warm`, `existing-cold` | `baseline`, `candidate` | 7, 11 | Six existing `BenchmarkCompilerCompile*_Full` benchmarks |
| `*-aa` | `baseline` twice, as `baseline#1` and `baseline#2` | 5 or 7 | The same binary against itself, as the noise floor of one session |
| `screen-warm-full`, `screen-cold-full` | `baseline`, `candidate` | 1 | Thirteen shapes at 32 to 4,000 elements |
| `screen-supplied-cold` | `baseline`, `candidate` | 1 | The contributor's five shapes at 500 to 4,000 |
| `levels-warm` | `baseline`, `candidate` | 1 or 3 | None and Basic |
| `component-*`, `component-small-*` | `baseline`, one component | 1 or 3 | A, B, C, D and B with C |
| `limits-cold`, `limits-warm` | `baseline`, `candidate` | 1 | Bounded probes of the reported limits |
| `sum16k`, `headline-final` | `fixbase`, `fixcandidate` | 3 | The 16 KiB `SUM` and a replay with the original fixtures |
| `dalt-warm`, `dalt-small-warm` | `D`, `baseline`, `Dalt` | 3 | Patch D against the simpler constant table; `Dalt` ran in both positions of a pair and has 6 samples |

Two limits on reading the table. A cell with one pair has no spread. And the
base's time for one cell differed between experiments: `F(1, 1, …)` at
4,000 in steady state has medians from 2,998 to 3,638 ms across them.
Compare arms within an experiment, not across.

Six samples above 64 KiB of source were taken while screening and are left
out of the table: the branch-heavy shape at 2,000 and 4,000 elements and the
call-statement probe at 4,000. They support no conclusion, and the fixtures
no longer offer those sizes. The contributed `ConditionalDeclarations` shape
at 4,000 elements is 127 KiB and is kept, because the claim under test is
stated at that size.

[stages.csv](stages.csv) holds the time of each pipeline stage from timers
added around the stages in a disposable copy of `baseline` and `candidate`.
`median_ns` is the median over the `compiles` steady-state compilations of
the row, 3 to 2,001 depending on how long one takes. Stage names are numbered
in pipeline order. `2.parse` is timed through the public parser, not through
`Analyze`; `3a` to `3c` are parts of `3.lower`, and `5a` to `5c` parts of
`5.optimize`, with one `5c.pass` row per optimizer pass.

[differential.csv](differential.csv) lists every behavior comparison with
its inputs, counts and outcome. `subject` and `reference` are arm names, or a
description where a row compares against a reference implementation, such as
`full interference graph`, or tests a deliberately broken copy of the
proposal, such as `candidate, first two call arguments swapped`, or the
repaired base, `base with the peephole guard`.

Some figures of the report are in none of the three tables. They are in the
evidence archive. The separate peak-memory runs by arm are in
`logs/peak-rss.tsv` and `logs/peak-rss-bfunc.tsv`. Their raw output is in
`raw/peak-rss/`, alongside the two argument-list timings for B's repair,
`raw/peak-rss/repair-warm-B.txt` and `raw/peak-rss/repair-warm-Bfunc.txt`.
The archive also holds parse cost per statement and
prediction mode in `logs/probe-sll-base.log` and
`logs/probe-variants-base.log`, right-nested
chains in `logs/probe-nested-base.log` and `logs/probe-nested-candidate.log`,
the combinations of revision advances in `logs/a-advance-sweep.tsv`, and
profile shares in `profiles/`.

## Replay a headline comparison

Run the Bash examples from a full clone that contains `99b6a0a1`. The
historical replay extracts that revision's six test files over each pinned
source tree. Changes in your checkout cannot change either set of fixtures.
Save this block as a Bash script. It prints a temporary directory. In
your shell, set `export work=/path/printed/by/the/script` for the later
examples, using that directory.

```bash
set -euo pipefail
repo=$(git rev-parse --show-toplevel)
cd "$repo"
work=$(mktemp -d)
echo "Replay directory: $work"
export GOTOOLCHAIN=go1.26.9 GOWORK=off CGO_ENABLED=0 GOFLAGS=-mod=readonly GOMAXPROCS=4
base=57927983c2074eeb133f5be4cee1cac598c99af2
candidate=4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e
fixtures=99b6a0a16b2d9cfdfd0a23fcee8b1af589ee2f44
git cat-file -e "$candidate^{commit}" 2>/dev/null ||
  git fetch -q https://github.com/DabbleLabs-UK/ferret "$candidate"
test "$(git rev-parse "$candidate^{tree}")" = 0d101f2f6cc272701c01b935415b7af7081081c5
for arm in base candidate; do
  mkdir "$work/$arm"
  git archive "${!arm}" | tar -x -C "$work/$arm"
  git archive "$fixtures" test/integration/compiler/compiler_{evaluation_order,scaling_bench,scaling_semantics,scaling_workloads,snapshot,snapshot_generator}_test.go |
    tar -x -C "$work/$arm"
  (cd "$work/$arm/test/integration/compiler" && go test -p=2 -trimpath -c -o "$work/$arm.test" .)
done
for arm in base candidate base candidate; do
  (cd "$work/$arm/test/integration/compiler" && "$work/$arm.test" -test.run='^$' \
    -test.bench='^BenchmarkCompilerScalingWarm$/^ArgumentList$/^n=4000$/^Full$' \
    -test.benchmem -test.benchtime=3x -test.count=1 -test.timeout=15m)
done
```

That is two pairs, base first. The report's cell is the median of five pairs
that alternated which arm went first. Besides the proposed commit, the script
may download the Go 1.26.9 toolchain and the module's dependencies, and it
runs test binaries built from the proposed commit.
Replace `Warm` with `Cold` and `3x` with `1x` for the first compilation of a
process. The 16 KiB `SUM` is `^SumArguments$/^n=5460$`. The benchmarks take
their sizes from the fixture; `FERRET_COMPILER_SCALING_SIZES` belongs to
`TestCompilerScalingWorkloadSemantics`. A size above a shape's largest is not
run for that shape, and only `-test.v` names the shapes.

## Read peak memory

Peak resident memory is the `maximum resident set size` of one benchmark
process. For the verdict on B it was read with `/usr/bin/time -l` around one
cold compilation of 500 variables live across 500 conditionals. Set `work`
to the directory the script printed, then run:

```bash
GOMAXPROCS=4 /usr/bin/time -l "${work:?}/base.test" -test.run='^$' -test.bench='^BenchmarkCompilerScalingCold$/^LiveAcrossBranches$/^n=500$/^Full$' -test.benchtime=1x
```

Run it again with `candidate.test`. The report's ranges count the runs in
the two `peak-rss` files and the `limits-cold` and `limits-warm` rows of
`measurements.csv` at that size: 282 to 337 MB on the base, 367 to 371 MB on
an arm with B as proposed, 293 to 341 MB with B repaired. In those runs the
compilation took 1.0 to 1.2 s. Five later runs per arm on a fully loaded
host, where it took 1.4 to 3.6 s, read 300 to 315 MB on the base and 364 to
387 MB with the proposal, so compare arms measured together, not a reading
against these ranges. At 1,000 variables
there is one pair, 1.1 GB on the base and 1.4 GB with the proposal; the
repair was not run there, so there is no expected value for it. A follow-up
that repairs B should give this reading at both sizes for the base, for B
with C as proposed and for B with C repaired.

## Replay the behavior comparison

Use the historical binaries built above. Set `work` to the printed path.
This block and the current replay require Bash and `jq`. Run each block
as a script so a failed test, missing test, wrong count, incomplete set of
modes, duplicate ID/mode pair or byte difference stops the comparison.

```bash
(
  set -euo pipefail
  : "${work:?set work to the directory the script printed}"
  unset FERRET_COMPILER_SNAPSHOT_{JOINS,QUERIES,LABELS,PROGRAMS}
  export FERRET_COMPILER_SNAPSHOT_SEED=1089 FERRET_COMPILER_SNAPSHOT_COUNT=2000 GOMAXPROCS=4
  out=$(mktemp -d "$work/history.XXXXXXXX")
  echo "$out"
  for arm in base candidate; do
    file="$out/$arm.jsonl"
    FERRET_COMPILER_SNAPSHOT_OUT="$file" "$work/$arm.test" \
      -test.run='^TestCompilerSnapshots$' -test.v -test.timeout=60m | tee "$out/$arm.log"
    grep -q '^--- PASS: TestCompilerSnapshots ' "$out/$arm.log"
    test "$(wc -l < "$file")" -eq 19600
    jq -es 'length == 19600 and (group_by(.id) | all(
      (map(.mode) | sort) == ["basic","debug","full","none"]))' "$file"
  done
  cmp "$out/base.jsonl" "$out/candidate.jsonl"
)
```

Each arm writes 19,600 records across four modes with the original
default fixtures. A count of 2,000 adds 2,000 valid queries and their
2,000 malformed partners to 900 fixed inputs. Each arm took about seven
minutes and 1.3 GB of memory in the study. Keep the logs and files until
you have checked the results. The fetched commit stays in the clone's
object store until Git prunes it.

That is the reported comparison without the 4,894 harvested queries. They
are every `.fql` file and every Go string literal containing `RETURN` in the
base checkout, at most 16 KiB each and deduplicated; the file's SHA-256 is
`64fa18a3566c35de4569d2e248e018638688b77d47e2fe8afecfb79c3341c975`, and it
and its harvester are in the evidence archive.
`FERRET_COMPILER_SNAPSHOT_QUERIES` adds such a file. Its queries are compiled
at whatever cost they have, so use only a file you trust.

A record holds the query hash, the mode, acceptance, every diagnostic with
its byte spans, the effective optimization level, the result of
`bytecode.ValidateProgram`, a hash of the complete program, the result or run
error and the ordered host calls with their arguments. The program text lists
instructions with jump targets, catch ranges, source spans, constants by
type and value, parameters, functions, register counts and the compiler
version. Changing `compiler.Version` changes every accepted program hash.
Rejected inputs have diagnostics and no program. Use `diff` to find the
first differing record. Each generated ID names its seed and variant. `FERRET_COMPILER_SNAPSHOT_PROGRAMS=1` writes
the query and the program text into each record.

Only the **original** fixtures recognize `FERRET_COMPILER_SNAPSHOT_JOINS=1`.
It restores three more order cases and uses branch values directly. At
count 2,000 that gives 19,612 records without harvested inputs. On the
historical compilers those cases expose the defect, so both
`TestCompilerEvaluationOrder` and `TestCompilerSnapshots` fail with that
setting. A failed run can still write a full file. Use it for diagnosis only,
even if another run produces identical bytes. Keep all fields, including
`programSha256`, for an equivalence check.

The in-process comparisons used disposable overlays that renamed the base
optimizer and the base inference into each arm and compared their results
with the arm's own on every call.

## Replay COMP.1a

For the default coverage check, clear the snapshot variables and run
`go test -json -count=1 -run '^TestCompilerEvaluationOrder$' ./test/integration/compiler`.
Count the outcomes at `TestCompilerEvaluationOrder/<case>/<mode>`. Require
each of the 31 cases once in each of `none`, `basic`, `full` and `debug`,
all passing with no skips. For the negative control, extract `57927983`
into a fresh directory. Use the same six paths as in the historical script
but extract those files from the revised `HEAD`. Run the same command
there and require 118 passes and exactly the six [reported failures](README.md#comp1a-after-1255).
Check the actual values as well as the case names.

Run this opt-in check from a clean checkout of the revised branch. It
compares **two sets of fixtures on one compiler**. Both start from the same
committed `HEAD`. Only the original arm gets the six files from `99b6a0a1`
and the old switch. The current arm uses direct branch results by default.
Neither arm uses harvested queries. Each command creates a fresh directory
outside the checkout for source trees, logs and raw JSONL.

Save the block as `/path/to/compare.sh`. Run `bash /path/to/compare.sh 1089 300`
and `bash /path/to/compare.sh 500000 600`. The optional larger check is
`bash /path/to/compare.sh 1089 2000`.

| Seed | Valid + malformed | Fixed inputs | Records per file |
| ---: | ---: | ---: | ---: |
| 1089 | 300 + 300 | 903 | 6,012 |
| 500000 | 600 + 600 | 903 | 8,412 |
| 1089 | 2,000 + 2,000 | 903 | 19,612 |

```bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
fixed=$(git rev-parse HEAD)
fixtures=99b6a0a16b2d9cfdfd0a23fcee8b1af589ee2f44
export GOTOOLCHAIN=go1.26.9 GOWORK=off CGO_ENABLED=0 GOFLAGS=-mod=readonly GOMAXPROCS=4
unset FERRET_COMPILER_SNAPSHOT_{JOINS,QUERIES,LABELS,PROGRAMS}
case "$1/$2" in
  1089/300)   expected=6012 ;;
  500000/600) expected=8412 ;;
  1089/2000)  expected=19612 ;;
  *) exit 2 ;;
esac
export FERRET_COMPILER_SNAPSHOT_SEED=$1 FERRET_COMPILER_SNAPSHOT_COUNT=$2
out=$(mktemp -d)
echo "Compiler $fixed, seed $1, count $2, output $out"
for arm in original current; do
  mkdir "$out/$arm"
  git archive "$fixed" | tar -x -C "$out/$arm"
  if [[ $arm == original ]]; then
    git archive "$fixtures" test/integration/compiler/compiler_{evaluation_order,scaling_bench,scaling_semantics,scaling_workloads,snapshot,snapshot_generator}_test.go |
      tar -x -C "$out/$arm"
  fi
  file="$out/$arm.jsonl"
  (
    cd "$out/$arm"
    if [[ $arm == original ]]; then export FERRET_COMPILER_SNAPSHOT_JOINS=1; fi
    FERRET_COMPILER_SNAPSHOT_OUT="$file" go test -v -count=1 -timeout=60m \
      -run '^TestCompilerSnapshots$' ./test/integration/compiler
  ) | tee "$out/$arm.log"
  grep -q '^--- PASS: TestCompilerSnapshots ' "$out/$arm.log"
  test "$(wc -l < "$file")" -eq "$expected"
  jq -es --argjson n "$expected" --argjson seed "$1" --argjson count "$2" '
    def seeds($kind):
      [.[].id | select(startswith($kind + "-joins")) | split("/")[1] | tonumber] | sort;
    length == $n and all(.id | startswith("external/") | not) and
    (group_by(.id) | all((map(.mode) | sort) == ["basic","debug","full","none"])
      and (map(.[0]) | seeds("generated") == [range($seed; $seed+$count)]
        and seeds("malformed") == [range($seed; $seed+$count)]))' "$file"
done
cmp "$out/original.jsonl" "$out/current.jsonl"
shasum -a 256 "$out/"*.jsonl
```

Require exit zero, both named passes, complete seed and mode coverage,
and byte equality before recording a match. Each test also compares
results and ordered calls across modes. Save both files, SHA-256 hashes
and the log with the compiler revision. If a difference remains, preserve
the smallest reproducer with its ID, mode and original records.

For a **compiler change** such as a scaling follow-up, use the same
revised fixtures on its base and head. Run the count-2,000 command on
each revision and compare the two `current.jsonl` files with `cmp` after
both checks succeed. A match within one revision alone only checks the
fixture change.

## Historical verification

Go 1.26.9 unless stated, `-p=2`, on the host above. The focused packages are
`./pkg/compiler/... ./pkg/parser/... ./pkg/bytecode/... ./pkg/vm/...
./test/integration/compiler/... ./test/integration/optimization/...
./test/integration/vm/...`.

| Command | Revision | Result | Wall time |
| --- | --- | --- | ---: |
| `go test -count=1` on the focused packages | base | exit 0, 20 packages | 29 s |
| | proposal | exit 0, 20 packages | 28 s |
| `CGO_ENABLED=1 go test -race -count=1` on the focused packages | base | exit 0, 20 packages | 150 s |
| | proposal | exit 0, 20 packages | 153 s |
| `go test -count=1` on the focused packages, Go 1.27.4 | base | exit 0, 20 packages | 29 s |
| | proposal | exit 0, 20 packages | 27 s |
| `make verify-full`, with staticcheck v0.7.0 and revive v1.15.0 | proposal | exit 0, 91 packages | 248 s |
| | base | exit 0, 91 packages | 244 s |
| `go test -count=1 ./...` with the in-process comparisons | proposal | exit 0, 87 packages | |
| `GOOS=linux GOARCH=386 go build ./...` and `go test -run '^$' -exec=true ./...` | proposal | exit 0, 87 packages | |
| `gofmt -l`, `goimports -l`, `fieldalignment` on the changed packages | proposal | no finding | |
| `go test -count=1 ./test/integration/compiler/...` | `99b6a0a1` | exit 0 | 15 s |
| `CGO_ENABLED=1 go test -race -count=1 ./test/integration/compiler/...` | `99b6a0a1` | exit 0 | 117 s |
| `go test -count=1 ./test/integration/compiler/...`, Go 1.27.4 | `99b6a0a1` | exit 0 | 16 s |
| `GOOS=linux GOARCH=386 go test -run '^$' -exec=true ./test/integration/compiler/...` | `99b6a0a1` | exit 0, compiled and not run | 2 s |
| `gofmt -l`, `goimports -l`, `go vet`, `revive`, `staticcheck`, `fieldalignment` on the fixtures | `99b6a0a1` | no finding | |

In this historical table, the base and proposal suites ran on the
unmodified revisions. The original fixtures at `99b6a0a1` also supplied
the behavior comparisons in `differential.csv`. The
four added tests took 2.5 s, or 18.5 s under the race detector out of 115 s
for the package. The 32-bit build was compiled only. Three parent cases
in `TestCompilerEvaluationOrder` were skipped by default for the peephole
defect. No check ran on Linux. The [COMP.1a results](README.md#comp1a-after-1255)
cover the revised defaults and the merged fix.

## Evidence archive

Raw benchmark output, profiles, snapshot files, the harvested corpus, the
component patches, the disposable overlays, the probe output and the logs are
kept outside the repository in `comp-1-57927983-20261226` of the
maintainer's evidence directory, with a `SHA256SUMS` file, a `REPLAY.md` and
the scripts that produced them. They are not part of this pull request.

The separate `comp-1a-0b746fb5-20261227` directory holds the COMP.1a
snapshots, hashes, comparison logs and Go test JSON. Neither archive is
needed to run the commands above.
