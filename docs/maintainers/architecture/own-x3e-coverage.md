# OWN.X3e.1 ownership coverage

From the repository root, run the [inventory](../../../scripts/ownership-coverage/corpus.go).
Add `-race` to run the same uncached tests with the race detector.

```sh
go run ./scripts/ownership-coverage
```

**Both pinned trees return nonzero.** The command includes the strict
[cursor retry](../../../pkg/vm/testdata/ownership/udf_retry_test.go) and
[wait cleanup](../../../pkg/vm/testdata/ownership/udf_wait_test.go) tests
through a Go overlay. Ordinary `go test ./...` excludes that overlay.
Keep the failures in the comparison.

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

## Replaying the integration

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
   resolved tree `19ed4b31ecd764b59a883e6e4485ea37ee530b93` before
   applying this PR's test and documentation diff.

## Interpreting the failures

All 228 X3a–d variants and 12 direct host controls pass on both trees.

- **Stack** (240/258). Without [caller recovery](https://github.com/MontFerret/ferret/pull/1206),
  the first UDF error escapes. After `fail(10,101) -I1`, the cursor test
  observes `-O1` instead of a new grant. The wait tests stop after `-S1`.
- **Integration** (246/258). The two-slot retry passes. In the wait cases,
  `work(1) -S1 grant` omits `!S1` before retry. The second report is also
  missing even though the fallback returns 7. The caller catch uses the
  caller's instruction. Recovery cleanup looks up the callee's instruction.
  Preserve both the caller's recovery location and the original diagnostic
  location when investigating this mismatch.

Run the minimal wait reproducer, the incoming UDF controls and the separate
diagnostic regression from the integrated root.

```sh
go test -count=1 -overlay=pkg/vm/testdata/ownership/overlay.json -run '^TestManagedUDFWaitCleanup$/^(host|udf)$/^TRIGGER$/^none$/^recover$' -v ./pkg/vm
go test -count=1 ./test/integration/vm -run '^TestUDFCallError(ReturnFallback|RetryFallbackAttemptCount)$'
go test -count=1 -run '^TestWaitforTriggerCleanupDiagnostic$/^(none|basic|full)$/^joined$' ./test/integration/vm
```

The controls pass. The joined trigger test fails at all three levels.
Main expects `operation timed out`. The [first-branch rule](own-x3a.md#errors-and-reporting)
selects `trigger failed`. Both keep the joined error and the cleanup error
and close the subscription once. This blocks a compatibility pass.
