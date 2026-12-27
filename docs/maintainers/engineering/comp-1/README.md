# COMP.1 · Compiler scaling changes proposed for #1089

**27 December 2026** · [Base `57927983`](https://github.com/MontFerret/ferret/commit/57927983c2074eeb133f5be4cee1cac598c99af2) · [Proposed commit `4e61a179`](https://github.com/DabbleLabs-UK/ferret/commit/4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e) by [Jodes81](https://github.com/Jodes81) · [Measurements](measurements.csv) · [Stages](stages.csv) · [Behavior checks](differential.csv) · [Evidence and replay](replay.md)

**Adopt all four changes, as three follow-up pull requests, with one repair
to B.** They remove four separate quadratic costs, none of them in the
parser. On an Apple M2 Max with Go 1.26.9 the three headline compilations at
4,000 elements drop from 1.48 s, 3.50 s and 4.08 s to 51 ms, 13 ms and
137 ms. In 60,504 optimizer runs that reached changed code, the result
equalled the base optimizer's on the same input, and the two revisions wrote
identical snapshot files for 9,794 queries. No ordinary query compiled
measurably slower; `RETURN 1` allocates 464 more bytes and 5 more objects
per compilation.

| Change | Verdict | What it removes | Alone at n = 4,000 | `RETURN 1`, per compilation |
| --- | --- | --- | --- | --- |
| A · type cache for `+` chains | **Adopt** | Type inference repeated for every prefix of a chain | `a + a + …` 1,406 → 42 ms | +8 B |
| B · move interference | **Revise**, then adopt with C | The full interference graph of a program without branches | `F(1, 1, …)` 2,998 → 523 ms | −208 B, −4 objects |
| C · liveness index and register pool | **Adopt**, with B | A live set per instruction and a scan per register request | `F(1, 1, …)` 3,009 → 2,502 ms | +520 B, +5 objects |
| D · persistent constant table | **Adopt** | A copy of every known constant at every block | `a == 1 AND …` 3,871 → 117 ms | +144 B, +4 objects |
| All four | **Adopt**, in three parts, with B's repair | | ×29, ×269 and ×30 | +464 B (+3.2%), +5 objects |

B and C each leave the other's quadratic step in place. Alone they give ×5.7
and ×1.2 on the argument list; together, ×259 (3,015 → 11.6 ms). A, B with
C, and D are independent of each other and should not land as one change.

B's repair is small. As written, B keeps a superseded liveness result
reachable and raises peak memory by about a fifth, from a median of 302 MB to
368 MB, on a program with many variables live across branches. A function in
place of its closure removes that; see [Verdicts](#verdicts).

**[#1089](https://github.com/MontFerret/ferret/issues/1089) needs no parser work for the two shapes it reports.** Parsing takes
37 ms of the addition chain's 1.48 s and 4 ms of the argument list's 3.6 s,
and grows in proportion to the input. Parser costs outside those shapes are
unchanged by the proposal; see [What remains](#what-remains).

**First follow-up** — port B and C together from the proposed commit, with
their two tests and the repair to B. That is the argument-list half of #1089
and the largest gain. The follow-up should attach the snapshot comparison
against its base, which shows any program it changes; see
[Regression coverage](#regression-coverage). A and D can follow in either
order.

**[#1255](https://github.com/MontFerret/ferret/pull/1255) fixed a pre-existing compiler defect.**
On the historical base and proposal, `LET a = @p RETURN a + (a > 3 ? a : 1)`
with `@p = 7` gave 14 at None but 8 at Basic and Full. The peephole pass
folded a constant into an addition that another branch could jump to.
[COMP.1a](#comp1a-after-1255) now exercises all three regressions by
default. The timings and the three CSVs describe the original study.

## Reproduction

Steady state is one untimed compilation followed by timed ones in the same
process. Cold is one compilation in a fresh process. A cell is the median of
alternating pairs, one process at a time, at the default Full level.

| Case at n = 4,000 | Regime | Pairs | Base | Proposal | Ratio | Bytes per compilation | Objects per compilation |
| --- | --- | ---: | ---: | ---: | ---: | --- | --- |
| `a + a + …`, 16,014 B | steady | 5 | 1,483.7 ms | 50.9 ms | ×29 | 121.7 → 58.6 MB | 16.73M → 741k |
| | cold | 7 | 1,514.7 ms | 71.7 ms | ×21 | 148.9 → 85.3 MB | 17.11M → 1.11M |
| `F(1, 1, …)`, 12,008 B | steady | 5 | 3,501.8 ms | 13.0 ms | ×269 | 1,679 → 17.1 MB | 406k → 162k |
| | cold | 7 | 3,465.7 ms | 32.4 ms | ×107 | 1,702 → 40.4 MB | 731k → 488k |
| `a == 1 AND …`, 44,012 B | steady | 5 | 4,084.1 ms | 136.6 ms | ×30 | 4,485 → 177.3 MB | 2.18M → 2.03M |
| | cold | 7 | 4,257.4 ms | 154.2 ms | ×28 | 4,515 → 207.9 MB | 2.61M → 2.46M |

The largest spread within a cell was 6% steady and 14% cold. Within one
session the base against itself moved by at most 0.5%. Between sessions it
moved more: the base's steady time for `F(1, 1, …)` has medians from 3.00 to
3.64 s across the experiments, so a replay should expect that ratio roughly
between ×225 and ×290. The contributor's benchmark at its default duration gave ×29,
×264 and ×31. The contributor reported ×35, ×255 and ×29 on Linux with times
2.1 to 2.5 times higher. The ratios reproduce here; the Linux times were not
rerun on Linux.

Each doubling from 500 to 4,000 elements multiplies the base's time by 3.5 to
5.4 and the proposal's by 1.8 to 2.2. That holds for the five contributed
shapes and for literal-only addition, literal string concatenation,
`SUM(1, …)` and a variadic user function. A branch-heavy program was measured
to 1,000 elements, where the last doubling costs ×3.4 on the base and ×2.0
with the proposal. The 16 KiB `SUM` of the original report compiles in
6.65 s on the base and in 17 ms with the proposal.

The matched malformed inputs show where the cost is not. Without its closing
parenthesis the 16 KiB `SUM` is rejected in 4.9 ms on the base and 4.8 ms
with the proposal. A
4,000-term addition with a dangling `+` is rejected in 36 ms and 35 ms. An
array literal of 4,000 elements, which lexes and parses like the argument
list, compiles in 19 ms on the base.

## Where the time goes

Timers around each pipeline stage, steady state, n = 4,000, Full, in
milliseconds. Lowering includes the semantic work. The last column names the
largest of lexing, parsing, lowering and each optimizer pass taken on its
own.

| Case | Revision | Total | Lexing | Parsing | Lowering | Optimizing | Largest single step |
| --- | --- | ---: | ---: | ---: | ---: | ---: | --- |
| `a + a + …` | base | 1,482.8 | 2.0 | 37.0 | 1,437.4 | 6.0 | lowering, 97% |
| | proposal | 48.9 | 2.0 | 36.7 | 4.5 | 5.7 | parsing, 75% |
| `F(1, 1, …)` | base | 3,618.6 | 1.2 | 4.1 | 1.4 | 3,611.8 | register coalescing, 100% |
| | proposal | 12.7 | 1.4 | 4.9 | 1.5 | 4.8 | parsing, 39% |
| `a == 1 AND …` | base | 4,062.1 | 3.3 | 45.0 | 6.8 | 4,005.7 | constant propagation, 98% |
| | proposal | 134.1 | 3.8 | 57.2 | 8.2 | 64.8 | parsing, 43% |

CPU profiles agree: `inferConcatAtomType` holds 75% of the base's samples on
the addition chain, `buildInterferenceGraph` 68% on the argument list, and
`meetPreds`, `copyState` and `statesEqual` 60% on the AND chain. The
optimization level places each cost the same way. The addition chain is slow
at every level, 1,464 ms at None. The argument list is slow only at Full,
7.7 ms at None and 9.8 ms at Basic. The AND chain is slow at Basic and Full,
63 ms at None.

## Verdicts

**A · Adopt.** While lowering `x1 + x2 + … + xn` the base infers the types of
the same operands again for every prefix of the chain. A caches the result
per operand and uses it only while the symbol table is at the revision that
produced it. Its safety is structural: a binding's type has one writer,
`SymbolTable.SetBindingType`, and that writer, every declaration and
assignment, every scope entry and exit and every row replacement advance the
revision. The counts add less than their size suggests. All 1,144,205
lookups in the suites and the corpus, counted on both arms that contain A
and 451,510 of them answered from the cache, returned what uncached
inference returns. But the advances overlap. With the advances switched off
in all 128 combinations, the four default tests at `99b6a0a1` and
the contributor's cache test all passed in 120 of them, among them every
single removal. The cache gave a wrong answer in the other eight, which are
exactly those that remove four together: `SetBindingType`, scope entry, scope
exit and the declaration of a local, the four a retyping subquery passes
through. With any one of those four kept and the other six removed, a
1,200-query corpus still compiled to the base's snapshot file. Removing the
other three, `ReplaceRowScope`, `restoreProjected` and
`AssignGlobalWithOptions`, changed no outcome in any combination. An
independent AI reviewer found the overlap and the evaluation repeated it. So
no test here pins an individual advance.
What the tests do catch is a cache that ignores the revision: 112 of
4,800 records differ, among them `["p251",5]` for `["p26",5]` where a
subquery retypes a variable in the middle of one expression. The follow-up
should add a unit test that `Revision()` advances on every mutation of the
symbol table, and keep every type write behind `SetBindingType`.
`Variable.Type` is an exported field, and no test here would notice a direct
write.

**B · Revise, then adopt with C.** Without branches, coalescing reads the
interference graph only for pairs joined by a move. B computes exactly those
answers and still builds the full graph when the program branches. Its
answers equalled the full graph's for 228,982 move pairs, counted on the
three arms that contain B. The repair
concerns a closure. B wraps the choice of graph in a closure over `cfg` and
`liveness`, and a captured variable keeps its old value reachable while the
next one is computed. With 500 variables live across 500 conditionals, peak
resident memory is 367 to 371 MB in all sixteen runs of an arm that contains
B, and 282 to 337 MB in ten runs of the base. A function that takes both as
arguments gives 293 to 341 MB in five runs at the same compile time, and
leaves B's time on the argument list unchanged (538 and 534 ms). That copy
wrote the same snapshot file as the base for a 1,200-query corpus. B with C
and the repair together was not built; the follow-up should confirm peak
resident memory on this shape at 500 and 1,000 variables.

**C · Adopt, with B.** C replaces the live set after every instruction by an
index of where each register is mentioned, and the upward scan for a free
register by a pool. Counted on the three arms that contain C, the index
equalled backward live sets in 506.1 million queries and the pool returned
the lowest free register in 693,908 requests. One difference lies outside the
way the pool is used: released a register it never handed out, it returns
that register although lower ones are free. Linear renumbering never does
that. The follow-up should state the contract beside `release`.

**D · Adopt.** The base copies the whole table of known constants at every
block and compares whole tables at every join. D shares structure between
blocks through a 16-way tree with copy-on-write nodes. A 150,000-step model
run against a plain map, with joins, deletion, aliasing and NaN, found no
difference. One simpler table was tried in its place: 64-register blocks
copied on write, 49 lines shorter than D's 287. It keeps most of the gain,
3,888 → 176 ms where D reaches 120 ms. From 1,000 to 4,000 elements it is 9%
to 49% slower than D, allocates 67% to 72% more at 4,000 and 1.7 kB more on
`RETURN 1`. Against that alternative the tree earns its size; no other
design was tried. One hardening belongs in the follow-up. `set` does not
check the register range that `lookup` checks, so a write above the declared
range would replace another register's constant. No caller can do that
today, because the table is sized from the registers the program defines.

**Combined · Adopt, in three parts, with B's repair.** No component slows
another's case and only B and C depend on each other, so removing one from
the full set would change no verdict. The contributor's four test files each detect a
deliberately broken copy of their component.

## Ordinary queries

| Compilation, steady state, 7 pairs | Base | Proposal | Ratio | Bytes | Objects |
| --- | ---: | ---: | ---: | --- | --- |
| `RETURN 1` | 11.0 µs | 10.9 µs | ×1.00 | 14,542 → 15,006 | 259 → 264 |
| 32-term addition | 475 µs | 401 µs | ×0.84 | 463,704 → 464,330 | 7,026 → 6,120 |
| 32-argument call | 251 µs | 115 µs | ×0.46 | 260,758 → 143,837 | 2,182 → 1,771 |
| 32-term AND chain | 1,411 µs | 970 µs | ×0.69 | 1,505,819 → 1,251,561 | 15,889 → 15,796 |
| `CompileMatchQueryMix_Full` | 260 µs | 247 µs | ×0.95 | 230,963 → 227,688 | 3,460 → 3,533 |
| `CompileUdfTransitiveCapture_Full` | 2,835 µs | 2,849 µs | ×1.01 | 3,219,014 → 3,217,196 | 42,240 → 42,278 |
| `CompileConcatChain_Full` | 376 µs | 301 µs | ×0.80 | 313,171 → 313,013 | 4,710 → 4,150 |

The base against itself moved by up to 6% in these rows, so the ratios near 1
are noise; in a fresh process the same rows lie between ×0.98 and ×1.01. The
repeatable costs on ordinary queries are in memory, and small. On
`RETURN 1`, C adds 520 B, mostly the mention index less the live sets it
replaces; D adds 144 B for tree nodes in place of maps; A adds 8 B; B saves
208 B. Four of the six existing benchmarks allocate 5 to 73 more objects, at
most +2.1% on `CompileMatchQueryMix_Full`, and the 256-term AND chain 1.3%
more, each in fewer bytes. None of it shows in compile time, and at 32
elements the proposal already allocates fewer objects on all three shapes.

## Behavior

The original study used the six fixtures at
[`99b6a0a1`](https://github.com/MontFerret/ferret/commit/99b6a0a16b2d9cfdfd0a23fcee8b1af589ee2f44).
Both comparisons required exact equality.

Inside one process, a copy of the base optimizer ran beside each arm's
optimizer on a clone of every program, and a copy of the base inference
beside every cached lookup. The inputs were the repository suites and a
6,397-query corpus. Arms B, C, B with C, D and the full proposal made
60,504 optimizer runs that reach the code they change, 15,433 of
them on the full proposal. None differed from the base optimizer's result.
Arm A and the unchanged baseline ran the same inputs as controls; their
optimizer is the base's.

Across processes, the original snapshot fixture wrote one record per query
and mode on each revision: acceptance, diagnostics with byte spans, effective
level, bytecode validity, the complete program, the result or run error and
the ordered host calls with their arguments. The modes are every level of
`spec.AllOptimizationLevels()` plus debug information, which must force
level None. The corpus is the 843 parser review cases and edits, 4,894 query
texts harvested from the repository, 57 fixed cases of the fixture (order,
scaling and parser shapes), and seeded generated queries: 2,000 valid ones,
each of which must compile and run without error in every mode, and a
malformed copy of each. Of
9,794 queries, 5,349 compile and 2,053 are also run; the
harvested ones are compiled only, because they need hosts and parameters the
fixture does not have. Base and proposal wrote identical files of
39,176 records, with 251,624 recorded host calls.

The comparison detects what it should. A copy of the proposal that swaps the
first two call arguments differs from the base in 1,116 of 4,800
records. Copies with a type cache that ignores the revision, missing
interference edges, ignored live-out registers and an unsound constant join
differ in 112, 10, 6 and 126. The original default tests
failed for all five. For the two coalescing copies they failed only
because of two cases reduced from the generated programs that exposed them;
the copies change few programs, and the comparison of files is the broader
check. The contributor's 71,410 comparisons were not replayed; their corpus
and method are not part of the commit.

Label names differed between two runs of the same base binary in 72 of
4,800 records because labels that share an address come out of a map.
The snapshot keeps every address and drops the names.

**Historical defect.** The original defaults skipped three cases and
passed branch results through an identity call before addition. Enabling
direct use exposed disagreements in results or calls for 18 of 900 valid
generated queries across two runs. The first run also compiled 4,894
harvested queries. Those do not contribute to the 900.

**Disposable experiment.** A guard added only to a copy of the base
made all modes agree for both cohorts and the three named cases pass.
The guard rows in [differential.csv](differential.csv) describe that
experiment. The merged fix was verified separately below.

The contributor's tests and the compiler, parser, bytecode and VM suites passed
on both historical revisions with Go 1.26.9, normally and under the race detector, and
with Go 1.27.4. `make verify-full` passed on the unmodified proposal and on
the base. At 1,000 and 4,000 elements every scaling shape defined at that
size returns its stated result in every mode on both revisions; the
4,000-argument call receives 4,000 arguments in order.

Independent AI reviewers replayed the argument-list comparison in three
sessions, at ×228 to ×270. They ran 30,000 random programs through both
optimizers and about 3,100 queries, written or generated to defeat the type
cache, through both compilers, and found no difference.

## COMP.1a after #1255

The compiler at [`0b746fb5`](https://github.com/MontFerret/ferret/commit/0b746fb50c3660a05eea71c66e2da2762d07b17a)
includes the fix at [`a321eb9f`](https://github.com/MontFerret/ferret/commit/a321eb9f1fbc48420496a046d6c27827b2fa0125).
At `@p = 7` the selected branch yields 7, so each addition must return
14 with no host calls. Overlaying only the six revised fixtures on
`57927983` reproduced exactly six failures without any switch.

| Case | Historical Basic / Full | Historical None / debug | Fixed, all modes |
| --- | ---: | ---: | ---: |
| `conditional-on-the-right-of-addition` | 8 / 8 | 14 / 14 | 14 |
| `bound-conditional-on-the-right-of-addition` | 8 / 8 | 14 / 14 | 14 |
| `match-on-the-right-of-addition` | 12 / 12 | 14 / 14 | 14 |

The original defaults passed 112 leaves and skipped three parent cases.
The revised defaults passed all 124 leaves (31 cases × 4 modes),
including the 12 previously absent leaves, with no skips or failures.
Debug ran at effective None with debug points. The four COMP.1 tests
passed both normally and under the race detector.

**All 18 historical disagreements are resolved.** Each row below compares
the original fixtures with direct branch use enabled against the revised
defaults on the same fixed compiler. The [opt-in replay](replay.md#replay-comp1a)
used Go 1.26.9 on macOS/arm64, without harvested inputs.

| Seed | Valid + malformed | Valid queries with disagreements, before → after | Records per file | Comparison |
| ---: | ---: | ---: | ---: | --- |
| 1089 | 300 + 300 | 5 → 0 | 6,012 | Byte-identical |
| 500000 | 600 + 600 | 13 → 0 | 8,412 | Byte-identical |

Every ID appeared once per mode. The full files matched within each pair,
including source and program hashes, diagnostics, results and ordered calls.
All IDs and source hashes also matched the original study after excluding
harvested queries. For each of the 18 affected queries, all four modes
now reproduce the archived None result and calls. The single count-900
run in [#1255](https://github.com/MontFerret/ferret/pull/1255) used a
different set of seeds.

## What remains

- **Many variables live across branches** stay quadratic on both revisions.
  500 variables live across 500 conditionals compile in 1.13 s on the base
  and 1.05 s with the proposal. 1,000 take 4.67 s and 4.35 s in a fresh
  process, allocate 5.3 and 4.8 GB in total and peak at 1.1 and 1.4 GB
  resident. Liveness and the full interference graph share the time. At
  500 variables the proposal's higher peak was traced to B's closure; at
  1,000 it was not separated.
- **A plain call with arguments, a member access or an index access that ends
  a statement** costs 0.46 to 1.5 ms to parse every time, in steady state:
  `LET v = F(1)` parses in 0.85 to 1.2 ms and `LET v = (F(1))` in 6 to 8 µs.
  ANTLR falls back to full-context prediction there and does not cache the
  answer. With SLL prediction the same input parses in 3 to 28 µs per
  statement with the same tree and no error. Whether SLL-first parsing is
  safe for the whole grammar and its diagnostics is not known. The cost is
  linear and outside #1089, but it is the largest compile cost of an ordinary
  query found here.
- **Nested parentheses** cost about 2 ms per level in a fresh process: 520 ms
  for 256 levels, with 635 MB allocated and 0.3 GB resident. That is
  prediction-cache construction, the subject of
  [#1092](https://github.com/MontFerret/ferret/issues/1092). In steady state
  256 levels take 3 ms, about 9 times the 64-level time; greater depths were
  not measured.
- **`+` chains nested to the right**, `a + (a + (a + …))`, stay superlinear on
  both revisions: 256 terms take 26 ms on the base and 19 ms with the
  proposal, about 3.5 times the 128-term time. With a subquery as each term
  they take 206 and 200 ms. The stage that holds the time was not identified.
  A shortens chains written left to right, which is how the reported queries
  are written; such a chain of subqueries was not timed.
- **Label names at a shared address** are not deterministic on the base.
  Addresses are stable and execution is unaffected; tooling that prints
  labels can show either name.

## Regression coverage

The contributed benchmark file sits in `test/benchmarks`, which the nightly
job sweeps whole; adding it there would change the nightly workload. This
pull request instead adds its shapes, the additional ones and the limit
probes to `test/integration/compiler`, which no nightly or `make bench`
target runs. Nothing here changes what nightly measures.

Four tests run by default.
`TestCompilerScalingWorkloadSemantics` runs every shape at its smallest size
in every mode and checks results and host-call arguments.
`TestCompilerEvaluationOrder` holds 31 cases: evaluation order,
mid-expression retyping, and two programs that compute a wrong result when
register coalescing gets an interference or liveness answer wrong.
`TestCompilerSnapshots` and `TestCompilerSnapshotsConcurrent` check a small
corpus across modes and across goroutines that share a compiler. Both
include the three branch cases and use branch values directly. The first
two tests assert stated results and host calls in every mode. The snapshot
tests catch a result or call order that differs between modes or between
goroutines; a result that is wrong in every mode alike passes them. None
catches a program that changed and still computes the same thing.

The rest is opt-in. `BenchmarkCompilerScalingWarm` and
`BenchmarkCompilerScalingCold` time the shapes; the cold one reports the
first compilation of a process and skips unless tests are deselected with
`-run '^$'`. `FERRET_COMPILER_SCALING_SIZES` adds sizes to the semantic
test, up to each shape's largest; at 4,000 elements the base needs 8 to
10 GB of memory. The snapshot comparison
is the check a component follow-up should attach: write the file on its base
and on its head with `FERRET_COMPILER_SNAPSHOT_OUT` and
`FERRET_COMPILER_SNAPSHOT_COUNT=2000`, and compare. [The replay notes](replay.md#replay-comp1a)
give the commands.

For [#1082](https://github.com/MontFerret/ferret/issues/1082), these
workloads keep their coverage where they are without moving nightly: CI runs
the tests, and no scheduled job times the benchmarks until they are promoted.
Promoting any of them is a benchmark-policy decision and is not made here. It
would mean moving chosen shapes and sizes to `test/benchmarks` and
refreshing the baseline. The steady-state family is 285 series as it stands,
so the choice of sizes is the policy question. The cold family needs one
process per workload, which the nightly runner does not provide.

## Attribution

The four optimizations, their tests and the scaling benchmark are the work of
[Jodes81](https://github.com/Jodes81), prepared with AI assistance, in
[`4e61a179`](https://github.com/DabbleLabs-UK/ferret/commit/4e61a179d4ea6ad342974e63e98cdfbdfc38ef0e).
This pull request contains no production change; a follow-up that ports a
component should carry that credit.

The original evaluation, fixtures and report were produced with Claude Code.
Codex restored default coverage and checked the replays for COMP.1a.
The independent reviewers this report cites are AI agents with no part in
writing it.

## Evidence limits

- Timing is from one macOS/arm64 host shared with other work; 7 of 1,858
  samples started below 75% idle CPU. Linux was not measured.
- Component and level checks used three pairs for `RETURN 1` and the
  32-element cases. Larger component and level cases, the growth screens
  and the limit probes used one pair each, so they give no measure of
  spread. Conclusions from single pairs rest on effects of ×3 or more.
  C alone at ×1.2 and the limit probes at ×1.0 to ×1.1 are observations
  from one pair. The headline and small-query comparisons used repeated pairs.
- The contributed `ConditionalDeclarations` shape is 127 KiB of source at
  4,000 elements; it was run because the claim is stated at that size. Six
  screening samples of other shapes above 64 KiB are left out of the tables
  and support no conclusion.
- The peak-memory check for B's repair used five runs per arm at 500 live
  variables. The 538 and 534 ms timings came from one separate warm pair
  at 4,000 arguments, with three timed compilations per arm. The behavior
  comparison for the repair covered 1,200 queries.
- `measurements.csv` includes process peak memory for its benchmark rows.
  The separate peak-memory runs by arm, the timing of B's repair, the
  revision combinations, parse-cost and right-nesting probes and profile
  shares are in the [evidence archive](replay.md#evidence-archive).
- Equality was shown on a corpus, not proved. The generated queries use
  declarations, loops, calls, recovery, mutation, `COLLECT` and `MATCH`; they
  do not use streams, waits or dispatch.
- `make verify-full` ran locally on the proposal and on the base; COMP.1a
  used `make verify`, focused race and regression tests, lint and replay checks.
