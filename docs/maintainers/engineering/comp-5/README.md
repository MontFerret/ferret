# COMP.5 · Compiler scaling coverage

[Replay the checks](replay.md) · [Original investigation](../comp-1/independent/README.md) · [Nightly monitoring](../workflow.md#nightly-monitoring-and-on-demand-diagnostics)

**Hold [#1089](https://github.com/MontFerret/ferret/issues/1089) open.**
The [qualification review](#after-merge) covers six warm series.
Hosted screening and accepted references remain to be verified.

| #1089 acceptance criterion | Evidence and decision |
| --- | --- |
| Reproduce scaling and isolate the cause | **Met.** [COMP.1 stage probes and profiles](../comp-1/independent/diagnosis.md#does-1089-need-parser-work) separate prediction, lowering and optimization. [Matched malformed inputs](#causes-and-release-impact) stop before the expensive stages. |
| Cover the fixes and measure their effect | **Met.** [Execution checks](#behavior) cover results, calls, order and errors. [Historical comparisons](#detection) isolate [#1259](https://github.com/MontFerret/ferret/pull/1259) and [#1262](https://github.com/MontFerret/ferret/pull/1262) against their respective parents. |
| Document remaining limits and release impact | **Met.** [RC assessment](#causes-and-release-impact) bounds the claim to the measured shapes. |
| Include these workloads in regular compiler regression monitoring | **Pending.** The nightly collected all [six warm leaves](#monitored-series). [Follow-up](#after-merge) requires a fresh comparison and resolution of missing baselines. |

## Monitored series

[BenchmarkCompilerScalingWarm](../../../../test/benchmarks/bench_compiler_scaling_test.go)
uses the [COMP.1 builders](../../../../test/internal/compilerscaling/sources.go).
The compiler and source are constructed once per leaf. One successful
untimed compilation of that source checks effective Full and warms prediction.
Only `Compile` and its error check run inside `b.Loop`. Source length is
`src-B`. The monitor compares `ns/op`, `B/op` and `allocs/op`.

Measurements below used Go 1.26.9 on an Apple M2 Max (darwin/arm64,
12 logical CPUs, 96 GiB, AC power), `GOMAXPROCS=1`, `GOGC=100` and
`CGO_ENABLED=0`. Runs were serial, with first position alternating
between arms. All timings are local observations. Brackets give the
inclusive 25th and 75th percentiles, with medians outside the brackets.

Prefix each suffix with `BenchmarkCompilerScalingWarm/`. This **fixed-work**
comparison used the same test files on main at `5f0b36bf` and on the PR.
Each cell summarizes ten fresh processes per arm and size, with one
untimed compile and ten timed compiles per process.

| Selector suffix | src-B | Main ms/op | PR ms/op | B/op, main → PR | allocs/op, main → PR |
| --- | ---: | ---: | ---: | ---: | ---: |
| `LiteralAddition/n=256/Full` | 1028 | 4.59 [4.47, 4.85] | 4.65 [4.44, 5.07] | 4,174,211 → 4,174,191.5 | 51,591 → 51,591 |
| `LiteralAddition/n=500/Full` | 2004 | 8.89 [8.73, 9.27] | 9.21 [8.89, 9.71] | 8,346,646 → 8,346,668 | 100,936 → 100,936 |
| `LiteralAddition/n=1000/Full` | 4004 | 17.86 [17.23, 19.34] | 17.76 [17.24, 18.17] | 16,970,679 → 16,970,652.5 | 202,026.5 → 202,026 |
| `SumArguments/n=256/Full` | 778 | 1.22 [1.21, 1.35] | 1.26 [1.23, 1.27] | 1,094,676.5 → 1,094,654 | 10,581 → 10,581 |
| `SumArguments/n=500/Full` | 1510 | 2.20 [2.17, 2.26] | 2.31 [2.25, 2.39] | 1,962,512.5 → 1,962,507.5 | 20,120 → 20,120 |
| `SumArguments/n=1000/Full` | 3010 | 4.34 [4.23, 4.59] | 4.42 [4.23, 4.52] | 4,165,773 → 4,165,781 | 39,707 → 39,707 |

From 500 to 1,000 elements, the ratio of time medians on main and
the PR was 2.01× and 1.93× for addition, 1.97× and 1.91× for `SUM`.
On both arms, bytes and allocation counts grew 2.03× and 2.00× for
addition, 2.12× and 1.97× for `SUM`. The compiler is identical.
None of the six timing comparisons reached p < 0.05 in `benchstat`
(the smallest p was 0.19).

## Behavior

On [the base](https://github.com/MontFerret/ferret/commit/5f0b36bf43fa45ef32795a96bf9c4659f4877839)
and this change, all 95 configured COMP.1 inputs matched byte for byte.
The [semantic fixtures](../../../../test/integration/compiler/compiler_scaling_semantics_test.go)
passed all 60 selected cases at 256, 500 and 1,000, plus 28 at 4,000,
on each revision. Modes were None, Basic, Full and debug (effective None).
Literal addition returned `n` without calls. `SUM` received exactly `n`
integer ones in one call and returned `n`. `VariadicCall` passed the
integers 1 through `n` in order. Both `Open` controls produced syntax
diagnostics. At 4,000 we also checked `ArithmeticChain` and `ArgumentList`.
The same 60 selected cases passed on each of the four historical revisions.

The [snapshot harness](../../../../test/integration/compiler/compiler_snapshot_test.go)
gave identical program, result, call and diagnostic records on both sides
for all seven shapes at four sizes and four modes (112 records). Its file
corpus at seed 1089 and generated count 6 matched across 3,660 records.
The focused checks also cover [move interference](../../../../pkg/compiler/internal/optimization/interference_test.go),
[liveness](../../../../pkg/compiler/internal/optimization/live_after_test.go),
[register reuse](../../../../pkg/compiler/internal/optimization/register_pool_test.go),
[cache invalidation and fork isolation](../../../../pkg/compiler/internal/concat_binding_test.go),
[subquery mutation](../../../../test/integration/vm/vm_concat_type_cache_test.go)
and [evaluation order](../../../../test/integration/compiler/compiler_evaluation_order_test.go).

## Detection

Each drill used two prebuilt binaries with identical benchmark and builder
files. The fixed revision was the reference and its parent simulated the
regression. Each arm supplied five fresh processes, each running all six
leaves at the scheduled `1s` duration. The same-binary control used
`5f0b36bf` twice, with distinct local IDs for the same tree so the monitor
would actually compare them.

All six rows remained unqualified under the submitted policy. We then
qualified only this family in a temporary policy in memory and provided
only a local previous reference. The [screen](../../../../tools/benchmonitor/analysis.go)
used the default 10% warning, 25% significant increase and one-unit floor
with a distribution-free test at p < 0.05. The [confirmation](../../../../tools/benchmonitor/confirmation.go)
ran 16 alternating pairs of fresh processes per requested selector at
`1s`, sharing the measurements across requested metrics. It applied a
one-sided sign test and Holm correction within each drill. No accepted
baseline entered either comparison.

All **15 requested checks confirmed**. The parent was worse in all 16
pairs for each check. The table gives parent median divided by fixed
median at 256, 500 and 1,000 elements, in that order.

| Fix and parent → fixed commit | Workload | ns/op | B/op | allocs/op | Holm p |
| --- | --- | --- | --- | --- | ---: |
| [#1259](https://github.com/MontFerret/ferret/pull/1259) · `8822c9f9` → `0566c89c` | SumArguments | 8.96× / 16.81× / 38.69× | 7.39× / 14.50× / 26.11× | 1.49× / 1.55× / 1.69× | 0.0001373 |
| [#1262](https://github.com/MontFerret/ferret/pull/1262) · `8e0b64da` → `5f0b36bf` | LiteralAddition | 2.06× / 3.19× / 5.48× | No confirmation requested | 1.63× / 2.23× / 3.47× | 0.0000916 |

At 1,000 elements the paired medians fell from 152.82 to 3.95 ms for
`SUM` and from 89.60 to 16.36 ms for addition. Each requested screen
had p = 0.00794. Addition bytes at 1,000 reached only the warning
threshold (+10.81% on the parent). Neither unaffected shape nor the
same-binary control requested confirmation. Replaying all 192 process
outputs reproduced the monitor state. A separate calculation agreed on
the medians, sign tests and corrected probabilities.

Repeating the ten-process, ten-iteration growth study on the respective
parent and fixed revisions isolated the improvement in scaling. These
ratios divide the median at 1,000 by the median at 500. For each metric
the arrow goes from before to after the fix.

| Fix | Time growth | Bytes growth | Allocation count growth |
| --- | ---: | ---: | ---: |
| #1259 · SumArguments | 4.49× → 1.92× | 3.82× → 2.12× | 2.16× → 1.97× |
| #1262 · LiteralAddition | 3.33× → 2.01× | 2.15× → 2.03× | 3.11× → 2.00× |

## Cost and reliability

Five fresh [Make](../../../../Makefile) runs each produced exactly six
distinct leaves with positive iterations and all four metrics. The pinned
[chart action](../../../../.github/workflows/benchmark-suite.yml) processed
the combined output locally, retaining all 30 chart names including the
six `src-B` series. The relative interquartile range for `ns/op` was
0.34–4.32% across the six leaves. Five samples suffice for the screen
but give no finite two-sided 95% nonparametric median interval.

Each row below used five alternating pairs with warm Go build caches.
The unmodified base had no matching benchmark or inventory test. These
empty selections are controls for invocation cost only. Times and peak
resident set sizes are medians. The deltas are medians of paired
differences. We used wall time and Darwin `wait4` maximum RSS per
invocation. Peaks include build tools when invoked and are not additive.

| Invocation | Wall seconds, base → PR | Added seconds | Peak MiB, base → PR | Added MiB |
| --- | ---: | ---: | ---: | ---: |
| Filtered integration Make target, `1s` | 0.98 → 8.20 | 7.22 | 332.5 → 334.7 | 0.5 |
| Prebuilt family, `1s` | 0.01 → 7.17 | 7.16 | 14.5 → 35.6 | 21.0 |
| Inventory test alone | 0.58 → 1.66 | 1.08 | 163.0 → 330.6 | 167.6 |
| Prebuilt family, `1x` | 0.01 → 0.14 | 0.13 | 14.5 → 32.5 | 17.9 |

The five filtered Make pairs added **36.07 seconds** in total. The
prebuilt runs isolate the family from the cost of linking a test binary.
If the screen requests confirmation after qualification, each selector
adds 32 process launches. In these drills that took 39–41 seconds per
selector from creation of the first sample file to the last result.
Hosted scheduling, build caches and runner CPUs can change both costs.

The inventory test builds the benchmark package via Make. With a new,
empty Go build cache per invocation and dependencies already downloaded,
three alternating pairs took 22.14 seconds on the base and 44.16 seconds
on the PR. Peak RSS was 291.7 and 625.2 MiB. The paired median increases
were **21.89 seconds and 333.1 MiB**. These are isolated test costs.
Other tests in the same CI job can populate the cache first.

Host contention matters most for the smaller inputs. In a separate run
with median system idle near zero during screening, the 256-term timing
comparison was noisy (p = 0.095). Its allocation count still confirmed,
as did all other requested checks (14 total, none on the control). In
the primary screen, median system idle was 70%. All five timing samples
for that leaf on the fixed revision (4.11–4.59 ms) were below all five
on its parent (8.83–9.68 ms). The two runs were analyzed separately.
We retained the slowest parent observation in the ensuing 16 pairs
(27.11 ms). The other endpoint of its range, 8.81 ms, still exceeded
the fixed maximum of 5.04 ms.

The [inventory test](../../../../tools/benchmonitor/compiler_scaling_test.go)
uses one timed compile per leaf and no elapsed-time threshold. Removing,
duplicating or skipping a leaf, returning no results, dropping the byte
metric, changing input size or optimization level and failing either
compilation all failed the check in disposable copies. Separately, an
instrumented `3x` run observed exactly four compiles per leaf on the
expected source. The same check caught missing and doubled warmups.

## Monitoring compatibility

The [policy](../../../../.github/benchmark-policy.json) assigns `phase=warm`
and the shared source file only to this family. The unfiltered integration
inventory at `1x` grew from 608 to 614 leaves. Existing metric keys and all
455 existing integration family fingerprints matched. Changing `SUM` to
`AVG` in a disposable builder changed only the new fingerprint. Removing
the warm phase also changed it. The respective digest prefixes were
`ee42f0223356` (as submitted), `7a97b1fc4ac5` (builder edit) and
`b7d726906867` (no phase). The method checks agreed on Go 1.26.0,
1.26.9 and 1.27.2. Each Go version has its own environment cohort.

With the [Pages state at 34013415](https://github.com/MontFerret/ferret/tree/34013415a8b5e62f1ce6a72472137ce88a862d6d/dev/bench/monitor/v1),
the monitor returned the same decisions for 468 qualified and 140
unqualified integration series, including 43 [#1092](https://github.com/MontFerret/ferret/issues/1092)
exceptions. All 170 unit family fingerprints and decisions for the
1,467 unit series in run [52248507521-1](https://github.com/MontFerret/ferret/actions/runs/52248507521)
also matched. The comparison left 548 integration and 1,399 unit accepted
references intact. The epoch, thresholds, cohorts, workflows,
[performance holds](../perf-1/README.md) and findings are unchanged.

## Causes and release impact

The [archived probes](../comp-1/independent/stages.csv) compare the
historical base with the combined experimental branch. In the warm stage
measurements with tree building enabled, doubling from
2,000 to 4,000 terms grew parsing from 20.7 to 42.7 ms on the old literal
chain. Inference calls grew from 3,999,999 to 15,999,999 as lowering
revisited prefixes. Lowering took 307 and 1,239 ms respectively.
On `SUM`, parsing went from 2.7 to 5.5 ms and register
coalescing from 595 to 2,970 ms. Neither malformed control reached lowering
at 2,000. [Linux profiles](../comp-1/independent/linux-cpu.csv) attributed
88.1% of the old literal-chain CPU samples to concatenation analysis and
98.9% of the old `SUM` samples to coalescing at 2,000. The
[allocation profiles](../comp-1/independent/profiles.csv) attribute 58.6%
of the old literal chain’s allocated objects to concatenation analysis and
98.3% of the old `SUM` allocated bytes to the coalescing steps. The
[regression drills](#detection) isolate the two fixes as merged.

First compilation remains distinct. Six pairs per size on the PR each
ran one leaf per fresh process at `1x`. Cold used the opt-in compiler
harness. Warm used the monitored benchmark. At 1,000 elements the cold
and warm medians were 49.82 and 19.66 ms for addition, 30.86 and 5.32 ms
for `SUM`. These totals include the whole compile. Subtracting them
would not isolate prediction.

### Opt-in checks at 4,000 elements

The [original harness](../../../../test/integration/compiler/compiler_scaling_bench_test.go)
ran six pairs per shape and regime at Full. One fresh process ran one
leaf, timing one cold compile or three warm compiles. Times are median
ms/op with interquartile width in parentheses. The open forms measured
the expected syntax error.

| 4,000 elements | Cold main | Cold PR | Warm main | Warm PR | Warm PR MiB/op | Warm PR allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `LiteralAddition` | 115.52 (3.48) | 115.41 (6.63) | 86.00 (4.61) | 85.64 (9.35) | 65.33 | 808,471.5 |
| `LiteralAdditionOpen` | 93.35 (4.75) | 92.47 (4.46) | 57.77 (5.59) | 60.43 (3.64) | 46.26 | 604,403 |
| `ArithmeticChain` | 111.00 (9.38) | 108.86 (7.62) | 76.05 (2.98) | 75.55 (3.76) | 56.14 | 728,289 |
| `SumArguments` | 45.39 (2.95) | 47.30 (1.76) | 18.70 (1.04) | 17.19 (0.43) | 16.85 | 157,060.5 |
| `SumArgumentsOpen` | 19.56 (2.11) | 18.53 (1.04) | 4.73 (0.20) | 4.90 (0.48) | 3.83 | 68,698 |
| `ArgumentList` | 46.49 (3.27) | 46.82 (1.94) | 17.10 (0.45) | 18.81 (1.88) | 16.85 | 157,060.5 |

In separate matched blocks, the same protocol on the **immediate parents
and fixes** gave the following medians. Compare within each block. Even
`5f0b36bf` varied between blocks as host load changed.

| Fix | Shape | Cold ms, before → after | Warm ms, before → after |
| --- | --- | ---: | ---: |
| #1259 | SumArguments | 3,447.18 → 39.88 | 3,345.30 → 16.29 |
| | ArgumentList | 3,423.15 → 39.99 | 3,345.09 → 16.10 |
| | SumArgumentsOpen | 17.37 → 17.21 | 4.24 → 4.33 |
| #1262 | LiteralAddition | 1,279.76 → 94.52 | 1,254.98 → 67.92 |
| | ArithmeticChain | 1,534.03 → 90.91 | 1,490.30 → 61.20 |
| | LiteralAdditionOpen | 76.52 → 75.07 | 49.10 → 49.41 |

Warm `SUM` fell from 1,601.27 to 16.85 MiB allocated per compile.
Warm literal addition fell from 8.80 million to 0.81 million allocations
per compile. Neither malformed input showed the valid inputs’ large change.

We investigated the +9.99% warm `ArgumentList` gap between main and the
PR. Each side was faster in three of six pairs. In a separate 16-pair
check at ten timed compiles per process the medians were 15.58 and
15.66 ms (+0.47%, `benchstat` p = 0.809). The same check on `SumArguments`
gave 15.56 and 15.73 ms (+1.09%, p = 0.491). The initial gap did not
reproduce.

### RC assessment

For the 2.0 RC, both reported cases have measured fixes without changing
syntax, associativity, diagnostics or evaluation order. The inference cache
depends on stable bindings. Branching programs can still need full
interference. [Wide live sets, repeated calls and deep nesting](../comp-1/independent/diagnosis.md#limits-outside-the-two-issue-shapes)
remain expensive. These samples establish no safe depth or general
complexity bound. The evidence supports no parser change for these two
cases. COMP.4, the wider [performance suite](https://github.com/MontFerret/ferret/issues/1082)
and the general cold-start investigation remain separate.

## After merge

**December 30, 2026 · COMP.5a.** The first complete nightly after
[#1263](https://github.com/MontFerret/ferret/pull/1263) was
[run 52703344314, attempt 1](https://github.com/MontFerret/ferret/actions/runs/52703344314)
on `ff58195c`. All five integration samples contained 614 leaves.
The [replay](replay.md#hosted-qualification) matched all 30 warm observations
to the [published data](https://github.com/MontFerret/ferret/commit/ea64120f46ab7389ee5632ac3ace2cf7e810c060)
and chart. The original report listed all six as unqualified.

The [policy](../../../../.github/benchmark-policy.json) qualifies only those
six names with their recorded method. In replay, eligible integration
series rose from 468 to 474. Only 468 had a compatible previous reference
at publication. All 1,467 unit decisions stayed the same.

The timing range divided by the median was 0.57–3.79% per leaf. The first
sample was slowest for the two larger `SUM` cases. We kept every sample.
Allocation counts were constant per leaf. [Component D](../comp-4/README.md)
landed later in [#1266](https://github.com/MontFerret/ferret/pull/1266)
at `d07c4a3a`. It changed the optimizer and preserved the warm method.
Keep the pre-D measurement so compiler effects remain visible.

1. Check the first fresh [nightly](https://github.com/MontFerret/ferret/actions/workflows/benchmark-nightly.yml)
   using this policy and a compatible previous measurement at a different
   SHA. Verify all 18 comparisons. For quiet results, replay the exact
   inputs against the pre-publication state and reconcile the coverage
   counts. A cached publication makes no fresh previous comparisons.
2. Qualification creates no accepted baseline. At publication this
   [cohort](../benchmark-cohorts.md) had 548 accepted entries and none for
   these six. Recheck before requesting a separate [protected reset](../workflow.md#accepted-baseline-maintenance)
   of only the missing entries. Use `52703344314-1` if still compatible
   and chosen by the maintainer. Leave `suite` empty. Use
   `integration:github.com/MontFerret/ferret/v2/test/benchmarks#BenchmarkCompilerScalingWarm`
   only if all six are missing. Otherwise name individual missing leaves
   or skip maintenance if none remain. Verify the preview and audit preserve
   existing references and pending evidence before reassessing closure.
