# Behavior and compiler invariants

[Results](README.md) · [Reproduction steps](replay.md)

## What the programs did

Each historical side produced **19,356 records** from 4,839 case IDs
(4,814 distinct source strings) in None, Basic, Full and Debug. Debug
ran at effective None. The contributor’s corpus and comparison method
were unavailable. Our counts are independent of the reported 71,410.

* [Coverage](corpus.csv) includes 116 repository diagnostics cases, two
  playground cases, 727 prefix/deletion edits, 41 evaluation-order cases
  and variants, 17 scaling controls, 1,200 generated programs from seed
  20261228 with one mutation each and 768 extra programs, each
  with a broken-ending variant. Of the 1,200 mutations, 71 remained
  valid. All 768 extra damaged cases failed compilation as expected.
* Each arm accepted 9,032 records and rejected 10,324. All accepted
  programs passed bytecode validation. We executed 8,096 records with
  97,308 observed calls. Four executions exercised the expected uncaught
  failure. Diagnostics examples, their edits and generator mutations
  were compile-only. [Separate execution checks](execution.csv) exercised
  all four modes at 43 shape/size selections on nine arms (1,548 mode
  runs), including real
  `ARGS(1,…,4000)`, `SUM` and `F` calls. Each cell counts passing modes.
* [Between revisions](differential.csv), acceptance, diagnostics and
  byte spans, program structure, results, errors, calls and debug metadata
  matched. The same held for each isolated component, BC and both closure
  replacements against the base, and for A, D, AD and the five
  alternatives against main.
  Reversing the recorded `ARGS` arguments changed 12 of 328 control
  records. Returning one too many from `F` changed eight. Both
  failed independently specified execution assertions.
* **Label audit**. On the base alone, 48 None compiles of
  `LET v = @p ? 1 : 2 RETURN FOR x IN v RETURN x` gave an empty label
  six times and `loop.1.1.start` 42 times at PC 7. Two complete
  [base replays](replay.md#validate-behavior) differed in 494 records
  on display names alone. The original base vs candidate run differed
  in 525 records at 1,053 PCs. A second baseline probe
  collected all names before overwrites in
  [the emitter](../../../../../pkg/compiler/internal/core/emitter.go)
  and [peephole remapping](../../../../../pkg/compiler/internal/optimization/peephole_remap.go).
  Of 227,329 label entries, 2,058 admitted two names. Both observed names
  at every differing PC belonged to its baseline set. Only the quoted
  name was ignored. An independent set from the parent of #1259
  also covered every observed name on main and its variants. PCs,
  operands, register numbers, jump destinations,
  catches, constants, functions, source maps and debugger bindings stayed
  in the comparison.

### Inherited wrong results

On both historical arms, 18 IDs disagreed
with None in Basic and Full. With `@p=7`, `LET a=@p RETURN a+(a>3?a:1)`
returned 8 where None returned 14, also with the conditional bound separately.
Using `MATCH a { 7 => a, _ => 5 }` as the right operand gave 12.
Wrapping the first addition in `T(1,…)` also recorded 8 at the host.
An optimized addition used a constant from the other path. The three
regressions in `TestCompilerEvaluationOrder` and 15 generated cases
all matched their original None results and call traces after
substituting only the two
[#1255](https://github.com/MontFerret/ferret/pull/1255) jump-target
checks on each arm. The current pin had zero cross-level discrepancies.
Keep the correction when evaluating any follow-up.

### Replay check

We also rebuilt the corpus in fresh physical checkouts using the
[documented recipe](replay.md#validate-behavior). Both base runs, the fork
and current main matched their own original records by ID and mode after
the display-name check. The repeated base vs fork comparison had 500
name-only differences. The changing count is expected.

## Component checks

The [reference checks](replay.md#probe-the-compiler) ran outside timing.
Counts include repeated visits to operands.

* **A**. The [same-node test](../../../../../pkg/compiler/internal/concat_binding_test.go)
  revisits short and long expressions across functions at equal revisions,
  assignment in the outer and forked scopes, shadowing, row replacement
  and scope exit. Removing the table identity check misclassified the
  other function. Dropping the revision
  check missed the assignment. With both checks, the contributor’s mutating
  subquery and our capture and row cases passed. Four goroutines sharing a
  compiler per mode matched serial snapshots under `-race`. The debugger
  preserved outer and inner bindings, bounded PCs, spans and registers.
  Only the writing closure needed shared cells.

  **Fork isolation**. A and both [cache variants](replay.md#check-cache-lifetime)
  on main passed the binding, subquery assignment, order, debug and
  concurrent compiler tests under `-race` with both Go versions. A fork
  starts at revision zero. Assigning an integer to its copy of a string
  variable can reach the same revision as the outer declaration.
  Omitting the cache reset in `mainScope` returned the outer string type
  on both lengths. Keeping old facts on a table switch in `mainOne` gave
  the wrong type in the second function. Without the revision check
  both variants missed the ordinary assignment.

  All 14 omitted-arm selections returned 0 without calls in four modes.
  All 56 records per build, including program text with labels, matched
  main across the eight uninstrumented arms and the lifetime probes.
  [The lifetime counts](fork-lifetime.csv) agreed in every mode. For
  64 names × 256 omitted additions or 256 names × 64 additions the
  original cache kept 16,384 bindings in either case. Retaining every
  copy deliberately on main kept one more table than A, the copy used
  to lower the scrutinee. Without the addition, no table survived on
  any arm except the deliberate hold.
* **B**. All 297,960 move occurrences, including 275,831 tracked moves,
  matched the full graph in both directions. 174,670 interfered. The
  coalescing decisions matched. Linear paths used the restricted graph,
  including 67 rebuilds. Branching paths kept the full graph for coloring,
  including 460 rebuilds. Omitting tracked moves failed on counted rows.
* **C**. 534,148,274 live-after queries agreed with a backward walk.
  Indexed instructions included 67,339 read/write overlaps and 172,152
  multiple-use cases. We exercised live-out values, pins, calls, loops and
  catches. Counting the current instruction as a future use failed on
  compound assignment. All 32,951 real lowest-register choices and 745
  complete linear renumberings matched the references.

  **Sparse helper failure**. Pin 1 and 2, claim 9 and release 9.
  The fork returns 9 before free register 3. The pass keeps pins claimed
  and otherwise reuses or takes a lowest register. No corresponding
  program difference surfaced. [Current main](../../../../../pkg/compiler/internal/optimization/register_pool.go)
  queues only releases below the scan cursor and returned 3.
* **D**. Seven independent maps agreed across 37,800 edits and 2,910,600
  lookups, including overlapping clones, writes, deletes, predecessor
  joins, NaN and register boundaries through `MaxInt`. Letting a clone
  retain write ownership failed at step 31 with maximum register zero.
  With and without a back edge, finite 3.5 took two sweeps at all nine
  register boundaries. An injected NaN reached our 32-sweep cap on both
  historical arms and the main pin. Self-equality fails even for a shared
  node. This inherited pass limitation has no demonstrated FQL trigger
  in our [numeric controls](replay.md#probe-the-compiler).

  **Private size assumption**. In a table sized through 15, set register
  0 to 7 and then register 16 to 42. Reading 0 returns 42 while 16 is
  absent. Sizing through 16 preserved both values. This also reproduced
  at 256, 4,096 and 65,536 on the fork and on D over main. The pass
  sizes the table from the largest definition and writes only defined
  registers. The second write in the failing example violates this
  precondition. Prevent silent aliasing if the sizing code ever drifts.

### Checking the two smaller constant-propagation variants

[These experiments](replay.md#test-the-cost-of-discarding-constants)
added a loop around an AND chain and replaced the parameter with a
constant in the wide-branch control. The first loop fixture used a
statement and returned `null`, failing its `[true,true]` check in
all modes. We explicitly returned the loop expression and retained
the assertion. Only the corrected fixture was timed.

Across 17 scaling selections and four modes, all 68 full program and
execution records per arm matched main, including 96,744 label entries.
For the forward-only variant a separate build checked 146,518 discarded
entries against backward liveness. None was live out. It took the forward
path 28 times and fell back for the six Basic or Full loop compilations.
These probes exercise the shortcuts. They leave general proof of either
alternative outside this comparison.
