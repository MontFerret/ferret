# Experiments

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined.

What was built, what was measured, what the numbers are, and how to get them
again. Source, patches and raw output are in [experiments/](experiments).

## Summary

| Question | Answer | Section |
| --- | --- | --- |
| Does the baseline release what a run acquires? | In 82 of 149 scenario runs. It leaks whenever a resource is stored in a container and closes values the host lent | [Cleanup matrix](#cleanup-matrix) |
| Does one run-level set with the same inference do better? (`P1`) | 104 of 149. It fixes the container leaks and the release order. It cannot fix what inference gets wrong | [Cleanup matrix](#cleanup-matrix) |
| Does registration at acquisition? (`P2`) | 147 of 149. The two that remain are one scenario: a module that registers a handle and also closes it directly | [Cleanup matrix](#cleanup-matrix) |
| And in debugging sessions? | 49, 60 and 81 of 83. The first version of `P2` managed 41 | [Debugging sessions](#debugging-sessions) |
| Can modules migrate one at a time? (`PT`) | Yes: 112 of 149 with no module migrated, 132 with all of them. While inference is on it still closes lent values | [The transition build](#what-the-transition-build-fixes-and-what-it-cannot) |
| What does a run that opens nothing pay? | Less than on the baseline: 8.0% less on `P1` and 9.3% less on `P2`, over 20 benchmarks, all significant. On programs of a few instructions `P2` is between no different and 11% faster | [Resource-free executions](#resource-free-executions) |
| Where does that come from? | The baseline spends 12% to 19% of such a run deciding whether values are resources. The prototypes spend 3% to 8% in the same places | [Resource-free executions](#resource-free-executions) |
| What does the scope itself cost per execution? | Two atomic operations and no allocation. It took three corrections to get there | [Cost per execution](#cost-per-execution) |
| And a run that opens resources? | `P2` is 21% to 64% faster on the low-level API, about 150 ns less per resource | [Resource-heavy executions](#resource-heavy-executions) |
| Do Ferret's own benchmarks agree? | Yes. Over 290 of them `P1` is 6.9% faster and `P2` 7.2%; 203 and 204 are significantly faster, 2 and 1 slower. The baseline against itself differs by 0.5% | [Ferret's own benchmarks](#ferrets-own-benchmarks) |
| What stays on the heap? | After one run with 100,000 resources a pooled VM keeps 18.6 MB on the baseline, 7.1 MB on `P1`, nothing on `P2` | [Retained heap](#retained-heap) |
| Is release order defined? | Not on the baseline: a parent was released before its child in 170 to 181 of 200 identical runs. Always the same on the prototypes | [Release order](#release-order) |
| What breaks? | 3, 38 and 4 of Ferret's own tests on `P1`, `P2` and `PT` | [Ferret's own tests](#ferrets-own-tests) |
| What went wrong along the way? | Two defects of the prototype that the experiments built for it did not find, three discarded batches, and one run spoiled by another process | [Failed and unfavourable results](#failed-and-unfavourable-results) |

## What was built

Four builds of Ferret, all from the baseline revision `e11ab234`:

| Name | What it is | Production code | Tests |
| --- | --- | --- | --- |
| `I0` | The baseline, unmodified | | |
| `P1` | One run-level set replaces per-frame tracking, alias counting and deferred closers. Obligations are still inferred: any closer a host call returns is registered. Encoder discovery is kept. | 6 files, +163 −410 | 33 white-box tests removed |
| `P2` | The cleanup list of [recommendation.md](recommendation.md): registration where a resource is acquired, no inference, no encoder discovery. | 8 files, +508 −552 | 35 removed, 11 added |
| `PT` | The transition build: the list and the API of `P2`, with the inference of `P1` and encoder discovery kept as a fallback. A closer that somebody registered is not registered again. | 7 files, +631 −433 | 33 removed, 14 added |

`PT` is measured twice, because what it does depends on the module in front
of it:

- **`PT` unmigrated**: host functions return resources and register nothing,
  as modules written for the baseline do.
- **`PT` migrated**: host functions register what they acquire, while
  inference is still on.

Two more builds are diagnostics, not candidates:

- `I0` with the empty-frame check: the baseline plus one check that the
  prototypes also carry (5 lines added, 2 removed). See
  [Cost per execution](#cost-per-execution).
- `P2` with its debugging-session defect put back. See
  [Debugging sessions](#debugging-sessions).

Notes on the builds:

- The prototypes are patches in [experiments/patches](experiments/patches). The
  runner applies them to an exported copy of the baseline. Nothing in Ferret's
  tree is modified.
- Tests were removed only when they reach into internals that a prototype
  deletes and therefore no longer compile. Tests that compile and fail were
  kept and are reported in [Ferret's own tests](#ferrets-own-tests).
- `P2` and `PT` also carry three fixes that do not depend on the architecture:
  a `WAITFOR` stream is closed once, cleanup errors of a failed run are
  reported, and a panicking closer is contained.
- `P2` leaves the baseline's tracking files in place, unreferenced (535 lines
  in five files), to keep the patch readable. Without them it is a net removal
  of 579 lines of production code.

And around them:

| Part | Purpose |
| --- | --- |
| [`internal/fake`](experiments/internal/fake) | Resources that record every open, use and close in a ledger |
| [`internal/harness`](experiments/internal/harness) | 35 host functions built on them, and runners for the public API, the low-level API and debugging sessions |
| [`matrix`](experiments/matrix) | 79 cleanup scenarios, and 6 more for abandoned debugging sessions |
| [`workloads`](experiments/workloads) | 27 FQL workloads with cheap resources, as benchmarks; retained-heap test |
| [`micro`](experiments/micro) | The mechanisms in isolation, without Ferret |
| [`cmd/ownx1`](experiments/cmd/ownx1) | The runner |

The harness is compiled in two variants. By default its host functions return
resources and register nothing. With the build tag `ownx1_explicit`, used for
`P2` and for `PT` migrated, each function registers what it acquires.

Three ways into the runtime are exercised: **engine** is `Session.Run`
returning encoded output; **vm** is `vm.Run` returning a live result that the
caller closes; **debug** is a debugging session stepped or continued to its
end, or closed before it.

## Environment and method

| | |
| --- | --- |
| Machine | Apple M2 Max, 8 performance and 4 efficiency cores, 96 GB |
| System | macOS 26.7.3 (Darwin 25.6.0), darwin/arm64 |
| Go | 1.27.4 |
| Date | 2026-12-12 |
| Load average when the batch started | 3.5 |

Recorded in [`environment.txt`](experiments/results/environment.txt).

Method for timings:

- One test binary per build and package, compiled once.
- Interleaved rounds: every round runs every build once, in rotating order.
  One sample per benchmark per round.
- The baseline runs twice in each round, as `i0` and `i0-again`. Comparing
  those two series gives the noise floor of the machine at the time.
- Analysis with `benchstat`: medians, 95% confidence intervals, Mann-Whitney
  p-values at the default significance level of 0.05.
- The machine was in light interactive use: documents were edited and
  `benchstat` was run on it while the batch was going. The noise floor
  includes that.
- All numbers in this document come from one batch, run after the prototypes
  were final. Three earlier batches were discarded; why is in
  [Failed and unfavourable results](#failed-and-unfavourable-results).

The machine is shared, and halfway through the batch another process took
it over: the load average went from 3.5 to above 90. What was measured
before that, and what after:

| Measurement | Conditions |
| --- | --- |
| Cleanup matrix, release order, cleanup latency, retained heap, race detector, workload benchmarks | Before; load average about 3.5 |
| CPU profiles, GC cleanup latency, Ferret's own tests | After, under load. None of them is a timing comparison between builds |
| Mechanism benchmarks, Ferret's own benchmarks | After, behind a load gate |

**The load gate.** A block of samples is one run of one test binary. A block
starts only when the one-minute load average is at most 7, and it is
discarded and repeated if the load average rises above 7 while it runs. The
rule looks at the load only, never at what the block measured, and it applies
to every build alike. How many blocks were kept and discarded is recorded
next to the samples, in `bench-micro-gate.txt` and `bench-ferret-gate.txt`.

## Cleanup matrix

Each scenario is a short query against the fake resources. After the run the
ledger says what was opened, what was closed, how often, in what order, and
whether anything was used after it was closed. The test reports; it does not
assert.

| Verdict | Meaning |
| --- | --- |
| `ok` | Everything the run acquired was closed exactly once; nothing lent was closed; no use after close; the expected output or error |
| `LEAK` | Never closed |
| `DOUBLE-CLOSE` | `Close` called more than once. Harmless for an idempotent closer, undefined otherwise |
| `CLOSED-BORROWED` | The runtime closed something the host owns |
| `USE-AFTER-CLOSE` | A use reached a closed resource |
| `CLEANUP-ERROR-LOST`, `PANIC-ESCAPED`, `PARENT-CLOSED-FIRST`, `CLOSED-KEPT` | As named |

### Results

Clean runs of 149 (79 scenarios, 70 of them on both API levels):

| Group | Runs | `I0` | `P1` | `P2` | `PT` unmigrated | `PT` migrated |
| --- | --- | --- | --- | --- | --- | --- |
| R: multiple references | 10 | 8 | 10 | 10 | 10 | 10 |
| N: nested in arrays and objects | 12 | 0 | 12 | 12 | 12 | 12 |
| F: returned from native functions | 12 | 4 | 4 | 12 | 4 | 12 |
| X: between execution contexts | 20 | 11 | 11 | 20 | 11 | 13 |
| G: retained by native code | 6 | 4 | 4 | 6 | 4 | 6 |
| E: escaping through results | 17 | 9 | 15 | 17 | 15 | 17 |
| H: host containers | 8 | 6 | 6 | 8 | 6 | 6 |
| I: iteration and streams | 22 | 16 | 16 | 22 | 20 | 22 |
| P: errors, cancellation, panics | 18 | 18 | 18 | 18 | 18 | 18 |
| C: reentrant and concurrent use | 8 | 2 | 2 | 6 | 2 | 6 |
| L: cleanup failures | 6 | 2 | 2 | 6 | 6 | 6 |
| V: providers | 6 | 0 | 0 | 6 | 0 | 0 |
| O: release order | 4 | 2 | 4 | 4 | 4 | 4 |
| **Total** | **149** | **82** | **104** | **147** | **112** | **132** |

The baseline's total varies between 81 and 83 from run to run, because its
release order is not deterministic and scenario `O1` passes by chance.

The builds are nested. Every run that is clean on one build is clean on all
builds to its right in this order: `I0`, `P1`, `PT` unmigrated, `PT`
migrated, `P2`. No build breaks a scenario that an earlier one passes, here
or in debugging sessions.

Raw tables: [`matrix-i0.txt`](experiments/results/matrix-i0.txt),
[`matrix-p1.txt`](experiments/results/matrix-p1.txt),
[`matrix-p2.txt`](experiments/results/matrix-p2.txt),
[`matrix-pt.txt`](experiments/results/matrix-pt.txt) and
[`matrix-ptx.txt`](experiments/results/matrix-ptx.txt).

### What fails on the baseline

| Finding | Scenarios | Cause |
| --- | --- | --- |
| Leak when a resource is stored in an array or object | `R3`, `N1`–`N4`, `E3`, `E4` | Container stores retire ownership |
| Leak through `SORT` and `COLLECT … INTO` | `N5`, `N6` | The same, inside VM collections |
| Leak when a host function returns a container, an object or a wrapper holding the resource | `F2`–`F4` | Only the returned value itself is inspected |
| Leak when a host function returns a value and an error | `F6` | The value is dropped |
| Leak of nested results on the low-level API | `E2`, `E6` | `Result` adopts only a closer at the root |
| Host-owned value closed | `X7`–`X9`, `H4` | A lent closer returned by a function looks new |
| Provider's handle closed | `V1`–`V3` | The same |
| Outer run's resource closed by a nested run | `X5` | The same; the outer run then fails on a closed resource and closes it again |
| `WAITFOR` stream closed twice | `I7`, `I8` | The stream value and its iterator both close it |
| Cleanup error dropped when the run failed | `L2` | The failure path discards it |
| A panicking closer escapes `Run` and skips the remaining closers | `L3` | No recovery around `Close` |
| Parent released before its child | `O1` | Map iteration order |
| Second `Close` after an early release | `I10`, `C1`, `C2`, `C5` | A module can release early only by calling `Close`; the run repeats it |
| No way to register, refuse or take back | `E7`, `G3`, `X10` | No API |

`P1` fixes the first, second, fifth and twelfth rows by construction: it never
retires and it releases in reverse order. Everything else remains: rows three,
four and six to eight are consequences of inference, rows nine to eleven are
three separate defects, and the last two need an API.

### What fails on the prototype

`C1`, on both API levels: a module registers a handle and the query then calls
the module's own `Close` on it. The module's call and the settlement each call
`Close` once. The runtime cannot know about the first call.

### What the transition build fixes, and what it cannot

- **Unmigrated modules get what `P1` gives**, plus the three independent
  fixes: 112 clean runs. Every leak caused by a container store is gone, and
  release order is deterministic, without the module changing.
- **Migrated modules get everything except protection for lent values**: 132
  clean runs. Leaks behind host values are gone, early release closes once,
  and a goroutine that registers too late is refused.
- **What remains with migrated modules is exactly what inference causes**: a
  lent value is closed in 13 runs (`X7`–`X9`, `H4`, `V1`–`V3`), a nested run
  closes its outer run's resource in 2 (`X5`), and `C1` in 2. Registering does
  not help, because the value that gets closed is one nobody registered.

So inference closes lent values for as long as it is on. That is the reason
to finish a transition and not to stop in the middle of one.

### Reading the totals fairly

- Six scenarios need an API the baseline does not have: `E7`, `G3`, `X10`
  (registration, refusal, taking back) and `I10`, `C2`, `C5` (early release
  other than by a direct `Close`). Without them the totals for `I0`, `P1` and
  `P2` are 82, 104 and 135 of 137.
- Eight of the baseline's failing runs (`I7`, `I8`, `L2`, `L3`) are defects
  that can be fixed in the baseline without changing its architecture. `PT`
  unmigrated shows that: it differs from `P1` by exactly those eight.
- What then separates the builds is the rest: 22 runs that `P1` fixes, 20 by
  never retiring and 2 by releasing in reverse order, and 23 runs that only
  registration fixes: leaks behind host values, and lent values closed.

### Debugging sessions

The debugger compiles without optimization and drives the VM through a
separate entry that keeps its state between stops. 77 of the scenarios run
there unchanged. Six more (`D1`–`D6`) close the session while the query is
stopped with resources open, which abandons the execution.

| | `I0` | `P1` | `P2` | `PT` unmigrated | `PT` migrated |
| --- | --- | --- | --- | --- | --- |
| Clean runs of 83 | 49 | 60 | 81 | 63 | 73 |

- **A debugging session behaves like the public API**, scenario by scenario,
  with two exceptions. `P11` fails on every build: a panic while the session
  encodes its result reaches the caller, and the result is never closed,
  because the debugger closes it only after encoding returns
  (`pkg/debugger/session_lifecycle.go:167-173`). On the public API the panic
  reaches the caller too, but a deferred call has closed the result by then.
  `L2` passes on `I0` and `P1` here: the debugger reports the cleanup error
  that `Session.Run` drops.
- **Abandoned sessions release what they opened** on every build, except for
  the resource stored in an array on the baseline (`D4`), which leaks as it
  does in a completed run.
- **What fails on `P2`**: `C1`, as above, and `P11`.

**The first version of `P2` failed here, and the other two paths did not show
it.** The VM created the run's context and scope in the code path of an
ordinary run. A debugging session starts its run elsewhere and never got one.
Host functions were refused registration, closed their resource as the
contract tells them to, and the query went on to use a closed handle. With the
defect put back, the build is clean in 147 of 149 runs on the two API levels
and in 41 of 83 debugging-session runs
([`matrix-debug-p2d.txt`](experiments/results/matrix-debug-p2d.txt)). The
defect was found by Ferret's own debugger tests while the transition build
was being made, not by this matrix, which had no debugging path at the time.

Raw tables: [`matrix-debug-i0.txt`](experiments/results/matrix-debug-i0.txt)
and its siblings.

## Release order

The same query run 200 times, release order recorded each time:

| Query | `I0` | `P1`, `P2`, `PT` |
| --- | --- | --- |
| A parent and a resource derived from it | 2 different orders; parent first in 181 of 200 on the public API and 170 of 200 on the low-level one | 1 order: child, parent |
| Three independent resources | 3 different orders | 1 order: reverse of acquisition |
| Five resources opened in a loop | 5 different orders | 1 order: reverse of acquisition |

Raw: [`matrix-extra-i0.txt`](experiments/results/matrix-extra-i0.txt) and its
siblings.

## Cleanup latency

Time from the context deadline to the last `Close`, 15 repetitions, 40 ms
deadline. The builds do not differ:

| Case | Median | Maximum |
| --- | --- | --- |
| 200 resources open, blocked in a host call that observes cancellation | 2.1 ms | 2.2 ms |
| 1 resource open, cancelled inside a scalar loop | 1.7 to 2.0 ms | 2.1 to 12.3 ms |
| 1 resource open, blocked in a host call that ignores cancellation for 150 ms | 119 to 122 ms | 122 to 130 ms |

- The first two are the operating system's timer slack on this machine. The
  cleanup itself is not measurable at this resolution.
- The third is the remainder of the host call. No design can shorten it.
- Nothing was left open in any case.

## Retained heap

Live heap after two forced collections, relative to a warmed-up baseline
measurement taken in the same process. One machine, or one plan with its VM
pool, is kept alive throughout.

| | `I0` | `P1` | `P2` | `PT` |
| --- | --- | --- | --- | --- |
| vm: after 200,000 runs of 10 resources each | +3 KB | +8 KB | +7 KB | +8 KB |
| engine: after 20,000 sessions of 10 resources each | +18 KB | +10 KB | +7 KB | +11 to +15 KB |
| vm: after one run of 100,000 resources, then 100 small runs | **+18.6 MB** | **+7.1 MB** | −0.04 MB | −0.04 MB |
| engine: the same through sessions | **+18.7 MB** | **+7.1 MB** | +0.0 MB | +0.0 MB |

- Steady state is flat in all of them. The few kilobytes are the test process
  and differ from run to run.
- After one large run the baseline's tracking tables keep their capacity for
  as long as the VM lives, and the engine pools VMs. `P1` keeps one set
  instead of three structures. `P2` and `PT` keep nothing, because their list
  belongs to the run, not to the VM.
- Leaked resources do not show up here at all. A leaked handle is garbage; the
  collector frees it. Retained heap cannot detect an external leak.

Raw: [`retention-i0.txt`](experiments/results/retention-i0.txt) and its
siblings.

## Resource-free executions

Ten FQL programs that open nothing, each on both API levels: loops, filters,
object construction, nested output, sorting and grouping, user-defined
functions, recursion, host calls returning scalars and opaque values, string
functions. Medians of 10 interleaved rounds.

**Noise floor.** The baseline against itself: 1 of the 54 workload benchmarks
differs significantly in time, by 0.6%; geometric mean 0.00%
([`benchstat-workloads-aa.txt`](experiments/results/benchstat-workloads-aa.txt)).

Low-level API:

| Workload | `I0` | `P1` | | `P2` | | `PT` unmigrated | |
| --- | --- | --- | --- | --- | --- | --- | --- |
| scalar-loop | 865 µs | 777 µs | −10.1% | 778 µs | −10.1% | 780 µs | −9.8% |
| filter-loop | 625 µs | 576 µs | −7.8% | 578 µs | −7.5% | 580 µs | −7.1% |
| object-build | 444 µs | 395 µs | −11.0% | 392 µs | −11.8% | 396 µs | −10.8% |
| nested-output | 187 µs | 160 µs | −14.5% | 159 µs | −14.9% | 160 µs | −14.7% |
| sort-collect | 512 µs | 481 µs | −6.1% | 479 µs | −6.5% | 478 µs | −6.7% |
| udf-calls | 1.15 ms | 1.08 ms | −5.7% | 1.08 ms | −6.2% | 1.09 ms | −5.2% |
| udf-recursion | 2.04 ms | 1.91 ms | −6.3% | 1.98 ms | −3.0% | 1.91 ms | −6.3% |
| host-calls-scalar | 647 µs | 572 µs | −11.6% | 553 µs | −14.6% | 584 µs | −9.7% |
| host-calls-value | 737 µs | 658 µs | −10.7% | 617 µs | −16.2% | 664 µs | −9.9% |
| stdlib-strings | 232 µs | 212 µs | −8.6% | 205 µs | −11.6% | 213 µs | −8.4% |

Over all 20 benchmarks, including the public API where encoding is part of
the time:

| | `P1` | `P2` | `PT` unmigrated | `PT` migrated |
| --- | --- | --- | --- | --- |
| Significantly faster | 20 of 20 | 20 of 20 | 20 of 20 | 20 of 20 |
| Geometric mean | −8.0% | −9.3% | −7.8% | −8.0% |
| Range | −3.7% to −14.5% | −3.0% to −16.2% | −3.6% to −14.7% | −3.7% to −14.7% |

- Every interval is ±0% to ±3%.
- `P2` is ahead of the others only where host calls dominate. `P1` and `PT`
  still inspect each host call's return value; `P2` does not.
- `udf-recursion` on `P2` is the one row where a prototype falls short of the
  others. Its samples fall into two groups, 1.92 ms and 1.98 ms, from one
  process to the next. `PT` contains the same VM changes and does not show
  it. This is an effect of code and stack layout of about 3%, not of the
  design; see [Limitations](#limitations).
- **Memory.** On the low-level API every build allocates the same number of
  objects and bytes per run as the baseline, in all ten workloads. On the
  public API `P2` allocates three objects fewer per session (63 instead of 66
  in `udf-recursion`), because encoder discovery is gone, and `PT` one more.

**Where the time goes.** CPU profiles of three of these workloads on the
low-level API, 3 s each. The share is the part of the samples inside the
benchmarked call that falls in the VM's register-write helpers, the
baseline's tracking structures, or the prototypes' scope:

| Workload | `I0` | `P1` | `P2` |
| --- | --- | --- | --- |
| scalar-loop | 12.0% | 4.1% | 3.7% |
| udf-calls | 12.3% | 3.0% | 2.6% |
| host-calls-scalar | 18.7% | 8.2% | 8.5% |

- The baseline spends an eighth to a fifth of a resource-free run in code
  whose only purpose is to decide whether a value is a resource. None of
  these runs has one.
- The prototypes keep the helpers and what remains in them is the register
  write itself. The difference is 8 to 10 points. The gain measured on these
  three workloads is 6% to 15%, so the removed tracking accounts for it in
  size; the two were not reconciled sample by sample.
- These profiles were recorded while another process was loading the
  machine. The shares are ratios within one process and do not depend on
  that; the sample counts do.

Raw: [`profile-i0-scalar-loop.txt`](experiments/results/profile-i0-scalar-loop.txt)
and its siblings.

Full tables: [`benchstat-workloads.txt`](experiments/results/benchstat-workloads.txt).

### Tiny programs

Six programs of a few instructions each. A cost paid once per execution shows
here and nowhere else. Low-level API, where a run of the smallest takes 85 ns
and allocates one object of 64 bytes:

| Workload | `I0` | `P1` | | `P2` | | `PT` unmigrated | |
| --- | --- | --- | --- | --- | --- | --- | --- |
| tiny-constant: `RETURN 42` | 84.6 ns | 77.3 ns | −8.6% | 84.1 ns | ~ | 86.5 ns | +2.3% |
| tiny-arithmetic | 129 ns | 118 ns | −9.0% | 123 ns | −4.9% | 123 ns | −4.3% |
| tiny-object | 236 ns | 210 ns | −10.9% | 217 ns | −8.2% | 216 ns | −8.5% |
| tiny-udf | 172 ns | 163 ns | −5.2% | 169 ns | −1.9% | 169 ns | −1.8% |
| tiny-host-call | 129 ns | 120 ns | −6.8% | 124 ns | −4.2% | 127 ns | −1.6% |
| tiny-loop | 462 ns | 410 ns | −11.3% | 412 ns | −10.8% | 415 ns | −10.2% |

`~` means no significant difference.

- **`P2` costs what the baseline costs on the smallest program and less on
  every other.** Bytes and allocations per run are identical in all builds.
- **`P1` is faster than `P2` here**, by 2 to 7 ns per run. `P2` does two
  things per run that `P1` does not: it fills in a context of its own around
  the caller's, and it settles a scope. The difference was not broken down
  further.
- **`PT` is 2% to 4% slower than the baseline on `RETURN 42`** and faster on
  the rest. It pays `P2`'s fixed cost and switches inference on for each run.
- On the public API five of the six take a parameter, and a session with
  parameters costs 0.34 ms in every build, which hides everything. The sixth,
  `RETURN 42`, takes 1.31 µs on the baseline, 1.26 µs on `P2` (−3.6%) and
  1.33 µs on `PT` (+2.1%).

Over the 12 tiny benchmarks: `P1` is significantly faster in 6 and slower in
none (geometric mean −4.6%), `P2` faster in 7 and slower in none (−3.0%),
`PT` unmigrated faster in 5 and slower in 2 (−1.9%).

## Cost per execution

The scope is used by few executions and carried by all of them. What it costs
an execution that never registers anything was not right the first time, nor
the second. The steps are recorded here because each one is a property of the
design that a production version has to get right too.

| Step | What a resource-free run paid for the scope | Found by |
| --- | --- | --- |
| First version | One allocation for the run's context, and a mutex at settlement: 23 ns together | Ferret's own benchmarks: 104.7 ns and no allocation became 127.6 ns and one |
| Context stored in the result object | No allocation where the result is reused, but still 9% slower on four programs of about 100 ns | The same benchmarks |
| Settlement without a compare-and-swap | A compare-and-swap where two plain atomic stores do: 4.6 ns against 2.0 ns in isolation | Profile; micro-benchmark |
| No copy of an empty call frame | About 6 ns | Instruction-level profile |
| Scope shrunk from 40 to 16 bytes, result back to 64 | 13 to 23 ns where every run allocates its result | The tiny workloads above, which did not exist before |

What each step was:

- **Allocation.** The run's context was allocated per run. Ferret's own
  benchmarks reuse one result object and otherwise allocate nothing, so the
  allocation stood out. The context and the scope now live inside the result
  object, which a run allocates anyway.
- **Settlement.** Ending an execution that registered nothing has to refuse
  later registrations without missing one that is in flight on another
  goroutine. A mutex or a compare-and-swap does that and costs a few
  nanoseconds. Two atomic flags do it for nothing measurable: a registration
  sets one and then reads the other, settlement does the reverse, so whichever
  comes second sees the first.
- **The empty call frame.** Removing the baseline's per-frame tracking shrinks
  the call frame to 104 bytes. At the end of every run the VM asked for the
  caller's frame, got an empty one, and copied it. For a struct of that size
  the compiler zeroes and copies with instructions of different widths, and on
  this processor the copy stalls, depending on where the stack happens to be:
  identical instructions took 30 ms of a profile in `P1` and 230 ms in `P2`.
  The prototypes now check for the top-level return first. The same check is
  worth about 1% on the baseline's programs under 200 ns and nothing above
  that; that is the diagnostic build, and it is included so that the
  prototypes are not credited with it. See
  [Ferret's own benchmarks](#ferrets-own-benchmarks).
- **Size.** With the context inside it, the result object grew from 64 to 96
  bytes. Where every run allocates its result, that is half as many bytes
  again per tiny run, and the collector ran half as often again: 840 cycles
  instead of 551 for 20 million runs of `RETURN 42`, and 99 ns per run
  instead of 82. The scope now holds a pointer and a flag, and allocates its
  list on the first registration. The result is 64 bytes again.

The intermediate figures are from short checks on builds that no longer exist
as patches. They are the history of the prototype, not results to rely on.
What can be reproduced is the final state: the tables above, the
micro-benchmark, and the diagnostic build.

## Resource-heavy executions

The same method, with a resource whose `Close` flips a flag, so that what is
measured is the runtime's bookkeeping and nothing else.

| Workload | Query |
| --- | --- |
| res-loop | `RETURN FOR i IN 1..@n LET r = OPEN(i) RETURN USE(r)` |
| res-result | `RETURN FOR i IN 1..@n RETURN OPEN(i)` |
| res-released | the loop above with `LET x = RELEASE(r)` after the use |
| cursor | `@n` inner `FOR` loops, each over a host iterable whose iterator must be closed |
| one-resource-plus-scalar-loop | one `OPEN`, then the 10,000-iteration scalar loop |

Low-level API:

| Workload | `I0` | `P1` | | `P2` | |
| --- | --- | --- | --- | --- | --- |
| res-loop, n=1 | 729 ns | 610 ns | −16.4% | 463 ns | −36.5% |
| res-loop, n=10 | 2.75 µs | 2.21 µs | −19.4% | 1.48 µs | −46.2% |
| res-loop, n=100 | 23.8 µs | 18.5 µs | −22.3% | 11.5 µs | −51.7% |
| res-loop, n=1000 | 263 µs | 202 µs | −23.2% | 110 µs | −57.9% |
| res-result, n=10 | 1.71 µs ¹ | 1.99 µs | +16.5% | 1.35 µs | −20.9% |
| res-result, n=1000 | 149 µs ¹ | 187 µs | +25.1% | 97.2 µs | −34.8% |
| res-released, n=10 | 3.33 µs ² | 2.39 µs ² | −28.3% | 1.42 µs | −57.3% |
| res-released, n=1000 | 326 µs ² | 224 µs ² | −31.1% | 118 µs | −63.9% |
| cursor, n=10 | 5.58 µs | 4.65 µs | −16.7% | 4.03 µs | −27.8% |
| cursor, n=1000 | 535 µs | 446 µs | −16.7% | 378 µs | −29.5% |
| one-resource-plus-scalar-loop | 874 µs | 783 µs | −10.5% | 780 µs | −10.7% |

¹ The baseline leaks every resource of this workload: 10 and 1,000 per run.
It is fast here because it does not do the work.
² `Close` is called twice on every resource: once by `RELEASE`, once when the
run ends.

- **Scaling.** Time grows linearly with the number of resources in all of
  them. Per iteration of `res-loop` at n=1000, which includes creating the
  handle and the host calls: 263 ns, 202 ns and 110 ns. The baseline spends
  about 150 ns more per resource than `P2`.
- **Memory per run**, `res-loop` at n=1000: 260 KiB on `I0` and `P1`, 151 KiB
  on `P2`. Allocation counts are within 1% of each other. A run on `P2` that
  registers anything allocates its list once, 96 bytes with room for two
  entries.
- **One resource does not slow the rest of a run** in any build:
  `one-resource-plus-scalar-loop` costs what `scalar-loop` costs.

Public API. Every session here takes a parameter, and creating a session with
parameters costs about 0.34 ms and 174 KiB in every build, in code that has
nothing to do with resources. That fixed cost hides the differences until the
resource count is large:

| Workload | `I0` | `P1` | | `P2` | |
| --- | --- | --- | --- | --- | --- |
| res-loop, n=1 | 340 µs | 338 µs | ~ | 339 µs | ~ |
| res-loop, n=10 | 340 µs | 339 µs | ~ | 338 µs | ~ |
| res-loop, n=100 | 368 µs | 361 µs | −2.1% | 350 µs | −5.1% |
| res-loop, n=1000 | 651 µs | 579 µs | −11.1% | 471 µs | −27.7% |
| res-result, n=1000 | 661 µs | 602 µs | −8.9% | 460 µs | −30.4% |
| res-released, n=1000 | 704 µs | 605 µs | −14.1% | 479 µs | −32.0% |
| cursor, n=1000 | 885 µs | 797 µs | −9.9% | 727 µs | −17.8% |

Over all 22 resource benchmarks: `P1` is significantly faster in 16, slower in
2 (the leaking `res-result` rows), geometric mean −10.0%. `P2` is significantly
faster in 20, slower in none, geometric mean −28.8%.

### The transition build

Low-level API, against the baseline:

| Workload | `PT` unmigrated | | `PT` migrated | |
| --- | --- | --- | --- | --- |
| res-loop, n=1 | 595 ns | −18.4% | 615 ns | −15.7% |
| res-loop, n=1000 | 182 µs | −30.9% | 207 µs | −21.1% |
| res-result, n=1000 | 163 µs | +9.4% | 191 µs | +27.7% |
| res-released, n=1000 | 205 µs | −37.1% | 216 µs | −33.6% |
| cursor, n=1000 | 474 µs | −11.5% | 472 µs | −11.7% |
| one-resource-plus-scalar-loop | 785 µs | −10.2% | 779 µs | −10.9% |

- Over the 22 benchmarks both variants are significantly faster in 16 and
  slower in 2, the leaking `res-result` rows. Geometric means −12.7% and
  −9.6%.
- **A migrated module is slower on `PT` than an unmigrated one**, by 3% to 14%
  on `res-loop`. It registers, and inference then looks the same closer up
  again and finds it. It is still faster than the baseline.
- **`PT` uses more memory per resource than the baseline.** To register each
  closer once, inference remembers every identity it has seen for the whole
  run: `res-loop` at n=1000 takes 284 KiB unmigrated and 307 KiB migrated
  against the baseline's 260 KiB, and `cursor` at n=1000 takes 609 KiB against
  452 KiB (+35%). None of it outlives the run.

## Ferret's own benchmarks

The benchmarks Ferret ships are a sample that was not written for this
investigation. 300 of the 707 were run: every benchmark that executes a
program. Left out are the 136 that only compile, and the 271 whose names end
in `_None` or `_Basic`, which repeat a query at the two lower optimization
levels.

8 interleaved rounds of 100 ms on `I0` (twice), `I0` with the empty-frame
check, `P1` and `P2`, behind the load gate: 160 blocks kept, 16 discarded and
repeated ([`bench-ferret-gate.txt`](experiments/results/bench-ferret-gate.txt)).

**What the prototypes cannot run.**

| Build | With samples | Missing | Why |
| --- | --- | --- | --- |
| `P1` | 288 | 12 | White-box benchmarks of internals it deletes |
| `P2` | 275 | 25 | The same 12; 12 benchmarks of encoder discovery, which it does not have; and 1 that fails, because it asserts that a resource its fixture returns is closed |

**Ten benchmarks are set apart.** `SessionCodecIterable` encodes a result of
1,024 items that an iterable yields while the encoder reads it. The baseline
and `P1` inspect every value during encoding to find closers. `P2` does not.

- In eight of the ten the items are closers. The baseline finds and closes
  them. On `P2` nothing registers them and nothing closes them. `P2` is 36%
  to 56% faster there, for not doing the work. This is not like for like.
- In the other two the items are integers, and there is nothing to find. `P2`
  is 25% and 36% faster. That is what discovery costs a result that holds no
  resource.

The totals below leave these ten out. With them, the geometric mean for `P2`
is −8.9%, and for `P1` −6.7%.

**The other 290**, by how long the benchmark takes on the baseline. Each cell
is the geometric mean against `I0`, then the number of benchmarks that are
significantly faster and slower:

| Duration on `I0` | Benchmarks | `I0` again | `I0` + check | `P1` | `P2` |
| --- | --- | --- | --- | --- | --- |
| Under 200 ns | 92 | −0.4%; 1, 1 | −1.2%; 25, 0 | −6.2%; 86, 1 | −4.8%; 84, 0 |
| 200 ns to 2 µs | 83 | −0.6%; 5, 0 | −0.4%; 4, 0 | −6.7%; 50, 0 | −7.1%; 49, 0 |
| 2 to 20 µs | 40 | −0.5%; 0, 0 | +0.1%; 0, 1 | −4.7%; 14, 1 | −5.7%; 18, 1 |
| 20 to 200 µs | 55 | −0.5%; 1, 1 | −0.4%; 2, 0 | −8.5%; 37, 0 | −11.3%; 37, 0 |
| Over 0.2 ms | 20 | −0.7%; 2, 0 | −0.6%; 1, 0 | −11.1%; 16, 0 | −12.1%; 16, 0 |
| **All** | **290** | **−0.5%; 9, 2** | **−0.6%; 32, 1** | **−6.9%; 203, 2** | **−7.2%; 204, 1** |

`P1` has samples for 278 of the 290 and `P2` for 265.

By package:

| Package | Benchmarks | `P1` | `P2` |
| --- | --- | --- | --- |
| `test/benchmarks` | 190 | −9.0%; 182, 0 | −8.7%; 180, 0 |
| `pkg/vm` | 54, 42 on the prototypes | −4.3%; 18, 2 | −5.3%; 22, 0 |
| `pkg/engine` | 34, 33 on `P2` | −0.9%; 2, 0 | −0.3%; 2, 1 |
| `pkg/engine/internal/session` | 12, none on `P2` | +0.4%; 1, 0 | |

What this says:

- **Noise floor.** The baseline against itself differs significantly in 11 of
  290 benchmarks, about what a 5% significance level produces by chance, and
  by −0.5% in the geometric mean. Single benchmarks differ by −5.6% to +6.5%.
- **Ferret's own benchmarks agree with the workloads written for this
  investigation**: 7% faster against 8% to 9% there, with seven benchmarks in
  ten significantly faster and almost none slower.
- **`P1` and `P2` are level.** Only under 200 ns is there a difference, and it
  goes to `P1`: 6.2% against 4.8%. That is the scope's cost per execution,
  seen from a second set of programs.
- **The empty-frame check is worth about 1% under 200 ns** on the baseline
  (25 of 92 significantly faster, none slower) and nothing above that. About
  one point of the prototypes' gain on the smallest programs is therefore not
  theirs.
- **The engine's benchmarks do not move.** They measure sessions, plans and
  output buffering, where time goes elsewhere.
- **Slower on `P2`:** one benchmark of 265, `BufferedOutput/1048576/Writer`,
  by 15% (18.6 µs to 21.4 µs, p = 0.050). Its own spread is ±19% to ±21%. It
  writes one megabyte through a buffer and executes no query. Not explained.
- **Slower on `P1`:** two benchmarks, by 0.7% each.
- **Memory.** Allocations per run on `P2` are the same as on the baseline in
  245 of the 275 benchmarks, fewer in 25 and more in 5. None of the 65
  benchmarks that allocate nothing on the baseline allocates on a prototype.
  A session run allocates three objects fewer (22 instead of 25). Four
  `WAITFOR` benchmarks allocate one or two objects more, 13 instead of 11 in
  the smallest: a run that registers a stream allocates the scope's list.
  They are still 8% to 38% faster. The fifth is a timeout benchmark whose
  count varies from run to run.

Full tables: [`benchstat-ferret.txt`](experiments/results/benchstat-ferret.txt);
the baseline against itself:
[`benchstat-ferret-aa.txt`](experiments/results/benchstat-ferret-aa.txt); the
failing benchmark:
[`bench-ferret-failures.txt`](experiments/results/bench-ferret-failures.txt).

## Mechanism costs

The mechanisms on their own, without Ferret, in
[`micro`](experiments/micro). Medians of 10 rounds behind the load gate: 10
blocks kept, none discarded
([`bench-micro-gate.txt`](experiments/results/bench-micro-gate.txt)). No
allocation in any row unless stated.

| Mechanism | Operation | Cost |
| --- | --- | --- |
| Slice used as a stack | register n and close all, n from 16 to 4,096 | 3.4 to 3.7 ns per resource |
| The same behind a mutex | the same | 11.5 to 11.8 ns per resource |
| Map keyed by identity | the same | 23 to 25 ns per resource |
| Handle table with generations | the same | 3.2 to 3.6 ns per resource |
| Slice used as a stack | acquire and release one, 0 or 256 others live | 5.5 to 5.7 ns |
| The same behind a mutex | acquire and release one | 23 ns |
| Map keyed by identity | acquire and release one | 40 ns |
| Register move, plain | copy one of 256 slots | 0.82 ns |
| Register move, reference-counted | the same, no slot holds a resource | 1.23 ns (+50%) |
| Register move, reference-counted | the same, one slot in ten holds a resource | 1.35 ns (+66%) |
| Use through a pointer and a closed flag | one check | 0.91 ns |
| Use through a handle table | one lookup and generation check | 0.92 ns |
| Context lookup, `context.WithValue` | scope found 0, 5 and 10 wrappers down | 3.7, 9.2 and 13.7 ns |
| Context lookup, context type of the VM | direct | 0.61 ns |
| `runtime.AddCleanup` | allocate an object and attach a cleanup | 194 ns, 88 B, 3 allocations |
| | allocate the object only | 9 ns, 64 B, 1 allocation |
| End an execution that registered nothing, then reopen | plain fields, no synchronization | 2.0 ns |
| | two atomic flags | 2.0 ns |
| | compare-and-swap | 4.6 ns |
| | mutex | 9.1 ns |

With a single resource the first four rows cost 7, 22, 57 and 8 ns.

What these say:

- A list is the cheapest structure, and a mutex roughly triples it. Both are
  far below the cost of any real `Close`.
- The identity map, which is what value tracking needs in order to recognize a
  value it has seen, costs twice the locked list.
- Reference counting adds half to two thirds to the cost of every register
  move, including the moves of values that are not resources.
- A handle table makes use-after-release checks no cheaper than a flag.
- Finding the scope through a context costs 4 to 14 ns per registration,
  depending on how many times the host wrapped the context. It is paid per
  acquisition, not per host call.
- A collector-driven cleanup costs about fifty times a list entry before it
  has released anything.
- Ending an execution that registered nothing costs the same with two
  atomic flags as with no synchronization at all: less than half of a
  compare-and-swap and less than a quarter of a mutex. This is the step that
  every execution pays, so it is the one that had to be free.

Raw: [`bench-micro-all.txt`](experiments/results/bench-micro-all.txt),
[`benchstat-micro.txt`](experiments/results/benchstat-micro.txt).

## GC cleanup latency

What a collector-driven release would do, measured with
`runtime.AddCleanup` on 1,000 objects that become unreachable at once:

| Process | Released |
| --- | --- |
| Idle | 0 of 1,000 after 200 ms |
| After one forced collection | All, 0.09 ms after the collection, which took 1.3 ms |
| Allocating unrelated memory | All, after 0.8 ms and 5 MiB of other allocation had triggered one collection |

- A cleanup runs only after a collection, and a collection happens only when
  something else allocates. A process that waits holds its resources.
- When a collection does happen, release is quick. The mechanism is not slow;
  it is unscheduled.

Raw: [`gc-cleanup.txt`](experiments/results/gc-cleanup.txt).

## Race detector

The cleanup matrix, including its debugging-session part, passes under the
race detector on all five builds with no race reported. So do the scope's
unit tests on `P2` and `PT`. They race registration, early release and
settlement over 20 rounds of 16,000 registrations and check that every closer
is closed exactly once. They also race the first registration against the
settlement of an empty scope 20,000 times, which is the case the two atomic
flags exist for.

Raw: [`race-p2.txt`](experiments/results/race-p2.txt) and its siblings.

## Ferret's own tests

`go test ./...` on each build. White-box tests of internals that a build
deletes do not compile and were removed first: 33 test and benchmark
functions on `P1` and `PT`, 35 on `P2`
([`pruned-tests.patch`](experiments/patches/pruned-tests.patch)).

| Build | Packages passing | Packages failing | Tests failing |
| --- | --- | --- | --- |
| `I0` | 84 | 0 | 0 |
| `P1` | 82 | 2 | 3 |
| `P2` | 78 | 6 | 38 |
| `PT` | 81 | 3 | 4 |

**`P1`: three.**

- Two assert the rule that `P1` deletes: a resource pushed into an array, or
  set on an object, must *not* be closed with the result. That rule is what
  makes the baseline leak in containers.
- One asserts the order in which the encoder's hooks and the cleanup
  interleave.

**`P2`: 38.**

| Tests | Why they fail | How that is known |
| --- | --- | --- |
| 36 | Nothing registers the fixture's resource. The fixture returns a closer and the test expects the runtime to find it | All 36 pass on `PT`, which is `P2` plus the two mechanisms that find closers: inference at register writes and discovery during encoding |
| 1 | It asserts the order in which the encoder's hooks and the cleanup interleave | It fails on every prototype |
| 1 | It compares the context a host function receives with the caller's, by identity | It fails on `P2` and `PT`, the two builds that wrap the context |

- Of the 36, 18 are in the four test files that exercise discovery during
  encoding. Those test a mechanism the design removes. The other 18 are
  spread over twelve files, and their fixtures need one call each.
- The context comparison is a behaviour change that a migration would have
  to announce.
- The 36 were not audited one by one. That they pass on `PT` shows what they
  depend on. It does not show that each assertion is one the design is right
  to drop.

**`PT`: four.** The three of `P1`, and the context comparison.

Raw, with the first message of every failing test:
[`ferret-tests-p1.txt`](experiments/results/ferret-tests-p1.txt),
[`ferret-tests-p2.txt`](experiments/results/ferret-tests-p2.txt),
[`ferret-tests-pt.txt`](experiments/results/ferret-tests-pt.txt).

## Failed and unfavourable results

Collected here so that they are not scattered.

### Results against the proposal

| Result | Section |
| --- | --- |
| `C1` fails on `P2` on every path: a module that registers a handle and also closes it directly gets a second `Close`. | [Cleanup matrix](#what-fails-on-the-prototype) |
| 38 of Ferret's own tests fail on `P2`, 4 on `PT`, 3 on `P1`. | [Ferret's own tests](#ferrets-own-tests) |
| An encoder panic in a debugging session leaks on every build, `P2` included. | [Debugging sessions](#debugging-sessions) |
| On programs of a few instructions `P1` is 2 to 7 ns faster than `P2`. | [Tiny programs](#tiny-programs) |
| On `RETURN 42`, `P2` gains nothing over the baseline, and `PT` is 2% to 4% slower. | [Tiny programs](#tiny-programs) |
| `PT` allocates 9% to 35% more bytes per run than the baseline once resources are involved. | [The transition build](#the-transition-build) |
| A migrated module is slower on `PT` than an unmigrated one. | [The transition build](#the-transition-build) |
| `P1` and `PT` are 8% to 28% slower than the baseline on the one workload where the baseline leaks everything. | [Resource-heavy executions](#resource-heavy-executions) |
| `udf-recursion` gains 3% on `P2` where the other builds gain 6%. | [Resource-free executions](#resource-free-executions) |
| One of Ferret's benchmarks fails on `P2`: it asserts that a resource its fixture returns is closed. | [Ferret's own benchmarks](#ferrets-own-benchmarks) |
| Eight of the ten largest gains of `P2` in Ferret's benchmarks are not like for like: the baseline closes resources there that `P2` leaves open, because nothing registers them. | [Ferret's own benchmarks](#ferrets-own-benchmarks) |
| Under 200 ns, over 92 of Ferret's benchmarks, `P2` gains 4.8% where `P1` gains 6.2%. | [Ferret's own benchmarks](#ferrets-own-benchmarks) |
| One of Ferret's benchmarks is 15% slower on `P2`, at the edge of significance. Not explained. | [Ferret's own benchmarks](#ferrets-own-benchmarks) |
| Four `WAITFOR` benchmarks allocate one or two objects more per run on `P2`. | [Ferret's own benchmarks](#ferrets-own-benchmarks) |
| About one point of the prototypes' gain on programs under 200 ns comes from a check that has nothing to do with resources and helps the baseline as much. | [Cost per execution](#cost-per-execution) |
| Without the six scenarios that need an API the baseline lacks, and with the three fixes that do not depend on the architecture, the baseline would be clean in 90 of 137 runs, not 82 of 149. | [Reading the totals fairly](#reading-the-totals-fairly) |
| Most of the speed of `P2` on resource-free executions is the removal of the baseline's tracking, which `P1` has too: 8.0% of the 9.3%. | [Resource-free executions](#resource-free-executions) |

### Defects of the prototype that the experiments did not find

- **No scope in debugging sessions.** 41 of 83 clean runs there, with 147 of
  149 on the other two paths. Found by Ferret's debugger tests while the
  transition build was being made. See
  [Debugging sessions](#debugging-sessions).
- **A cost on every execution.** One allocation and 23 ns per run, in
  programs that open nothing. Found by Ferret's own benchmarks. The workloads
  written for this investigation had no resource-free program shorter than
  0.19 ms and showed `P2` 9% faster throughout. See
  [Cost per execution](#cost-per-execution).

Both were present in every measurement made before the final batch. The
defects found earlier, and those still open, are listed in
[counterexamples.md](counterexamples.md#defects-found-in-the-prototype).

### Discarded measurements

Three batches were run before the one reported here, and one part of the
final batch was repeated. None of the discarded numbers is used.

| Batch | Ended | Why discarded |
| --- | --- | --- |
| 1 | Aborted in Ferret's benchmarks | One of Ferret's benchmarks asserts that a resource returned by its fixture is closed. On `P2` it is not, the benchmark fails, and the runner stopped. The runner now records failing benchmarks and goes on. `P2` was changed afterwards |
| 2 | Stopped | `P2` changed: the encoder's context did not carry the scope, and release by identity could panic |
| 3 | Stopped after the workloads and one round of Ferret's benchmarks | `P2` changed: the two defects above |
| Final batch, Ferret's benchmarks only | Stopped in the second round | Another process loaded the machine. The one complete round is not used either: its two baseline series differ by 4.2% (geometric mean over 707 benchmarks), all in one direction. The benchmarks were run again behind the load gate |

What the third batch showed, for comparison with the final one: on the
resource-free workloads `P1` and `P2` were 8% and 9% faster, as now. In its
one round of Ferret's benchmarks, `P2` was 11% slower than the baseline on
benchmarks under 200 ns.

### Things to know about the evidence

- **Some of Ferret's tests pass on `P2` without testing anything.** A test
  that asserts "this value is not closed" passes when its fixture registers
  nothing. The count of failing tests understates how many tests would need
  attention in a migration.
- **The planned control build was not made.** The plan called for the
  baseline with its tracker switched off, as a lower bound for resource-free
  executions. `P1` took that role: it removes the per-write tracking and
  keeps everything else. The diagnostic with the empty-frame check is the
  only other control.
- **`DOUBLE-CLOSE` counts calls, not damage.** The fake resources count every
  `Close`. A module whose `Close` is idempotent is not harmed by the second
  call.
- **Accumulation is by design, and it is measured.** A loop that opens a
  resource per iteration holds all of them until settlement on every build
  (`I11`: five iterations, five open; `P6`: three retries and a success, four
  open). `P2` adds a way to release early; it does not release on its own.

## Limitations

- One machine, one operating system, one architecture. The machine was
  shared with other work throughout; see
  [Environment and method](#environment-and-method).
- Every benchmark runs one execution at a time. Throughput with many
  executions in parallel was not measured. The scope is per execution and
  shares nothing between executions, so no contention is expected, but that
  is reasoning.
- Fake resources. Their `Close` costs nanoseconds. With real resources the
  bookkeeping differences measured here disappear into the cost of the
  resource; they matter for executions that hold none.
- The workloads are small programs written for this investigation. Ferret's
  own benchmark suite is the broader sample.
- 200 ms and 100 ms per sample is short. It was chosen to afford many
  interleaved rounds; the confidence intervals show what that buys.
- Differences of a few percent between builds can come from where the
  compiler and the linker happen to place code and data, not from what the
  code does. Two such effects were identified here, both around the copy of a
  call frame, and they were worth 3% to 7% on the programs they touched. The
  noise floor does not detect this, because it compares one binary with
  itself.
- The scenarios were written by the author of the proposal. See
  [counterexamples.md](counterexamples.md#threats-to-the-comparison).
- No `contrib` module was run.
- The VM's benchmark mode, a testing option that reuses one result object
  across runs, was measured for speed only. A registration that arrives from
  an earlier run after the object has been reused is not refused there; see
  [counterexamples.md](counterexamples.md#defects-found-in-the-prototype).

## Reproducing

Requirements: Go 1.27, `git`, and `benchstat` for the analysis.

```bash
cd docs/maintainers/architecture/own-x1/experiments
```

Every command below is run from that directory. `-work` names a scratch
directory outside the repository. `ALL` stands for `i0,p1,p2,pt,ptx`.

| Step | Command | Writes |
| --- | --- | --- |
| Record the environment | `go run ./cmd/ownx1 env` | `results/environment.txt` |
| Export the baseline, apply patches, build | `go run ./cmd/ownx1 -work DIR -impls ALL,i0g,p2d setup` | |
| Cleanup matrix, release order, cleanup latency | `go run ./cmd/ownx1 -work DIR -impls ALL,p2d matrix` | `results/matrix-*.txt` |
| Retained heap | `go run ./cmd/ownx1 -work DIR -impls ALL retention` | `results/retention-*.txt` |
| Race detector | `go run ./cmd/ownx1 -work DIR -impls ALL race` | `results/race-*.txt` |
| Workload benchmarks | `go run ./cmd/ownx1 -work DIR -impls ALL -rounds 10 -benchtime 200ms bench workloads` | `results/bench-workloads-*.txt` |
| Mechanism benchmarks | `go run ./cmd/ownx1 -work DIR -max-load 7 -rounds 10 -benchtime 200ms bench micro` | `results/bench-micro-all.txt` |
| Ferret's benchmarks | See below | `results/bench-ferret-*.txt` |
| Ferret's tests | `go run ./cmd/ownx1 -work DIR -impls i0,p1,p2,pt ferret-tests` | `results/ferret-tests-*.txt` |
| GC cleanup latency | `go run ./cmd/ownx1 gc` | `results/gc-cleanup.txt` |
| CPU profiles | `go run ./cmd/ownx1 -work DIR -impls i0,p1,p2 profile` | `results/profile-*.txt` |

Ferret's benchmarks, as reported here:

```bash
go run ./cmd/ownx1 -work DIR -max-load 7 -impls i0,i0g,p1,p2 -rounds 8 -benchtime 100ms -skip '^BenchmarkCompiler|_(None|Basic)$' bench ferret
```

Without `-skip` the same command runs all 707 benchmarks and takes about
12 minutes per round.

Without `-impls` the runner uses `i0,p1,p2`. `-max-load` is optional: it
makes a benchmark command wait for a quiet machine and repeat the blocks that
were disturbed. The whole batch takes about an hour and a half on a quiet
machine.

Analysis, from `results/`:

```bash
benchstat bench-workloads-i0.txt bench-workloads-i0-again.txt
```

```bash
benchstat bench-workloads-i0.txt bench-workloads-p1.txt bench-workloads-p2.txt bench-workloads-pt.txt bench-workloads-ptx.txt
```

```bash
benchstat bench-ferret-i0.txt bench-ferret-i0g.txt bench-ferret-p1.txt bench-ferret-p2.txt
```

Their output is stored as `results/benchstat-*.txt`.

To run a single scenario build by hand, for example the matrix on `P2`:

```bash
OWNX1_IMPL=p2 go test -modfile=DIR/mods/p2.mod -tags ownx1_explicit ./matrix/ -run TestMatrix -v
```

## Post-comparison

> Added after the independent assessment was committed. This section lists
> the builds, experiments and commands that were added for the comparison
> with the contemporary revision and for the study of rebuilding from the
> baseline. Their results are reported in [comparison.md](comparison.md) and
> [reconstruction.md](reconstruction.md), not here. Nothing above this
> heading was changed.

### Added builds

| Build | What it is |
| --- | --- |
| `I3` | The contemporary revision `6c656a22`, unpatched |
| `RC` | Reconstruction candidate: `P2` on the baseline, plus [`rc-fixes.patch`](experiments/patches/rc-fixes.patch) |
| `P2m` | The production part of `P2` made again for the contemporary revision: [`p2m-core.patch`](experiments/patches/p2m-core.patch) |

The prototype patches of the first commit are unchanged. `RC` applies them
and then its own patch.

### Added experiments

| Experiment | Source | Runs on |
| --- | --- | --- |
| Probes of the contemporary acquisition API, `M1` to `M3` and `MS1` to `MS13`, and of declared cursors, `OP7`, `OP8`, `OP11`, `OP12` | [`matrix/contemporary_test.go`](experiments/matrix/contemporary_test.go) | `I3`, `P2m` |
| Probes of operations that open or borrow an iterator, `OP1` to `OP6`, `OP9`, `OP10`, `OP13` to `OP16` | [`matrix/operation_test.go`](experiments/matrix/operation_test.go) | Every build |
| The scope, benchmarked in the shape of the contemporary ledger's benchmarks | [`scope`](experiments/scope) | Builds that have the scope |
| The contemporary revision's own benchmarks of its ledger and call contexts | `pkg/internal/ownership` and `pkg/runtime` at that revision | `I3` |

### Changes to the runner and the harness

- `-out DIR` selects where results are written. The results of the first
  commit stay in `results/`. Everything added later is in
  `results/contemporary/` and `results/reconstruction/`.
- Two benchmark suites were added: `bench scope` and `bench ownership`.
- The `matrix` command also runs the probes above and writes them to
  `matrix-extra-*.txt`, beside the release-order and latency lines.
- The first parameter of the experiments' host functions is now a type alias
  that the build tag `ownx1_i3` selects. On every build of the first commit
  it is `context.Context`, as before.
- `bench ferret` no longer stops when a package's tests do not compile on a
  build. It records the package in `bench-ferret-unbuilt.txt` and leaves it
  out for that build. `P2m` needs this: its patch deletes internals that the
  tests of `pkg/vm` and `pkg/engine/internal/session` reach into, and those
  tests were not adapted.

### What went wrong in this phase

- **The Ferret benchmark run has seven rounds, not eight.** Unrelated work
  loaded the machine during the eighth. The load gate discarded four blocks
  and then waited; the run was stopped by hand. The eighth-round blocks that
  had been kept for three of the four series are stored apart in
  [`bench-ferret-round8-partial.txt`](experiments/results/contemporary/bench-ferret-round8-partial.txt)
  and are in no analysis. Because the runner was stopped, it wrote no gate
  summary; [`bench-ferret-gate.txt`](experiments/results/contemporary/bench-ferret-gate.txt)
  was written by hand from its log.
- **The scope's benchmark was wrong at first.** It called a test helper
  inside the timed loop, and one figure was four times too high. It was
  corrected and run again; only the second run is stored.
- **A first version of `RC` was withdrawn.** It changed which iterators a
  traversal closes and failed seven more of Ferret's tests. Its record is
  [`rc-identity-rule-withdrawn.txt`](experiments/results/reconstruction/rc-identity-rule-withdrawn.txt).
  The files `matrix-*-rc.txt`, `race-rc.txt`, `retention-rc.txt` and
  `ferret-tests-rc.txt` are from the final version.
- **The probes of the December test scope were renamed after they ran.**
  They were first labelled `S1` to `S13`, which are also the numbers of
  attacks in [counterexamples.md](counterexamples.md). They are now `MS1` to
  `MS13`. The matrix was run again for `I3` and `P2m` with the new labels,
  three hours after the first run, and the stored `matrix-*-i3.txt` and
  `matrix-*-p2m.txt` are from that second run. Every verdict is the same in
  both runs. The release orders of `I3` differ between them, as they differ
  between any two runs of that build.
- **The low-level workloads run under `context.Background()`.** The
  contemporary revision avoids one allocation per execution under exactly
  that context, so these workloads understate its cost for small programs
  that call a host function. Ferret's own benchmarks do not have this
  property. [comparison.md](comparison.md#ferrets-own-benchmarks) reports
  both.

### Commands

`DIR` is the scratch directory, as above.

| Step | Command | Writes |
| --- | --- | --- |
| Export, patch, build | `go run ./cmd/ownx1 -work DIR -impls i3,rc,p2m setup` | |
| Matrix and probes, comparison | `go run ./cmd/ownx1 -work DIR -out results/contemporary -impls i0,p2,i3 matrix` | `results/contemporary/matrix-*.txt` |
| Matrix and probes, reconstruction | `go run ./cmd/ownx1 -work DIR -out results/reconstruction -impls p1,pt,rc,p2m matrix` | `results/reconstruction/matrix-*.txt` |
| Retained heap | `go run ./cmd/ownx1 -work DIR -out OUT -impls IMPLS retention` | `retention-*.txt` |
| Race detector | `go run ./cmd/ownx1 -work DIR -out OUT -impls IMPLS race` | `race-*.txt` |
| Ferret's tests | `go run ./cmd/ownx1 -work DIR -out results/reconstruction -impls rc,i3,p2m ferret-tests` | `ferret-tests-*.txt` |
| The ledger's own benchmarks | `go run ./cmd/ownx1 -work DIR -out results/contemporary -max-load 7 -impls i3 -rounds 10 -benchtime 200ms bench ownership` | `bench-ownership-i3.txt` |
| The scope's benchmarks | `go run ./cmd/ownx1 -work DIR -out results/contemporary -max-load 7 -impls p2 -rounds 10 -benchtime 200ms bench scope` | `bench-scope-p2.txt` |
| Workloads, comparison | `go run ./cmd/ownx1 -work DIR -out results/contemporary -max-load 7 -impls i0,p2,i3 -rounds 10 -benchtime 200ms bench workloads` | `bench-workloads-*.txt` |
| Ferret's benchmarks, comparison | `go run ./cmd/ownx1 -work DIR -out results/contemporary -max-load 7 -impls i0,p2,i3 -rounds 8 -benchtime 100ms -skip '^BenchmarkCompiler\|_(None\|Basic)$' bench ferret` | `bench-ferret-*.txt` |
| Workloads, reconstruction | `go run ./cmd/ownx1 -work DIR -out results/reconstruction -max-load 7 -impls i0,p2,rc,i3,p2m -rounds 10 -benchtime 200ms bench workloads` | `bench-workloads-*.txt` |
| Ferret's benchmarks, reconstruction | `go run ./cmd/ownx1 -work DIR -out results/reconstruction -max-load 7 -impls i0,p2,rc,i3,p2m -rounds 8 -benchtime 100ms -skip '^BenchmarkCompiler\|_(None\|Basic)$' bench ferret` | `bench-ferret-*.txt` |

`benchstat` output for each set is stored beside it as `benchstat-*.txt`.
The environment is the one in
[`environment.txt`](experiments/results/environment.txt): the same machine
and toolchain, on the same day.
