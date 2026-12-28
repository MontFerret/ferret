# Compiler scaling and parser attribution

[Decisions and costs](README.md) · [Replay](replay.md) · [Validation](validation.md)

## Reconstructing the original issue

For the [Task 2 shapes](../../../architecture/parser-diagnostics-review.md#task-2-implementation-outcome),
4,095 literals and 5,458 arguments yield exactly 16 KiB. We retained
the existing 5,460-argument point too. `Open` appends a dangling ` +`
or drops the final `)`. The table shows five paired warm samples per
arm, three for `BranchHeavy`. MiB counts cumulative allocation per
compile. Time excludes execution.

| Control | n | Bytes | Warm ms | MiB per compile |
| --- | ---: | ---: | ---: | ---: |
| LiteralAddition | 4,095 | 16,384 | 1,220.01 → 62.73 | 97.00 → 65.73 |
| LiteralAdditionOpen | 4,095 | 16,386 | 44.90 → 44.72 | 47.34 → 47.34 |
| SumArguments | 5,458 | 16,384 | 5,779.35 → 18.23 | 2,428.88 → 21.30 |
| SumArgumentsOpen | 5,458 | 16,383 | 7.04 → 6.31 | 5.20 → 5.20 |
| VariadicCall | 4,000 | 22,904 | 2,981.01 → 16.61 | 1,602.63 → 17.73 |
| LiteralConcat | 4,000 | 24,004 | 2,159.74 → 47.92 | 108.03 → 47.77 |
| BranchHeavy | 1,000 | 48,689 | 797.95 → 119.91 | 617.35 → 124.75 |

On the base, a malformed ending removed most of the cost of both
16 KiB cases. The ordered variadic fixture
also improved, so the result extends beyond identical literal arguments.
The execution checks use instrumented functions for `F`, `SUM` and
`ARGS`. They establish actual call count and argument order independently
of the compile-only benchmark.

## Which change removes which cost?

Warm Full medians in ms from five fresh pairs per cell. Each row starts
again from the historical base. The last column is allocated MiB per
compile at 4,000.

| Shape | Arm | 32 ms | 256 ms | 4,000 ms | 4,000 MiB/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| ArithmeticChain | A | 0.671 → 0.579 | 9.126 → 4.038 | 1,337.15 → 52.51 | 116.1 → 55.8 |
| ArgumentList | B | 0.403 → 0.310 | 9.706 → 4.688 | 2,966.41 → 530.78 | 1,601.2 → 470.6 |
| ArgumentList | C | 0.402 → 0.328 | 9.452 → 6.716 | 2,984.50 → 2,464.20 | 1,601.3 → 1,147.5 |
| ArgumentList | BC | 0.389 → 0.247 | 9.508 → 1.351 | 2,977.39 → 15.84 | 1,601.2 → 16.9 |
| AndChain | D | 1.768 → 1.402 | 31.028 → 9.889 | 4,936.77 → 151.53 | 4,277.3 → 169.5 |
| ConcatChain | A | 0.751 → 0.567 | 14.046 → 3.999 | 2,653.43 → 51.97 | 177.0 → 55.7 |
| ConcatChain | BC | 0.756 → 0.757 | 14.164 → 14.177 | 2,683.49 → 2,664.21 | 177.0 → 177.6 |

* **A** eliminates repeated type walks over overlapping prefixes. It
  works even at None. With B, C and D left in place, removing A took
  arithmetic from 54 to 1,392 ms and string addition from 54 to 2,741 ms.
* **B** builds just the move edges needed for linear control flow.
  **C** indexes future register mentions and reuses free registers in
  order. Only Full pays for coalescing. Without B the full candidate
  took 2,462 ms on the argument list. Without C it took 548 ms. Adding
  both fixes the two successive bottlenecks. They barely touch string
  chains.
* **D** shares unchanged constants between blocks. The cost appears
  at Basic. Removing D alone took `AND` from 155 to 5,211 ms.

| At 4,000 | None ms | Basic ms | Full ms |
| --- | ---: | ---: | ---: |
| ArithmeticChain | 1,375.71 → 47.01 | 1,376.24 → 51.25 | 1,367.87 → 53.79 |
| ArgumentList | 9.61 → 8.75 | 12.43 → 12.10 | 3,007.13 → 15.36 |
| AndChain | 75.81 → 76.44 | 5,106.46 → 127.51 | 5,164.85 → 155.90 |

The rows above use five warm pairs at None and Basic and six at Full
for each 4,000-element headline. All arms use the requested level.
[Independent behavior checks](validation.md) also cover debug compilation,
which forces None.

## Three short expressions

These [controls](../../../../../test/benchmarks/bench_compiler_ordinary_test.go)
use the same comparisons and units as the
[ordinary queries](README.md#the-cost-on-ordinary-queries). Each entry
gives the median paired change in warm Full time, bytes and allocations.

| Arm | Add | Call | Branch |
| --- | ---: | ---: | ---: |
| A | +0.9% / +384 / -4 | -0.4% / +7.5 / 0 | +0.5% / +8 / 0 |
| B | -2.7% / -1,192 / -26 | -0.9% / -816 / -9 | -0.6% / -1 / 0 |
| C | -2.6% / -1,224 / +3 | -5.3% / -1,272 / +3 | -2.3% / -848.5 / -2 |
| B+C | -5.7% / -2,416 / -23 | -6.8% / -2,088 / -6 | -0.2% / -851 / -2 |
| D | +0.4% / +263 / +16 | +1.1% / +319.5 / +15 | -3.2% / -3,489 / +5 |
| All | -4.2% / -1,768.5 / -11 | -5.8% / -1,760 / +9 | -2.2% / -4,330 / +3 |
| #1259 | -3.8% / -2,464.5 / -25 | -5.5% / -2,111 / -8 | -1.4% / -848.5 / -2 |

The combined change reduced both time and bytes on all three.
On the short call, B and C together saved 2,088 B. D added about 320 B
and 15 allocations. D reduced bytes on the short branch by 3,489 B
but added five allocations there.

## Peak resident memory and B

On the 500-variable branch case, B alone raised peak RSS against base
in 8/8 cold and 7/8 warm processes. Median paired increases were 10.3%
and 11.6%. The graph-selection closure captures the CFG and liveness
variables, so the old sets can remain reachable while replacements
are built. We changed only the two graph-selection files to the
[#1259 helper](../../../../../pkg/compiler/internal/optimization/interference.go).

| Comparison | Cold RSS MiB | Warm RSS MiB | Warm paired change |
| --- | ---: | ---: | ---: |
| B → helper | 361 → 324 | 374 → 334 | −11.4% |
| All → all with helper | 364 → 312 | 370 → 338 | −9.1% |
| #1259 parent → main | 327 → 295 | 331 → 346 | +1.8% |

The helper reduced RSS in all 32 direct pairs. The paired median
compile-time shift was below 1% in magnitude in each group. The landed
B+C comparison includes other edits. Its warm RSS rose in six pairs
(middle half +0.4% to +5.1%) and its cold median paired change was
−3.3%. Keep the helper and track wide programs separately. See the
[per-process high-water measurements](peaks.csv) and
[procedure](replay.md#check-peak-memory-on-wide-branches).

## Alternatives to A and D

**A.** When a literal `MATCH` selects one arm, the compiler still
[checks the omitted non-scalar expressions](../../../../../pkg/compiler/internal/expr_match_compiler.go)
in isolation. Each gets a
[copy of the visible bindings](../../../../../pkg/compiler/internal/core/symbols.go).
A stores a pointer to that table in every cached operator fact. With
`n` names and `n` omitted arms containing `x0 + 1`, this kept `n²` copied
bindings reachable through lowering. The [counts](fork-lifetime.csv)
rose from 1,024 at 32 to 262,144 at 512 on A, the whole branch and A
on main. The unmodified compilers kept none across that boundary.
This is retention within one compilation.

Bypassing the cache below a 32-token span (`mainCut`) saved
376 B on the short add and 410 B on the capture query against A, but
added 56 allocations on the existing concatenation benchmark. It
shifted warm time on 4,000-term arithmetic by +0.2% in six direct
pairs. The cutoff still retained 65,536 copied bindings with 256
omitted arms of 17 additions each.

We [tested two repairs](replay.md#check-cache-lifetime). `mainOne`
discards the map whenever the table changes. It kept only the last
omitted table. `mainScope` puts the map on the
[function context](../../../../../pkg/compiler/internal/context.go),
clears it on fork and checks the binding revision. The owning function
fixes the identity of the symbol table. No omitted table survived.

In [eight balanced rounds](cache.csv) on main the scoped variant
preserved the speedup. Time is per compile. The RSS rows show peak
memory of the entire process. A warm process at 512 includes one
untimed compile and two timed ones.

| Query and metric | Main | A | Last table | Per function |
| --- | ---: | ---: | ---: | ---: |
| Arithmetic 4,000, cold ms | 1,406.98 | 94.25 | 92.15 | 92.86 |
| Arithmetic 4,000, warm ms | 1,360.43 | 53.20 | 53.25 | 53.57 |
| Omitted additions 512, warm ms | 35.10 | 32.58 | 35.05 | 35.32 |
| Same, allocated MiB per warm compile | 54.06 | 54.14 | 54.22 | 54.23 |
| Same, cold peak MiB | 41.12 | 71.99 | 41.31 | 41.04 |
| Same, warm peak MiB | 41.94 | 121.96 | 41.99 | 42.34 |
| Omitted reads 512, warm peak MiB | 35.91 | 36.06 | 35.97 | 36.25 |
| Omitted long additions 256, warm peak MiB | 52.55 | 107.48 | 52.30 | 52.36 |

With 512 omitted additions, A ran faster warm. The middle half of the
peak RSS readings was 117–129 MiB for A and 42–43 MiB for `mainScope`.
Cumulative allocations alone would hide that difference. The scoped
variant created a separate map per arm and cost about 176 KiB and
1,026 allocations per warm compile over main. Its median paired time change was −0.07%
against main and +9.7% against A. The last-table approach had similar
costs and kept a copied scope. Prefer the per-function lifetime.

At 256 omitted additions, `mainScope` was 7.3% slower than A against
both references in [36 confirmation rounds](cache-confirmation.csv).
It added about 46 KiB and 500 allocations against A. `mainOne` also
lost 7–8%. Against main the eight-round paired medians were +0.5%
and +1.1% respectively, with both middle halves spanning zero.

The difference was [sensitive to garbage collection](cache-gc.csv).
In eight new rounds at 256 and 512, the scoped variant ran 8.0% and
8.5% slower than A with normal collection. With automatic collection
disabled the gaps were below 0.1% in magnitude, at the expense of
about 152 and 218 MiB peak RSS on both arms. Separate traces at
256 showed 13–15 automatic collections per process for A and 27–28
for `mainScope`. Replacing each addition with a read gave 22–23 on
both arms. Every trace also had three forced collections. Use the
normal setting when deciding whether the memory cost is worthwhile.

**D.** In [eight balanced rounds](retention.csv) on main we compared
structural sharing against two cheaper edits to the flat-map pass.
For more than 64 blocks, `mainLive` computed liveness and trimmed each outgoing
map. `mainLast` used a last-use index on forward edges only and fell
back to main on any back edge. The block cutoff is experimental.
Values below are warm Full ms per compile.

| Query | n | Main | D | Live out | Last use |
| --- | ---: | ---: | ---: | ---: | ---: |
| AND | 4,000 | 5,113.42 | 152.64 | 163.60 | 149.34 |
| Conditional declarations | 1,000 | 763.04 | 63.38 | 62.89 | 61.03 |
| Branch heavy | 1,000 | 756.25 | 117.02 | 116.87 | 111.50 |
| AND in a loop | 1,000 | 49.61 | 48.15 | 52.81 | 49.64 |
| Live parameters | 500 | 1,098.95 | 1,024.92 | 1,202.79 | 1,017.65 |
| Live constants | 500 | 409.01 | 33.06 | 384.34 | 208.04 |

The 32-line last-use edit was competitive on forward chains. The
backward analysis took an extra 152 MiB on the wide parameter case.
Changing only the initializers from `@p` to `1` left **constants** live
across the branches. Neither trimming scheme could cheaply discard them.
At 500, D allocated 33.5 MiB against 346.5 on main, 403.3 with live-out
filtering and 187.8 with last-use filtering. From 250 to 500, D took
1.98× the time versus 3.19× for last use. This is the strongest reason
to carry the 287-line radix table. The loop control showed little gain
for D. These timings establish no general loop speedup.

## Does #1089 need parser work?

**No for the reported arithmetic and argument chains.** With 4,000
terms, the arithmetic chain made 15,999,999 calls to
`inferConcatAtomType` on the base and 11,997 on the candidate. The
argument list spent 2,444 ms building interference, 151 ms folding
moves and 369 ms renumbering on the base. The `AND` case took two
constant-propagation sweeps over a CFG with 11,999 blocks on both arms.
Changing the cost per block explains the gain there.

These are [instrumented warm medians](stages.csv) in ms at 4,000.
Lexing prefills the tokens. Prediction is **inside** parsing. Frontend
covers semantic setup and analysis before statement lowering. Lowering
can also do semantic work. The last column covers only the named pass.

| Shape | Lex | Parse | Prediction | Frontend | Lower | Relevant pass |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| Arithmetic | 2.7 → 2.2 | 40.4 → 39.9 | 35.3 → 35.8 | 0.6 → 0.5 | 1,444 → 4.4 | Coalescing 2.0 → 2.5 |
| Arguments | 1.1 → 2.1 | 5.4 → 8.2 | 1.7 → 2.4 | 0.5 → 0.5 | 0.7 → 0.7 | Coalescing 2,962 → 3.1 |
| AND | 5.1 → 3.2 | 96.4 → 63.8 | 82.1 → 49.8 | 1.5 → 1.4 | 5.0 → 8.4 | Propagation 4,893 → 29.1 |

Doubling 2,000 to 4,000 roughly doubled base parse time for arithmetic
(20.8 → 40.4 ms) and arguments (2.8 → 5.4 ms). Disabling tree
construction gave 36.8 and 7.3 ms at 4,000. This perturbs the parser
and can cost more. Subtraction would give a misleading estimate of tree
cost. On the malformed controls at 2,000, neither lowering nor optimization
ran. `Analyze` would include semantic work on a valid input.

### CPU and allocation cross-check

These are shares of the sampled stacks, at 2,000 elements except
`CallStatements` at 256. Each sample counts once under the
[attribution rules](replay.md#profiles-and-stage-attribution).
The argument rows combine graph building, move folding and renumbering.

| Shape and work | Linux CPU | macOS allocated bytes | macOS allocated objects |
| --- | ---: | ---: | ---: |
| Arithmetic, concat analysis | 90.9% → 1.9% | 35.9% → 1.4% | 75.1% → 0.5% |
| Literal addition, concat analysis | 88.1% → 3.9% | 19.4% → 1.0% | 58.6% → 0.3% |
| Arguments, coalescing steps | 98.2% → 15.1% | 98.3% → 19.3% | 61.0% → 19.5% |
| SUM, coalescing steps | 98.9% → 12.6% | 98.3% → 19.2% | 59.1% → 17.3% |
| AND, propagation | 86.2% → 20.5% | 94.0% → 20.4% | 19.6% → 18.7% |
| Call statements, prediction | 95.5% → 97.1% | 99.0% → 99.1% | 99.1% → 99.2% |

The [macOS profiles](profiles.csv) also show those three costs dominating
the base CPU samples (60%, 74% and 64%). On the faster candidate,
runtime OS stacks including `kevent` and `madvise` accounted for 79–85%
on the same shapes. The [Linux CPU profiles](linux-cpu.csv) give a second
view. On the candidate, prediction accounts for 69% of arithmetic CPU.
The time profile changed because the prefix walks disappeared. Prediction
itself still took about 35–36 ms on the Mac at 4,000. Its remaining
share does not explain the original scaling.

### Limits outside the two issue shapes

* **Live across branches.** At 500 variables across 500 branches the
  complete candidate still took 1,033 ms warm and allocated 1,152 MiB.
  Doubling from 250 took 3.58× the time. Coalescing alone took 641 ms in
  the probe. Branching control flow still needs full interference.
* **Repeated calls.** 500 `LET v... = F(...)` statements took 558 → 560 ms
  warm. The candidate spent 540 ms in prediction, even though
  the calls use only one argument each. Disabling the tree left 534 ms
  of parse time.
* **Nesting.** At 128 pairs of parentheses the candidate took 380 ms and
  312 MiB cold versus 0.91 ms and 0.68 MiB warm. Warm time grew 2.86×
  from 64. The cold stage probe spent 368 ms in prediction. Three pairs
  at each point leave longer-run growth uncertain.

These bounded probes do not determine a safe depth, behavior at larger
widths, or a fix for prediction. Keep the parser questions separate under
[#1075](https://github.com/MontFerret/ferret/issues/1075).
