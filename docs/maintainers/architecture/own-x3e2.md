# OWN.X3e.2 · Control-flow ownership verification

**OWN.X3e.4 passes 108/108 cases normally and under the race detector.**
The integrated [emitter anchors](https://github.com/MontFerret/ferret/pull/1217)
already repair the shifted handlers. The twelve `SORT` and `COLLECT` cases
now run by default with their original names and assertions. For the
separate UDF failure and the remaining diagnostic blocker, see the
[ownership inventory](own-x3e-coverage.md#caller-recovery-in-ownx3e4).

On the original
[#1222 at `abca568e`](https://github.com/MontFerret/ferret/commit/abca568e322868f3ee88443bb6621f0821aa816b),
a downstream `SORT` or `COLLECT` can make a failed WAITFOR trigger return
success or skip its retry and fallback. In the first case a publication stays
live until the caller disposes the unexpected result. In the second the
fallback never publishes its resource. The observed handles still close once.

## Replay

From the repository root, run the bounded [VM tests](../../../pkg/vm/ownership_flow_test.go)
with the actual compiler at None, Basic and Full. The default selection
has 36 cases per level, including the deliberate fault controls.

```sh
go test -count=1 -json -run '^TestOwnershipFlow' ./pkg/vm
go test -race -count=1 -json -run '^TestOwnershipFlow' ./pkg/vm
go test -v -count=1 -run '^TestOwnershipFlow(BalancedRelease|Join|RetryClose|RecursiveUnwind)$' ./pkg/vm
```

On the [pre-fix integration](https://github.com/MontFerret/ferret/commit/01cba35c24a97bdcf504264d0f915be5b5b8c1f4),
the default suite had 96 cases and `-tags=own_x3e2_repro` selected all 108.
Both modes passed all 108 with the tag. Compare the leaf names with the
current default suite. These commands isolate the six plain controls and
twelve shifted cases using the [same assertions](../../../pkg/vm/ownership_flow_failure_test.go).

```sh
go test -count=1 -run '^TestOwnershipFlow(WaitHandler|ShiftedCatch)$' ./pkg/vm
go test -race -count=1 -run '^TestOwnershipFlow(WaitHandler|ShiftedCatch)$' ./pkg/vm
```

### Original one-loop reproducer

```fql
LET p = keepx('P')
FOR b IN @rows
    WAITFOR EVENT 'x' IN @watch TRIGGER (failx())
    SORT b RETURN b
RETURN 7
```

Use three managed slots. `keepx` publishes P, `@rows` opens a one-row cursor,
`@watch` offers one queued value and returns a distinct error on release,
and `failx` returns a trigger error. Replace `SORT b RETURN b` with
`COLLECT key = b RETURN key` for the second case. Use `RETURN b` for the
control. For the retry variant, append
`ON ERROR RETRY 1 OR RETURN fallbackx('H')` to the WAITFOR statement.
The fallback publishes H in the same way as P.

All runs first open P, rows and watch, fail the trigger and attempt the
watch release. The following differences held at all three levels before
the anchor fix. All three forms now follow the contract column.

| Route | Contract and plain control | With either downstream clause |
|---|---|---|
| Rethrow | Release rows then P. Return trigger followed by watch close, with no report or result. | Report watch close, continue to EOF, release rows and return 7 without error. P survives VM close and releases on result close. |
| Retry | Report watch close, open a new watch, fail and report its close, then publish H. Release rows, return 7 and dispose H then P. | Report once and go straight to EOF. Return 7 after releasing rows. Only P reaches disposal. |

### Why the handler moved

[Loop destination allocation](../../../pkg/compiler/internal/core/loop.go)
inserts a dataset instruction before this loop. [Handler labels](../../../pkg/compiler/internal/core/emitter_managed.go)
move with the insertion. Previously the recorded catch still targeted the
earlier PC. [Program construction](../../../pkg/compiler/program_build.go)
dropped its unreachable marker and [validation](../../../pkg/bytecode/managed_metadata.go)
checked only the remaining markers. Now the [catch stack](../../../pkg/compiler/internal/core/catch.go)
resolves the bounds and handler after insertion, alongside the cleanup labels.

In the original Full rethrow example the catch stayed at `[9, 21, 22]`. PC 22
jumped past the handler at 23. In the retry example the catch stayed at
`[12, 25, 28]` with the prelude at 29. Its jump at 30 targeted 23 instead of
the guard at 24. The retry jump at 36 targeted 9 instead of 10, pointing at
counter initialization. The stale catch bypassed these jumps in the repro.

In a separate diagnostic run on private compiled copies, advancing the
three catch fields by one restored the trigger error in all six rethrow
cases. The close error still went to the reporter. Restoring the matching
cleanup marker as well, and moving both backward jump targets by one for
retry, satisfied all twelve assertions. The committed tests run unmodified
compiler output.

## What the tests check

The independent expectations come from the OWN.X2k
[producer and consumer rules](https://github.com/MontFerret/ferret/blob/76c2c3116f0453cebab9b7ec9bd1b974e6e5f18c/docs/maintainers/architecture/own-x2k/contract.md)
and [cleanup channels](https://github.com/MontFerret/ferret/blob/76c2c3116f0453cebab9b7ec9bd1b974e6e5f18c/docs/maintainers/architecture/own-x2k/cleanup.md#error-channels),
applied to the [opt-in OWN.X3 execution](own-x3a.md).

1. The [model](../../../pkg/vm/ownership_flow_model_test.go) predicts the
   trace before execution. An identity contains the producer, opening PC,
   opening frame (function and depth) and a per-run acquisition serial.
   Source anchors resolve to unique instructions at the requested optimization
   level. A shared group opening PC can have multiple producers. Recursion
   can have multiple active instances of a site. A retry gets a new serial.
2. Save the ordered active identities at a continuation. On exit, keep the
   saved prefix, retire newer private duties newest first and retain loans
   and publications. A matched ALL arm may retire individually. A builder
   either rolls back its destination or publishes that same identity.
3. Only the lender can close a loan. A publication survives a catch,
   retry, frame exit and unrelated cleanup. On success, end private work
   before return. VM close leaves the publications for result disposal in
   reverse order. A second disposal has no actions. On terminal failure,
   settle private duties then publications before returning or propagating.
4. A failed or panicking release consumes the attempt. Check the primary
   error and ordered cleanup causes, including repeated occurrences. Check
   reporter calls before resumption and preservation of the original panic
   on propagation. Check the cleanup panic's payload and stack separately.
5. The [test producers](../../../pkg/vm/ownership_flow_probe_test.go) keep a
   separate handle per acquisition or loan. They sample the dispatch PC and
   frame when opened. A physical release callback retains its original handle.
   At each event, rebuild the ordered survivors from the handles with zero
   attempts. Compare event kind, identity and the complete list, including
   at host checkpoints, EOF, reporting, return, VM close and disposal.

No VM guard stack, register contents or chosen catch supplies the expected
survivors. Bytecode checks establish that a fixture still exercises its intended
route. In particular, the cursor close fault has a recovery edge back to the
same `CLOSE`. We observe two distinct generations released there and no extra
attempt. A visit that makes no callback is inferred from the control flow.

**Reporting assumption for review.** Both close-only faults can select
`ON ERROR`. Under the [operation-specific rules](own-x3a.md), `RetryClose`
expects one report before retry because the caught traversal loses its
return channel for the cursor cleanup fault. In `WaitRetry/close` the
ordinary subscription close failure is the primary error assigned to the
wait's handler, so the test expects no additional report. When work has
already failed, the secondary subscription fault follows that work on
rethrow or reaches the reporter before recovery. Please confirm the
distinction between the two close-only cases when reviewing K4.

| Fixture family | Distinguishing observation |
|---|---|
| [Traversal and calls](../../../pkg/vm/ownership_flow_test.go) | Empty and exhausted inner loops, filter continuation, LIMIT, reused sites and a close fault followed by retry. Protected host failure keeps both cursors. A protected UDF unwinds three recursive cursors. Ordinary calls at None and tail replacement at Basic and Full preserve the caller and publication on return and unwind. |
| [Waits](../../../pkg/vm/ownership_flow_wait_test.go) | Traversal inside a trigger or predicate, a wait inside traversal, a catch inside or outside the wait, fresh and borrowed timeouts, refusal before factory start, destination rollback and publication across retry. ANY and ALL use both commit orders and a fixed first sender. |
| [Failure routes](../../../pkg/vm/ownership_flow_failure_test.go) | A wait between two nested cursors, with a publication already live. Work failure, cancellation with cause or panic, plus failing and panicking releases under both panic policies. Separate trigger controls check rethrow and retry. |
| [Sensitivity](../../../pkg/vm/ownership_flow_controls_test.go) | Legal equal-depth joins with distinct publications and distinct cursor producers. A loan remains readable after disposal. Deliberate substitutions and swapped backing releases must fail comparison. |

### Why counts miss the failure

In the nested wait control, the inner wait finishes while the outer trigger
is running. Both variants return 5 and release each backing exactly once.
Swapping the test providers' backing actions produces this first disagreement
at Full, before the outer trigger resumes.

```text
step 2: got release a#1@4[main/0] (live [b#2@10[main/0]]),
        want release b#2@10[main/0] (live [a#1@4[main/0]])
```

Separate controls change just the producer, opening PC, frame depth or serial
in one observed survivor list. The event identities, counts, order of release
and depths of the lists stay unchanged. Each substitution is rejected.

Three additional experiments changed only temporary copies of the test
files. Each used the same three compiler levels.

| Deliberate change | Observed sensitivity |
|---|---|
| In `flowModel.check`, compare only action names and live-list lengths. | The reduced checker accepted wrong traces. The negative controls caught the omission in 15 cases. The three correctly wired nested waits still passed. |
| In `flowProbe.keep`, exchange the two H callbacks with matching producer, PC and frame in `WaitRetry`. | All six cases failed even though both handles closed once. At Full the first wrong release was H#3 at PC 17 where H#6 was due. |
| Return a no-op release for H in `FrameReplacement`. | All six cases failed at disposal with H still live. |

## Architectural recommendation

[Rhai Grain at 6dbe2734](https://github.com/rhaiscript/rhai/blob/6dbe2734251bb39e6443c20260693ae5aef35a57/src/grain/bytecode/verify.rs#L307-L581)
uses a worklist and requires matching operand, iterator and handler depths
at joins. `IterInit` adds one iterator, `IterDrop` checks underflow and
`IterNext` retains the iterator and pushes the item on yield. Exhaustion
removes the iterator. On the catch edge of `PushHandler`, operand and
iterator depths match the start of the try and the handler is still
installed. `PopHandler` checks the depth. Return and throw end a path and
rely on frame teardown.

Keep the identity model in tests. Grain's separate successor states are useful
for reasoning about exits. Depth agreement alone misses a swapped backing,
while requiring one concrete identity at a join would reject legitimate
branches. A static analysis also lacks the actual provider, commit order and
release outcome. Keep checking catch bounds, handlers and backward jumps
together after layout and optimization. The shifted cases now exercise
those edges on every default run.

This is bounded path evidence. Fixtures use at most three nested UDF calls,
at most one retry, two grouped arms, at most six managed slots, bounded
inputs and a run deadline. Group setup uses a channel handoff and
`testing/synctest` quiescence to order the two factories. Fake time drives
timeouts. The probes cover declared producers and observable checkpoints.
They cannot prove every interleaving, every instruction between checkpoints,
arbitrary bytecode or providers outside the fixtures.

All performance and rollout holds remain, including managed ANY, the
historical +3.27% nested traversal hold, migration, activation, merge and
release. Diagnostic compatibility remains open in OWN.X3e.5.
