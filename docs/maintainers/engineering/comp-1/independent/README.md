# Compiler scaling after #1259

[Measurements](measurements.csv) · [Attribution and alternatives](diagnosis.md) ·
[Behavior checks](validation.md) · [Replay](replay.md)

**Implement a function-local cache for addition types first. Reset it on each fork.**
Main handles long argument lists efficiently. It still revisits every
prefix of a long addition during lowering. At 4,000 terms the
[scoped variant](cache.csv) cut warm compilation from 1,360 to 54 ms.
It also avoided [retaining every copy of a scope](diagnosis.md#alternatives-to-a-and-d)
while checking omitted `MATCH` arms. Keep
[#1089](https://github.com/MontFerret/ferret/issues/1089) open for this
work. The [stage measurements](diagnosis.md#does-1089-need-parser-work)
give no reason to change the grammar or replace the parser for either
reported workload.

| Change | Verdict on the contributed code | Production action |
| --- | --- | --- |
| A · Concatenation type cache | **Revise** | Give each function and fork its own cache. Keep the revision check and the tests for mutation and reuse of a single node. |
| B · Move interference | **Revise** | Keep #1259’s named helper. The closure raised peak memory on wide branches. Keep full interference for branching paths. |
| C · Liveness index and register pool | **Revise** | Keep #1259’s guarded pool with B. The original helper can hand out register 9 ahead of 3 after a sparse release. No FQL change surfaced. |
| D · Persistent constants | **Revise** | Pursue separately. Protect the write bound and keep the map and alias checks. Structural sharing paid off when many constants remained live. |
| All four | **Revise** | Split the work. Preserve the main fixes for B, C and the inherited wrong results. Evaluate D independently of the two issue workloads. |

## What was compared

[Jodes81’s measurements](https://github.com/MontFerret/ferret/issues/1089#issuecomment-8049733881)
describe a branch written with Claude Code. We treated the numbers as
hypotheses and checked all 18 files of
[the contributor’s commit](https://github.com/DabbleLabs-UK/ferret/commit/4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e)
against [its parent](https://github.com/MontFerret/ferret/commit/57927983c2074eeb133f5be4cee1cac598c99af2).
The base received only the benchmark patch. All five patches reproduced
tree `0d101f2f6cc272701c01b935415b7af7081081c5` before any instrumentation.
Each contrast used identical workload sources on every arm.

The [earlier evaluation](../README.md) supplied reusable workloads and
snapshot machinery via main. This run adds per-change ordinary costs,
removal tests, fresh profiles, five alternatives and direct comparisons
across [#1259](https://github.com/MontFerret/ferret/pull/1259).
[Main](https://github.com/MontFerret/ferret/commit/0566c89c75888673ded22505dcbf9aacc4c4d98d)
means `0566c89c` throughout. Its parent `8822c9f9` isolates the landed
version of B and C. Both include the [#1255 correction](https://github.com/MontFerret/ferret/pull/1255).

### The five supplied shapes

The native runs used an Apple M2 Max on AC power with Go 1.26.9 on
28 December 2026. See [host and resource limits](replay.md#measurement-conditions).
Values go from historical base to combined branch at 4,000 elements,
default Full. Each sample is a fresh process running just that leaf.
Cold measures its first compile. Warm follows one untimed compile with
the same fixed number of timed compiles on both arms. Compiler and source
construction are outside timing. Each regime has the stated number of
alternating pairs. Brackets show the middle half of process means.
Growth compares the warm medians at 4,000 and 2,000.

| Shape | Bytes | Pairs | Cold ms | Warm base ms [IQR] | Warm candidate ms [IQR] | Warm growth |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| ArithmeticChain | 16,014 | 6 | 1,413.48 → 92.40 | 1,367.87 [1,361.01, 1,375.19] | 53.79 [53.33, 54.35] | 3.88× → 2.02× |
| ArgumentList | 12,008 | 6 | 3,055.35 → 44.72 | 3,007.13 [2,989.60, 3,054.47] | 15.36 [14.08, 15.75] | 4.90× → 1.81× |
| AndChain | 44,012 | 6 | 5,715.19 → 192.72 | 5,164.85 [5,011.18, 5,272.83] | 155.90 [154.22, 157.03] | 3.99× → 2.09× |
| ConcatChain | 16,016 | 5 | 2,689.01 → 91.15 | 2,743.08 [2,673.07, 2,861.28] | 53.95 [52.93, 58.33] | 4.06× → 2.05× |
| ConditionalDeclarations | 129,798 | 3 | 12,897.54 → 305.69 | 12,667.52 [12,350.93, 12,729.31] | 272.10 [268.54, 280.06] | 4.11× → 2.06× |

The original `BenchmarkCompilerScaling` ran unchanged at 500,
1,000, 2,000 and 4,000 in the separate `supplied` screen. The repeated
measurements above use the matching `primary` fixtures so warm results
never depend on a single cold sample. The largest conditional-declaration
case is already 129,798 bytes in the supplied suite.

A separate Linux/arm64 container on the same Mac reproduced the direction
in all five warm and five cold pairs at 4,000. Warm medians in ms were
1,471 → 68 for arithmetic, 3,364 → 17 for arguments and 6,011 → 192 for
`AND`. Cold medians were 1,524 → 90, 3,325 → 44 and 6,184 → 222.
The contributor's machine and precise run protocol were unavailable.
These are two OS cohorts on one physical host.

## What still applies on main

The first two rows span the merge of B and C. Each later row starts from
the main pin **with** that merge and applies only the indicated change.
All are Full, warm, 4,000 elements.

| Change | Shape | Pairs | Warm ms | MiB per compile |
| --- | ---: | ---: | ---: | ---: |
| #1259 | ArgumentList | 6 | 2,986.22 → 15.57 | 1,601.30 → 16.85 |
| #1259 | VariadicCall | 6 | 2,985.27 → 16.44 | 1,602.64 → 18.24 |
| A | ArithmeticChain | 5 | 1,351.11 → 53.25 | 116.52 → 56.26 |
| A | LiteralAddition | 5 | 1,160.39 → 60.36 | 95.21 → 65.46 |
| A | ConcatChain | 5 | 2,671.55 → 53.14 | 177.43 → 56.14 |
| D | AndChain | 5 | 5,075.22 → 151.74 | 4,276.53 → 169.12 |
| A + D | ArithmeticChain | 5 | 1,360.58 → 53.27 | 116.52 → 55.72 |
| A + D | ArgumentList | 5 | 15.54 → 15.39 | 16.85 → 16.34 |
| A + D | AndChain | 5 | 5,133.47 → 153.52 | 4,276.81 → 169.12 |

The landed implementation replaces B's closure with a helper and
[guards C’s release queue](validation.md#component-checks).
The combined historical tree lacks both refinements. On main, adding
A and D together costs another 152 B and four allocations on `RETURN 1`.
On the 4,000-argument list it saves 0.51 MiB but adds about 5,000 allocations.
These rows use the original A. The [later comparison](diagnosis.md#alternatives-to-a-and-d)
measured the two repairs in a fresh set of processes.

## The cost on ordinary queries

Each entry is the median **paired** change in warm Full time, bytes and
allocations per compile. Negative means lower. The historical rows use
16 pairs against base. The last uses 12 pairs against the immediate
parent of #1259. See the [short expressions](diagnosis.md#three-short-expressions)
and [full table](measurements.csv) for the other queries, quartiles and cold runs.

| Arm | RETURN 1 | Concat | Capture | Mixed |
| --- | ---: | ---: | ---: | ---: |
| A | ≈0% / +8 / 0 | -18.0% / +298 / -569 | +0.2% / +407 / +2 | -1.6% / +2 / 0 |
| B | -1.1% / -208 / -4 | +0.4% / -192.5 / -2 | -0.2% / +542 / +5 | +0.4% / +15 / 0 |
| C | +1.3% / +520 / +5 | -1.4% / -385.5 / +2 | -0.5% / -3,106.5 / -7 | -0.7% / -4,005.5 / -14 |
| B+C | -1.9% / +312 / +1 | -1.4% / -576 / 0 | -0.1% / -2,577 / -2 | +1.7% / -3,996 / -14 |
| D | +1.1% / +144 / +4 | -1.3% / +135 / +9 | -0.2% / +349 / +38 | +1.7% / +729 / +87 |
| All | -0.7% / +464 / +5 | -17.5% / -143.5 / -560 | +0.4% / -1,821.5 / +38 | -1.6% / -3,257 / +73 |
| #1259 | -2.9% / +304 / 0 | -0.4% / -589.5 / -1 | -0.7% / -2,603.5 / -4 | +0.8% / -4,008 / -14 |

For `RETURN 1` the combined change took **14,542 → 15,006 B** (+3.19%)
and **259 → 264 allocations**, with median times of 17.70 and 17.58 µs.
All four byte changes add up on this query. The cold medians were
18.73 and 19.31 **ms**, with roughly 15 MB of allocation each. Startup
variation easily hides a few hundred bytes.

The [allocation profiles](ordinary-sites.csv) locate the changes.
On `RETURN 1` B saves 208 B in graph construction. C spends 144 B in
move folding and 376 B in renumbering. D spends 144 B in propagation.
A adds 8 B even without an operator to cache. A separate eight-pair
level check measured +8 B at None, +152 B at Basic and +464 B at Full.

On the short addition A spent another 384 B and saved four allocations.
D added 16 allocations on that query but saved 3,489 B on the short
branch. The full branch reduced warm time on addition, calls and branches
by 4.2%, 5.8% and 2.2%. A alone accelerated the existing concatenation
benchmark by 18%, saving 569 allocations even as total bytes rose slightly.

### Did the small slowdowns repeat?

We [retested 102 comparisons](confirmation.csv) in 36 rounds. Each
round timed the test arm and two fresh processes running the same
reference binary. We balanced all six orders. A slowdown had to
[persist against both references](replay.md#confirm-small-penalties)
without a consistent shift between them.

All four individual byte and allocation changes on `RETURN 1` repeated
exactly at the median, as did the combined +464 B and five allocations.
No individual or combined candidate slowdown met the time test.

For A on main the short addition went from +3.1% initially to +0.7% and +0.5%
against the two references. The middle halves ranged from −2.1% to +1.9%
and −1.9% to +1.8%. The extra 383 bytes persisted. A was faster on
concatenation in all 36 rounds, saving 17–18% at the median.
D’s initial +3.8% on concatenation became −0.4% and −0.7%.
The combined Basic `RETURN 1`
shift of +5.6% became +1.4% and +0.1%, with +1.3% between identical
binaries. Smaller time costs remain possible. D alone added 15
allocations on the short call and was about 1.2% slower against both
historical references, with both middle halves spanning zero.

All seven repeatable slowdowns in these 102 comparisons concerned the
[live-out alternative](diagnosis.md#alternatives-to-a-and-d). It lost
to D on five branch cases and to main by 9–10% at 125 and 250 live
parameters. On the shortest branch it performed like main. There D
saved about 3.4 KiB.

In [34 additional comparisons](cache-confirmation.csv), neither cache
repair showed a repeatable time penalty on the seven warm ordinary
queries against main. The scoped cache added 16 B and no allocations on
`RETURN 1`, 327 B with four fewer allocations on the short addition,
and 400 B and two allocations on capture. It saved 569 allocations and
17% of the time on concatenation. The two repeatable penalties were
for [256 omitted additions](diagnosis.md#alternatives-to-a-and-d)
against the original cache.

## Evidence and coverage

The [behavior comparison](validation.md) matched across revisions on
19,356 records per historical arm, including 8,096 executions. We
verified the nondeterministic label choices on the base. Eighteen IDs
produced incorrect results on **both** historical arms at Basic and Full.
Retaining #1255 removed every one. Current main and the follow-up
experiments agreed. The original corpus and method needed to
replay the contributor's 71,410 comparisons were unavailable.

All five contributor tests passed. The [focused suites](checks.csv)
passed on both revisions with Go 1.26.9 and 1.27.5, normally and under
`-race`, with the same 21 skips. `make verify-full` passed locally on
the intact candidate and separately on the report fixtures. Hosted
checks on the report exercise only main plus those fixtures and docs.

For the 2.0 release candidate, prioritize a scoped version of A.
A valid 16,014-byte addition still costs over a second to compile
on the main pin, even warm. The argument-list case no longer carries that cost.
D addresses a different family of inputs and can be evaluated separately.
The bounded parser probes establish no general size or depth limit.

For [#1082](https://github.com/MontFerret/ferret/issues/1082), keep the
small semantic cases and [binding test](../../../../../pkg/compiler/internal/concat_binding_test.go)
in normal testing. Use an explicit job for warm scaling at 256, 500
and 1,000 plus a fixed set of tagged
[ordinary controls](../../../../../test/benchmarks/bench_compiler_ordinary_test.go).
Keep [first compilation](https://github.com/MontFerret/ferret/issues/1092)
separate. Select the 4,000-element cases, profiles and wide inputs only
on a suitably provisioned host. This report changes no nightly selections,
thresholds or FQL behavior.
