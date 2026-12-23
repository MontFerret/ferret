# OWN.X3e.1 ownership coverage

From the repository root, run the [inventory](../../../scripts/ownership-coverage/corpus.go).
Add `-race` to run the same uncached tests with the race detector.

```sh
go run ./scripts/ownership-coverage
go run ./scripts/ownership-coverage -race
```

**OWN.X3e.4 passes all 258 variants in each mode.** All 37 cases complete,
with 222 managed routes, 36 intentional legacy routes and zero unknown or
unexecuted variants. The command includes the strict
[cursor retry](../../../pkg/vm/testdata/ownership/udf_retry_test.go) and
[wait cleanup](../../../pkg/vm/testdata/ownership/udf_wait_test.go) tests
through a Go overlay. Ordinary `go test ./...` excludes that overlay.

## Caller recovery in OWN.X3e.4

The VM selects a catch at the failing instruction or a caller's call site.
That region determines both which waits end and which guarded close belongs
to recovery. Looking up the callee's failure PC a second time lost the
caller region. The callee PC and deepest trace still identify the work on
rethrow. The surviving call site identifies the debugger's locals.

With two fresh slots, let a UDF in B's `WHEN` fail inside A's `TRIGGER`.
Before the fix, fallback saw two live subscriptions and an uncanceled
reader. A retry could return 7 after only one work call. Now each attempt
stops B's reader and releases B then A before the next grant or fallback.
The fallback can publish 7 once and the result retains it until disposal.
An inner catch that stays in A's trigger must leave A usable.

| Selection per mode | Integrated before F1 | OWN.X3e.4 |
| --- | ---: | ---: |
| Independent two-slot probe, direct host and UDF | 12/24 | 24/24 |
| Strict inventory above | 246/258 | 258/258 |
| [Control flow](own-x3e2.md), including shifted handlers | 108/108 with tag | 108/108 by default |

The external probe is separate from the inventory. For the in-tree
[lifetime, retry and rethrow cases](../../../pkg/vm/managed_wait_caller_test.go)
and [artifact round trips](../../../test/integration/vm/vm_waitfor_caller_recovery_test.go),
run both commands again with `-race`.

```sh
go test -count=1 -run '^TestManagedWaitCaller' ./pkg/vm
go test -count=1 -run '^TestWaitforCallerRecoveryArtifacts$' ./test/integration/vm
```

The tests exercise a later ordinary close on the same retry site and at
another site. Both retain their own handler. Interrupted rethrows preserve
the work, cancellation and cause, then cleanup in physical order.

## Reading the report

Following [Grain's fallback accounting](https://github.com/rhaiscript/rhai/blob/6dbe2734251bb39e6443c20260693ae5aef35a57/tests/grain/differential.rs#L295-L351),
the manifest fixes the denominator before execution. Its 37 cases run at None, Basic and
Full with both panic policies. The three marker cases also run directly
and after JSON and MessagePack reload, for 258 variants in total.
The tab-separated rows give the expected and observed route and release
responsibility separately. The tests own the event assertions.

| Boundary | Variants | Decisive observations |
| --- | ---: | --- |
| X3a | 6 | A survives a failed setter. A and B remain readable after reuse. Conversion adds C at capacity. Result close releases C, B, A and leaves the lender open. |
| X3b | 66 | The same self-iterator yields 10 and 20. Source `FOR` borrows it. Projection and ordinary-VM `FOR` each close it once. Standard count and nested source loops borrow both kinds of loan at capacity. |
| X3c | 108 | Each provider sees its reader stop with the expected error and cause. Verify queued lender messages, fresh reservations and release counts independently of arm arrival order. |
| X3d | 48 | The stream and cursor fill two slots. A managed destination needs a third and releases last on success. A refusal starts no opener. A plain factory opens at capacity. Check result 19, rollback order and argument spans. |
| UDF retry | 6 | Four fresh inner cursors each fail on their first row, then close before retry or fallback. Only the original outer cursor remains at both continuations. Disposal adds no events. |
| Wait recovery | 24 | Compare direct host calls and UDFs in both `WHEN` and `TRIGGER`. Every secondary release error must reach the reporter before retry or fallback. |

The 36 intentional legacy variants are projection (outside source loop
ownership) and ordinary `FOR` (no opt-in), 18 each. Both legacy consumers
can also honor a declared loan. The [producer probe](../../../pkg/vm/ownership_observation_test.go)
therefore identifies the active Go consumer by function entry at the callback.
An unrecognized frame fails closed. The plain factory row checks the exact
array returned by the opener. The native control observes the managed cursor
and subscription at capacity and a distinct array, with no separate release.

`runs` counts named Go test starts, including skips. `complete` counts cases
whose variants all passed. Missing, skipped or unbuildable tests stay in
the denominator. Missing or ambiguous evidence is unknown. A failed test
command, incorrect route or duty, or missing observation prevents
qualification. This covers only the listed witnesses.

## Replaying the pre-fix integration

Use a disposable worktree at [#1222](https://github.com/MontFerret/ferret/pull/1222)
(`abca568e322868f3ee88443bb6621f0821aa816b`). Merge
`57927983c2074eeb133f5be4cee1cac598c99af2` with `--no-commit --no-ff`.
The merge base is `6c656a22056df37da4103596ba31510b4801c0f6`.

1. Keep both rethrow and ownership metadata in the program, both
   persistence directions and validation. Keep main's emitter anchors and
   the stack's cleanup labels at the same wait boundaries.
2. Preserve the caller catch, debug position, trace and cleanup alongside
   stream-close state, reader panic attribution and guard resumption.
   Use the combined failure at dispatch. Only an `ITER` binding on `CLOSE`
   denotes a loop. A rethrow guard also uses the inline slot.
3. Adapt the 12 incoming VM test and benchmark callback parameters to
   `context.Context`. Keep their assertions. Format, stage and verify the
   resolved tree `19ed4b31ecd764b59a883e6e4485ea37ee530b93`.
4. Merge [#1230](https://github.com/MontFerret/ferret/pull/1230)
   (`d92f5c9f6714662e66f3fcf9d456dea5720071d6`) and
   [#1231](https://github.com/MontFerret/ferret/pull/1231)
   (`31806d6adcba633085667e988f8cf13dd50c23b6`) in that order.
   The [pre-fix integration](https://github.com/MontFerret/ferret/commit/01cba35c24a97bdcf504264d0f915be5b5b8c1f4)
   has tree `440611b07cedbc78ccbdc4e5806df8e159b2157a`.

## Historical failures

All 228 X3a–d variants and 12 direct host controls pass on both trees.

- **Stack** (240/258). Without [caller recovery](https://github.com/MontFerret/ferret/pull/1206),
  the first UDF error escapes. After `fail(10,101) -I1`, the cursor test
  observes `-O1` instead of a new grant. The wait tests stop after `-S1`.
- **Integration** (246/258). The two-slot retry passes. In the wait cases,
  `work(1) -S1 grant` omits `!S1` before retry. The second report is also
  missing even though the fallback returns 7. With F1 fixed, each `-S`
  release is followed by the corresponding `!` report before resumption.

## Diagnostic compatibility in OWN.X3e.5

`RETURN FAIL()` alone reproduced F2. The host returned
`errors.Join(errors.New("trigger failed"), runtime.ErrTimeout)`. Before and
after F1, the ordinary VM reported `trigger failed`. The
[main reference](https://github.com/MontFerret/ferret/commit/57927983c2074eeb133f5be4cee1cac598c99af2)
reported `operation timed out` but lost the join and first cause on this
direct call. OWN.X3e.5 restores the message and preserves the join and
each branch.

The [VM tests](../../../pkg/vm/joined_host_error_test.go) check the host
aggregate, category, label and byte range. For `RETURN FAIL(1)`, joining
the work error with `runtime.ArgError(runtime.ErrInvalidType, 0)` gives
`TypeError` at `1` (offset 12) in ordinary execution. An active managed
run keeps `UncaughtError` at `FAIL` (offset 7). The
[debug and wait tests](../../../test/integration/vm/vm_joined_host_error_test.go)
check attribution across unwind. A physical close that alone times out
leaves the work diagnostic intact.

Run these checks from the integrated root, then repeat with `-race`.

```sh
go test -count=1 -run '^TestJoinedHost.*Diagnostic$' ./pkg/vm ./test/integration/vm
go test -count=1 -overlay=pkg/vm/testdata/ownership/overlay.json -run '^TestManagedUDFWaitCleanup$/^(host|udf)$/^TRIGGER$/^none$/^recover$' -v ./pkg/vm
go test -count=1 ./test/integration/vm -run '^TestUDFCallError(ReturnFallback|RetryFallbackAttemptCount)$'
go test -count=1 -run '^TestWaitforTriggerCleanupDiagnostic$/^(none|basic|full)$/^joined$' ./test/integration/vm
```

The UDF and wait recovery controls passed on OWN.X3e.4. The
[incoming joined trigger test](../../../test/integration/vm/vm_waitfor_trigger_cleanup_test.go)
failed at all three optimization levels before and after F1. It expected
`operation timed out` and saw `trigger failed` despite retaining both
errors and closing once. Its assertions are unchanged.

### Results per run

Go 1.26.9 and 1.27.4 on darwin/arm64 gave the same counts with and
without `-race`. The external F2 probes used the baseline profile on the
pre-F1 integration and [#1232](https://github.com/MontFerret/ferret/commit/b3d52e2977f572f920d438e5e3c09a5c3f371f78),
then the candidate profile on [OWN.X3e.5](https://github.com/MontFerret/ferret/commit/771d68a6c826207b69ed5f102c2ae833888723c8).
The last row compares the [tests alone](https://github.com/MontFerret/ferret/commit/7a612eea5664319f6bb17914c5a27cb3170429bd)
on #1232 with the same tests after the fix.

| Selection | Before | OWN.X3e.5 |
| --- | ---: | ---: |
| Ordinary host errors | 12/48 | 48/48 |
| Active managed host errors | 48/48 | 48/48 |
| Retained debug | 0/2 | 2/2 |
| **External F2 total** | **60/98** | **98/98** |
| Incoming UDF and trigger diagnostics | 51/54 | 54/54 |
| New VM and integration regressions | 10/18 | 18/18 |

The following selections overlap. Each run also passed 6/6 X3a identity
cases, 36/36 managed rollback cases, 24/24 two-slot recovery probes,
108/108 default flow cases, 87/87 F1 regressions and 313/313 additional
controls. The strict inventory passed 258/258 with 222 managed and 36
intentional legacy routes, zero unknown and zero unexecuted. These results
leave the managed ANY and historical +3.27% nested traversal holds in place.

## Reused host diagnostics in OWN.X3e.6

A host cached the error from `RETURN 1 / @zero` and returned it inside a
fresh join to two independent UDFs. On
[#1233](https://github.com/MontFerret/ferret/commit/50bab6ae2f751536d8c92723d2c26b6e84ab0475),
`betax` reported `alphax` as its caller, even when the calls ran in order.
Concurrent calls raced on the cached note and spans. The same mutation
affected the members of a missing-parameter set.

The [VM](../../../pkg/vm/diagnostic_reuse_test.go) now presents each
caller's trace without changing the borrowed errors. The
[trace tests](../../../pkg/vm/internal/diagnostics/stack_test.go) check
repeated wrapping and mixed sets. The
[wait test](../../../test/integration/vm/vm_diagnostic_reuse_test.go)
checks a real failing close. The
[portable tests](../../../uapi/diagnostic_reuse_test.go) check order and
deduplication through nested projections.

Run the regression tests normally and again with `-race`.

```sh
go test -count=1 -run '^Test(Borrowed(RuntimeTrace|PartialTrace|MixedTraceSet|TraceRewrap|SharedMember)|Reused(PortableDiagnostics|NestedDiagnosticViews|DiagnosticAncestor|WaitDiagnostic|Diagnostic(Callers|Set)))$' ./pkg/vm/internal/diagnostics ./pkg/vm ./test/integration/vm ./uapi
```

The independent reuse probe ran on Go 1.26.9 and 1.27.4. It covers
ordinary and managed execution plus retained debugging with and without
a configured limit, in both join orders. Each toolchain went from 2/16
to 16/16 serial cases and from 4/32 to 32/32 under the race detector.
The race selection includes the serial cases. The isolated later-branch
witness now passes without a race. The F2 selection rules still apply.
