# Historical experiments and falsification

These are local measurements of the March archive and isolated Go experiments. [Research questions](candidates.md) preceded the runs. The tests cover a subset of those proposed checks. The [assessment](assessment.md) considers what can be inferred from them.

## What the archive did

The [21 historical cases](testdata/probes/observations.md) exercise public results, actual FQL and independent cursor/stream counters. See the [complete log](raw/probes.txt). The same parameter returned twice was closed twice. A nested handle that Go retained and could mutate was never closed by the enclosing result. A lazy rows result closed its source but missed the independent iterator, even on EOF. A loop did close its iterator on EOF and LIMIT, but missed it after a failing Next. WAITFOR closed on match and missed channel EOF, an error message and a silent stream cancelled in Read. The last case reached the explicit timeout. These are counts of attempts. Whether a provider actually needed each one depends on its contract.

Two [additional tests with disassembly](raw/extra.txt) confirmed source hypotheses.

- The query `LET r = (FOR i IN @src LIMIT 1 RETURN FAILX())? RETURN r` returned a dataset with no run error at O0 and O1. Catch target 12 reset the counter, skipping CLOSE at 11. Removing LIMIT sent the catch to CLOSE at 9. Both ran the callback once. A [cooperative wrapper](testdata/extra/guard_test.go) around one eager traversal closed once in both ordinary and exceptional paths, preserving both errors on a failed read and failed close. It cannot police a different factory, a lazy return or a second traversal.
- Rebinding the same function name to return 2 after 1 gave 1 on the reused raw VM and 2 on a fresh VM. Use separate VMs for each policy. This is outside the fixed-environment session contract.

## How much work follows a resource?

The [compiled experiments](testdata/historical/lifecycle_test.go) run one precompiled O1 VM per policy, one fixed-arity Go call per row, returning nested arrays. All variants bracket one run with a batch and close at return from the consumer. Caller uses a serial factory field, Scope passes the batch through context. Local closes inside the callback and yields a boolean. Caller and Scope deliver live leases and pay for a growable slice. Local illustrates a different contract. The timed loop drops the output and includes cleanup. A separate correctness test reads all 4,096 rows before cleanup. Neither an integrated VM change nor a general output protocol is measured here.

| Acquisitions | Caller ns/op | Scope ns/op | Δ vs caller | Local ns/op |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 367.3 | 394.9 | +7.5% | 352.75 |
| 16 | 1,952 | 2,033 | +4.1% | 1,594 |
| 1,024 | 138,837 | 141,698.5 | +2.1% | 118,200 |

At 1,024, medians were 197,288 B and 4,635 allocations for Caller, 197,336.5 B and 4,636 for Scope, 137,528 B and 4,623 for Local. Interquartile ranges for the two live-return variants overlap. The pure data variant still executes the same wrapper. Removing the empty wrapper could change its cost.

**Time of release matters even when the final count is perfect.** With 4,096 live returns both deferred variants hit a provider limit of 32 on acquisition 33 and drained all 32. The [protected-call experiment](testdata/pressure/pressure_test.go) changes the question to a case with no surviving output handle. Every native invocation fails after acquiring, FQL absorbs the error and returns `[100000]`. All 100,000 calls execute. With unlimited capacity, deferring everything holds 100,000 resources through delivery. With capacity 32 it silently prevents 99,968 acquisitions. Local completes all 100,000 attempts with peak one. Every run ends at zero. This deliberately tests a coarse batch without local rollback. It is not a prediction about scopes that roll back inside the callback. [Pressure log](raw/pressure.txt)

The [test log](raw/tests.txt) also contains 10,000 sequential runs with alternating rejected delivery, 100 nested executions on another VM, an escaping consumer panic, concurrent independent VMs, duplicate registration, reentrant cleanup, two errors surrounding a panic, a temporary file and an in-memory pipe. For 1,024 cheap callbacks the 101-sample close median was 5.000 µs, p95 5.292 µs and p99 6.667 µs. Adding one 1 ms sleeper gave 1.150 / 1.161 / 1.176 ms. A thread blocked forever was not tested. No external service, live browser or OS network was needed.

## Ordinary work

[Seven matched programs](testdata/shared/workloads_test.go) cover a scalar, a fresh VM, 128 rows of arithmetic, UDF and fixed/variadic calls, and a 64-deep array. Correctness recursively checks values three times. Timing omits conversion and compilation. Installing an empty context-backed stack cost **80 B and two allocations per run** across all seven. An ordinary scalar went from 24.63 to 61.275 ns, about 40.6 to 16.3 million runs/s. Constructing the VM too gave 403.45 to 445.65 ns. On the fixed-call loop it was 5,574 to 5,659 ns. This measures a particular eager adapter. Skipping it is feasible when capability use is known. A lazy implementation with equivalent guarantees has not been measured.

The first fixed-order suite made the installed variant look 9.35% faster in the variadic loop. [Alternating order](raw/rotated.md) with separate processes and longer samples changed that to +2.12% in time, indistinguishable here (benchstat p=0.436). No speedup claim survives. The two suites differ in process isolation and duration too. See [original comparison](raw/contrast.txt) and [repeat](raw/rotated-contrast.txt).

## Which references keep memory alive?

Five fresh-process [post-GC samples](raw/heap.txt) separate the two questions.

1. An otherwise idle VM kept exactly 8,388,608 additional live heap bytes in all five samples after the caller dropped 128 × 64 KiB of binary output. A second run with empty payloads brought the measured delta back to zero. A live VM can pin heap even with zero close obligations. This experiment does not identify every retaining field.
2. The [synthetic graph](testdata/historical/notes.md) includes one selected survivor of 1,024 independent leases with 16 KiB each. With provider and result rooted, R kept all 1,024 and a median 16,852,504 B. P held one and 16,736 B. G held one and 26,200 B including spare slice capacity. Closing reduced the deltas to within 552 B of zero. P gets the exact export list for free. G assumes stable observable edges. Both let a hidden later mutation expose a stale handle. R was safe only until close.

With one acquisition and 10,000 graph nodes, G took 134,391 ns vs R 67,455.5 ns (+99.2%) and P 67,671.5 ns. With zero acquisitions G skipped traversal and took 67,816 ns vs R 68,200.5. At 1,024 acquisitions and 16 nodes, all three were within 4.2% despite their very different retention. The model includes construction and teardown, with no arbitrary host calls. The cycle and independent worker are sequential correctness tests. No concurrent provider performance or complete per-reference implementation was tested.

## Replay and limitations

Run from the Ferret Git root with the archived revision and its Go dependencies available. Supply a fresh path. The scripts put copies, binaries and measurements there. Go ignores the bundled testdata during normal module discovery.

```sh
labdir=docs/maintainers/architecture/own-x1/initial
out=$(mktemp -d)/historical
bash "$labdir/replay.sh" "$out"
bash "$labdir/additional.sh" "$out"
```

Local environment on 2026-12-12 used macOS 26.7.3 arm64, Apple M2 Max, 12 logical CPUs, 96 GiB RAM, Go 1.27.4, CGO enabled, GOMAXPROCS 2, GOGC 100, GOWORK off, local toolchain, readonly modules and a private build cache. Benchstat was x/perf fd4a688df892. Measurements are serial, after build, without CPU pinning. Other host load, thermal state and GC introduce uncertainty. All Go benchmark sample counts are ten. The [full suite](raw/bench.txt) uses 100 ms targets and ten fresh processes. The [follow-up](raw/rotated.txt) uses 150 ms targets in alternating pairs. [Full table](raw/summary.md) and [paired table](raw/rotated.md) give median latency, linearly interpolated quartiles, inverse median throughput and median allocation metrics. Race runs are separate from timings ([suite](raw/race.txt), [additional](raw/extra-race.txt), [pressure](raw/pressure-race.txt)). The last pressure tests were run separately using the same final commands now included in the additional script.

Harness corrections before measurement included replacing the dataset's diagnostic String with element checks, correcting the second run's expected acquisition ID from 1 to 17, and handling the disassembler's error return. An unexpected UDF alias result is retained in the historical cases. No failing prototype was counted as a valid faster implementation.
