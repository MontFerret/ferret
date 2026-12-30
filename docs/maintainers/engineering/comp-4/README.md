# COMP.4 · Sharing constant propagation state

**ACCEPT component D.** The table preserves the observed folding
decisions and program behavior, scales better when constants survive
branches and adds a small fixed cost to the shortest queries.
The next step is maintainer review of the draft PR.

At 500 live constants, D cut median warm Full compile time by a factor of
11.0 on Go 1.26.9 and 10.0 on Go 1.27.5. The same branches improved much
less when all 500 variables started from `@p`. This distinction matters because
the first program needs all 500 facts after the branches. Dropping
constants that are no longer live cannot explain its result.

The [replay](replay.md) covers the checks and measurement protocol.
This evaluation covers component D alone. The separate hosted gate
for #1089, performance holds and baselines remain in place.

## What changed

The [optimizer](../../../../pkg/compiler/internal/optimization/pass_constant_propagation.go)
now keeps one [persistent table](../../../../pkg/compiler/internal/optimization/const_state.go)
per block input and output. It sizes all tables from one scan of the CFG.
The same operand classifier supplies definitions before each fold. The
pass reuses its two temporary use and definition slices and one working
table across blocks. This bounds the extra cost of sizing on short queries.
No folding rule, pass order, iteration limit or register classification
changed. The [snapshot contract](../../architecture/overview.md#constant-propagation)
covers sharing, deletion and non-reflexive values.

The base was `b9777458a3820eaa859772c873de59002ddb2ce8` (#1263). The measured
production revision was `9d25d77a27b174417a90861943e77887b99d245b`.
It carries forward component D from Jodes81's
[contribution](https://github.com/DabbleLabs-UK/ferret/commit/4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e)
through `f2028393`, `0d6539b6` and `443dff73`, including the range fix.
The added optimizer tests and this report do not enter the timed binaries.
Subsequent Go edits only changed file organization and spacing. On both
Go versions the [code generation check](replay.md#check-the-measured-code)
matched every nonempty optimizer function's instructions and relocations
on Linux/amd64, Linux/386 and Darwin/arm64.

## Same decisions and emitted programs

- **Snapshots.** Both formats matched byte for byte across 4,903 cases
  in None, Basic, Full and debug. Each file had 19,612 unique ID/mode
  pairs, 9,288 accepted programs, 10,324 records with diagnostics and
  8,224 executions. Bytecode validation had zero failures. The four run
  errors were the expected failure that stops evaluation in each mode.
  The 19 scaling selections also matched across all modes, including
  display label names, results and zero host calls.
- **Folds.** In a separate build, the original map implementation ran
  alongside the table for each Basic and Full input. The 4,644 pass
  invocations agreed at all 4,478,984 instruction visits, including
  117,244 rewrites. All 3,744,846 visited definitions fit. Both passes
  agreed on changed inputs and outputs at every sweep.
- **Register classifier.** A separate copy of the base classifier agreed
  with both the fresh and reused collectors on 256,000 opcode and operand
  combinations. The 19 scaling inputs traced in Basic and Full added
  389,504 instruction visits and 68,776 identical rewrites. At 500
  variables each compiler folded 2,000 instructions with constants
  and zero with `@p`, in each optimizing mode.
- **Persistence.** The [unit model](../../../../pkg/compiler/internal/optimization/const_state_test.go)
  covers 500 seeds. The independent seven-map comparison completed
  37,800 edits and 2,910,600 lookups through `MaxInt`. Five isolated
  faults each failed the intended test, including the write of 42 to
  r16 overwriting 7 in r0 with a one-digit table.
- **Convergence.** With and without back edges at nine register limits,
  finite constants converged in two sweeps. Injected NaN reached the
  test-only limit of 32 sweeps on **both** compilers. This inherited
  behavior remains. The 28 FQL numeric checks agreed on results and
  error phases, with no non-finite constants emitted.
- **Suites.** Go 1.26.9 and 1.27.5 passed the 13 affected compiler,
  optimizer and VM packages normally and under the race detector,
  including shared-compiler concurrency. Each run kept the same 21
  existing skips on both sides. They cover nested and distinct loops,
  syntax errors, array comparisons and the oversized object snapshot
  hint. All 124 evaluation-order cases, the
  43 #1255 cases, 68 default scaling cases and 180 long and malformed
  controls passed without skips. The candidate passed `make fmt`,
  `make verify-full` (including lint) and both `make compile-32bit` runs.
  Local Linux/386 execution on both lines covered the optimizer,
  seven-map model, #1255 branch regression, evaluation order and default
  scaling cases. Hosted execution remains a separate check.

### Check against the later parser change

After the comparison base was pinned, #1261 changed parameter parsing.
Applying the same three changed parser files from `ff58195c` to each
side gave 360 executions and 32 diagnostics across 98 new queries in four
modes. The raw files differed in 19 records with display labels enabled.
Only the name for PC 7 varied between `assignment.end` and
`loop.1.1.body`. The existing [emitter](../../../../pkg/compiler/internal/core/emitter.go)
iterates a map and retains one name per address. Repeating each affected
case 128 times on each side reproduced **both** original records on
each compiler. Jump targets, instructions, results and other metadata
agreed. The original outputs were retained. This check is separate
from the pinned corpus.

## Keeping facts across branches

Only the initializers differ between `LiveConstants` and
`LiveAcrossBranches`. After the last branch, the program reads every
variable into a separate local before returning `s0`. Both compilers
returned `1` with literal initializers and `7` with `@p` without any
host calls. The loop control returned `[true,true]` with zero calls.

Each arrow gives the base and then D. The last column gives the
median change within pairs. Time and allocation refer to one compile.
Peak RSS covers the entire process.

| Go | Warm Full | ms/op | MiB/op | Peak MiB | Paired time |
| --- | --- | ---: | ---: | ---: | ---: |
| 1.26.9 | LiveConstants 500 | 913.3 → 83.1 | 353.1 → 33.3 | 384.7 → 42.7 | −90.2% |
| 1.26.9 | LiveAcrossBranches 500 | 2,352.3 → 2,141.9 | 1,214.3 → 1,152.2 | 315.4 → 319.7 | −8.6% |
| 1.26.9 | AndChain 4,000 | 10,250.7 → 479.4 | 4,298.2 → 167.7 | 4,995.3 → 76.2 | −95.5% |
| 1.27.5 | LiveConstants 500 | 860.3 → 85.8 | 352.9 → 33.3 | 393.0 → 42.6 | −90.0% |
| 1.27.5 | LiveAcrossBranches 500 | 2,462.8 → 2,160.7 | 1,214.3 → 1,152.2 | 315.0 → 308.7 | −9.5% |
| 1.27.5 | AndChain 4,000 | 9,785.8 → 492.8 | 4,298.2 → 167.7 | 5,030.3 → 76.6 | −95.3% |

D was faster in all 12 pairs for each of the two headline inputs on
each Go version. The paired time changes for 500 live constants had
interquartile ranges of −91.2% to −89.9% on Go 1.26.9 and −90.4% to
−89.4% on Go 1.27.5. With `@p` the pass has fewer facts to share.
It saved about 5% of all bytes allocated there, compared with 91% for
constants.

### Growth and optimization level

The following warm Full ratios divide the larger size by the smaller
size on each side. For both shapes, D roughly doubles allocated bytes
as input doubles. At the largest sizes the map needed almost four
times as many bytes.

| Input | Size | 1.26 time | 1.26 bytes | 1.27 time | 1.27 bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| AndChain | 500 → 1,000 | 3.38 → 2.10 | 3.56 → 2.02 | 3.53 → 2.04 | 3.56 → 2.02 |
| AndChain | 1,000 → 2,000 | 4.20 → 2.06 | 3.82 → 2.10 | 3.68 → 2.04 | 3.82 → 2.10 |
| AndChain | 2,000 → 4,000 | 3.42 → 2.40 | 3.90 → 2.03 | 3.64 → 2.60 | 3.90 → 2.03 |
| LiveConstants | 125 → 250 | 2.98 → 1.86 | 3.46 → 2.04 | 2.78 → 2.26 | 3.46 → 2.04 |
| LiveConstants | 250 → 500 | 3.83 → 1.93 | 3.73 → 2.00 | 3.47 → 1.90 | 3.73 → 2.00 |

The effect starts at Basic. None skips this pass. Across the None
controls the largest absolute median paired change in allocation
was 316 B/op. The timing screen flagged None for 500 live constants
on Go 1.26.9. That difference did not repeat against both references
in the follow-up.

| Warm Go 1.26.9, ms/op | None | Basic | Full |
| --- | ---: | ---: | ---: |
| LiveConstants 500 | 61.9 → 63.4 | 838.5 → 80.6 | 913.3 → 83.1 |
| LiveAcrossBranches 500 | 60.5 → 65.5 | 557.7 → 421.4 | 2,352.3 → 2,141.9 |
| AndChain 4,000 | 235.1 → 241.5 | 10,273.7 → 372.3 | 10,250.7 → 479.4 |

### Cold starts, joins and loops

Cold includes the first compilation in a fresh process. Most of the
savings from sharing survive a cold start. Loops with few retained facts
benefit less. See [all sizes and quartiles](measurements.csv) for both
regimes and the second Go line.

| Full, Go 1.26.9 | Cold ms/op | Warm ms/op | Warm MiB/op | Warm peak MiB |
| --- | ---: | ---: | ---: | ---: |
| LiveConstants 500 | 1,385.9 → 167.9 | 913.3 → 83.1 | 353.1 → 33.3 | 384.7 → 42.7 |
| LiveAcrossBranches 500 | 2,662.1 → 2,584.4 | 2,352.3 → 2,141.9 | 1,214.3 → 1,152.2 | 315.4 → 319.7 |
| AndChain 4,000 | 14,221.1 → 547.1 | 10,250.7 → 479.4 | 4,298.2 → 167.7 | 4,995.3 → 76.2 |
| ConditionalDeclarations 1,000 | 2,330.2 → 252.8 | 1,565.0 → 186.9 | 576.5 → 68.7 | 619.6 → 49.9 |
| BranchHeavy 1,000 | 2,350.2 → 403.3 | 1,683.0 → 346.2 | 616.9 → 124.2 | 640.2 → 65.9 |
| LoopAnd 1,000 | 229.3 → 206.5 | 134.3 → 129.5 | 48.1 → 47.2 | 41.5 → 41.8 |

## Where the work went

[Pass probes](stages.csv) used separate Full builds with Go 1.26.9.
Both compilers visited the same CFGs and took two sweeps on all ten
inputs. The table below gives warm median time in constant propagation
alone, with nine compiles per side across three matched process pairs.
Work counts came from one additional compile per side.

| Input | Blocks | Pass ms, base → D | Base entries copied | Base entries scanned at joins | D nodes copied on write | D value pairs compared at joins |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| AndChain 4,000 | 11,999 | 10,088.8 → 66.7 | 48,043,986 | 48,059,982 | 60,796 | 25,514 |
| LiveConstants 500 | 1,502 | 810.9 → 8.7 | 3,752,500 | 3,752,500 | 8,868 | 10,328 |
| LiveAcrossBranches 500 | 1,502 | 133.9 → 1.9 | 751,500 | 751,500 | 2,796 | 0 |
| LoopAnd 1,000 | 3,002 | 10.3 → 8.3 | 5,994 | 7,998 | 2,166 | 4 |

The base first scans the first predecessor's entries, then copies each
surviving entry into the working map. D shares the input and copies up
to 16 slots per node on a changed path. Node copies exclude fresh nodes
and partial intersections. A pointer shortcut can skip an entire subtree,
including on the self-comparison of the first predecessor. At 500 live
constants those shortcuts skipped 4,993,672 fact visits at joins across
the two sweeps. Counts include repeated visits to the same facts.

In separate allocation profiles the pass accounted for about
4,165.6 → 33.4 MiB on the long chain and 322.8 → 4.3 MiB on the
500 live constants. On the base, `copyState` and `meetPreds` together
accounted for 4,153.4 MiB and 320.6 MiB respectively. The measurements
support less copying as the cause of the gain. The compiler still
visits the same blocks and makes the same folds.

### Why the parameter case is different

With 500 variables initialized from `@p`, warm Full peak RSS rose from
315.4 to 319.7 MiB on Go 1.26.9 and fell from 315.0 to 308.7 MiB on
1.27.5. Neither change repeated consistently in the
[balanced trials](peaks.csv).
The warm Go 1.26.9 median paired changes were −2.7% and −2.2% against
the two references. Neither cold comparison nor the additional
2,000-term malformed addition case showed a consistent peak increase.

On both versions, separate heap probes put constant propagation at
63.8 → 1.6 MiB allocated per warm compile. Register coalescing still
allocated about 694 MiB per compile and dominated the measured pass
times. That pass is unchanged. The difference between cumulative
allocation and peak RSS matters here. On Go 1.26.9, unforced median
heap allocation just after propagation was 77.9 → 205.5 MiB. The
base typically collected garbage during this pass and D did not.
With an explicit collection immediately after the pass in separate
processes, median live heap was 2.80 → 2.73 MiB on Go 1.26.9 and
2.81 → 2.81 MiB on Go 1.27.5. The higher uncollected heap alone does
not show that the compiler retained more live objects.

## Ordinary queries

Warm medians use microseconds. Each delta cell gives the median paired
difference on Go 1.26.9 followed by the difference on Go 1.27.5.
Cold starts and all quartiles are in [measurements.csv](measurements.csv).

| Query | 1.26 µs/op | 1.27 µs/op | Δ B/op | Δ allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Trivial | 38.9 → 39.4 | 36.2 → 40.3 | +80.0 / +80.0 | −1 / −1 |
| Add | 162.9 → 183.3 | 175.7 → 184.1 | −143.0 / −144.5 | −24 / −24 |
| Call | 112.7 → 114.3 | 107.2 → 118.7 | −167.5 / −168.0 | −20 / −20 |
| Branch | 321.5 → 285.1 | 318.9 → 289.4 | −4,391.0 / −4,392.5 | −73 / −73 |
| Concat | 839.0 → 783.8 | 789.8 → 810.9 | +24.5 / +29.0 | −4 / −4 |
| Capture | 7,978.5 → 8,189.6 | 7,677.4 → 7,337.5 | −1,097.0 / −1,088.0 | −81 / −81 |
| Mixed | 955.6 → 1,044.9 | 1,027.9 → 934.9 | −1,686.5 / −1,688.0 | −133 / −133 |

For `RETURN 1` the base used 14,862 B/op and 259 allocations on
Go 1.26.9. D used 14,942 B/op and 258 allocations. The separate
allocation profiles on that query attributed 51,048 → 53,592 bytes
to constant propagation over 32 compiles including warm-up. The
16-slot leaves and their headers cost 672 bytes per compile over two
sweeps. This replaces allocations for maps and reduces temporary
storage for definitions. The net pass increase was 79.5 bytes per
compile in the profiles.

The extra 80 bytes are about 0.54% of the whole compile. A special
representation for a handful of facts would require a second path
for publication, mutation and joins. Keeping one representation
avoids that complexity. Concat also cost a few more bytes, with
four fewer allocations. Both the short call and the mixed query
saved bytes and allocations.

None of the [33 follow-ups](confirmation.csv) met the slowdown rule
below. Short timings varied substantially. Warm Trivial was 1.8%
and 7.6% slower by median against the two Go 1.26.9 references.
Their paired interquartile ranges were −6.8% to +17.3% and −12.5%
to +15.5%. Go 1.27.5 showed +5.9% and +3.7%, also with both ranges
spanning zero. Small time penalties remain possible. The two runs of
the same base binary differed by a median 13.3% on Go 1.26.9 Mixed.

## Earlier compiler improvements

The table shows warm Full at 4,000 terms on Go 1.26.9. The last two
columns give the 4,000/2,000 ratios. The two `Open` cases check malformed
inputs. D retained the allocation growth of #1259 and #1262.

| Input | ms/op | MiB/op | Time ratio | Byte ratio |
| --- | ---: | ---: | ---: | ---: |
| ArithmeticChain | 154.5 → 148.6 | 56.14 → 55.32 | 2.22 → 1.98 | 2.02 → 2.02 |
| LiteralAddition | 179.3 → 167.1 | 65.33 → 63.76 | 2.15 → 2.04 | 2.00 → 2.00 |
| ConcatChain | 148.5 → 146.1 | 56.01 → 55.24 | 1.94 → 2.04 | 2.02 → 2.02 |
| LiteralConcat | 140.2 → 137.9 | 47.65 → 47.65 | 2.22 → 2.03 | 2.01 → 2.01 |
| ArgumentList | 40.5 → 39.6 | 16.85 → 16.00 | 2.20 → 1.98 | 2.05 → 2.05 |
| SumArguments | 39.9 → 40.6 | 16.85 → 16.00 | 1.93 → 2.24 | 2.05 → 2.05 |
| VariadicCall | 45.3 → 39.7 | 18.24 → 17.39 | 2.22 → 2.12 | 2.05 → 2.05 |
| LiteralAdditionOpen | 125.1 → 116.6 | 46.26 → 46.26 | 2.12 → 2.29 | 2.01 → 2.01 |
| SumArgumentsOpen | 10.5 → 10.2 | 3.83 → 3.83 | 2.30 → 1.70 | 2.10 → 2.10 |

The six [COMP.5 series](../comp-5/README.md) use the existing
`test/benchmarks` definitions for literal additions and SUM arguments
at 256, 500 and 1,000. Across both Go lines, paired allocation savings
were 2.39–2.42% for addition and 4.93–5.22% for SUM. Each series
on each Go version had its own 36-triple comparison. None showed a
consistent time penalty against both references.

## Reading the measurements

The [replay](replay.md) gives the selectors and build instructions.
These results come from a fresh Linux/amd64 Cloud run on an Intel Xeon
Platinum 8573C with four CPUs of quota, 16 GiB of memory and no swap.
Go 1.26.9 covered the full matrix. Go 1.27.5 repeated both headline
shapes, the parameter control, all ordinary queries and the six monitored
series. Both sides used the same test-only fixtures and build settings.
The test binaries ran with `-test.cpu=1`, `GOGC=100`, a 12 GiB Go soft
memory limit and a four-minute test timeout. The driver would stop a
process after 180 seconds, at 12 GiB RSS or with less than 2 GiB
available once RSS reached 1 GiB.

- [Measurements](measurements.csv) gives 12 alternating pairs per row,
  one fresh process per arm. Cold times the first compile. Warm times
  `ops` compiles after one untimed compile. Columns `base` and `new`
  give medians with linearly interpolated quartiles for ns/op, B/op,
  allocs/op and whole-process peak RSS in bytes. RSS includes startup
  and warm-up. Allocated bytes count all allocations per timed compile.
- `pct` is the paired time change in percent, relative to the base.
  `first` and `last` split its median by when the base ran. `slower`
  counts candidate losses. Deltas are median paired differences.
  [Growth](growth.csv) divides each median at n by its median at n/2.
- [Confirmation](confirmation.csv) uses 36 fresh triples per selection
  in all six orders. T is the candidate. R and S are independent runs
  of the identical base binary. A slowdown requires positive lower
  quartiles and positive medians for both orders against both references,
  with no consistent direction for S against R. The same test applies
  separately to [peak RSS](peaks.csv). These are descriptive checks
  on this host. They set no performance threshold.

The primary run completed all 1,968 pairs, 1,188 timing triples and
180 peak-memory triples. Six disturbed pairs and one triple of each
kind were saved separately and repeated in full. No process hit a
resource stop. The largest accepted matrix peak was 5,519.6 MiB and
the longest matrix process ran for 47.8 s. The independent reduction
checked all 8,190 process intervals, including separate diagnostics
and retries, for overlap. Monitoring reconnected to the same job.

Before timing, the initial Cloud checkout had only the six changed
production files. Two optimizer test builds could not find the map
reader moved to a test file. Supplying both candidate tests in the
test overlays fixed those builds. Binary hashes were unchanged. The
76 scaling records matched the original Mac files byte for byte.
All four compiler binaries also passed the 24 live-constant and loop
checks apiece before each Linux comparison.

### Peak memory control

An earlier Linux run used the same eight benchmark binaries. Its launcher
gave 3,222 of 3,936 measured processes an identical peak of 73.8 MiB.
The driver’s own resident pages set a floor when starting a child.
With a driver holding 96 MiB, separate 8, 32 and 64 MiB allocation
controls all reported 106.25 MiB. Forking from a small launcher
instead measured 8.5, 32.5 and 64.5 MiB. Independent samples of
`VmRSS` were within 0.06 MiB.

All published measurement rows come from a complete rerun with the
checked launcher. The earlier run is a separate cross-check. Warm Full
on Go 1.26.9 took 911.1 → 106.0 ms for 500 live constants and
11,390.7 → 503.3 ms for 4,000 terms. None of its 16 timing selections
showed a consistent slowdown in 36 balanced triples per selection.

### Separate Mac run

The original M2 Max run (darwin/arm64, 96 GiB) stopped during an idle
check when other activity prevented stable timing. It retained 1,662
valid pairs, 106 disturbed groups and nine preflight interruptions.
Ten rounds covered every row. There were 22 more pairs in round 11.
Using only the ten complete rounds, warm Full on Go 1.26.9 went from
426.0 to 34.2 ms at 500 live constants, 1,136.9 to 1,064.9 ms with
`@p` and 5,424.4 to 161.2 ms on 4,000 terms. The Linux tables use
only the fresh Cloud runs.
