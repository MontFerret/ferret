# Behavioral evidence

[Qualification](evidence/qualification.txt) and [three race repetitions](evidence/race.txt) ran on X. The race selection omits LiveChurn and Retention, which ran normally. [Compatibility rerun](evidence/compat.txt) covers nonfinite JSON and legacy materialization diagnostics. The [raw test sources](testdata/) include the supplied Fable and alias probes. [Adaptations](integrate.go) change imports and acquisition points. The original borrower and opaque iterator bodies are unchanged. No X2e build or timing was used.

## Observation map

| Class | Reference / X test | Observable assertion |
|---|---|---|
| Established defect, 3 | TestReviewNestedTerminalOrder / abort, handoff, enclosing-end | Child scratch, parent, dependent child. Child physically uses the parent during release. Three attempts, child before parent, none live. |
| Established defect, 2 | TestReviewRecoveredInitialization / ForEach, Reverse | Recover the same panic after acquisition, before root teardown. An actual acquisition using the saved scope fails as expired and a new acquisition succeeds with limit one. TestInitError adds both returned-error cases. |
| Proposed protection, 1 | TestReviewReleaseDuringDependentFactory | Pause an admitted factory before parent use. Zero premature physical attempts and successful use on resume. |
| Proposed protection, 1 | TestReviewRetainedGrantAfterHandoff | Reject issuer settlement, then use the real result. TestResultProtectedDuringConversion tries again with the conversion context. TestFirstConversionPublication covers fresh and transferred duties created during the first conversion with no prior ledger. |
| Proposed protection, 2 | TestReviewCancelledPromotion / publish, commit | Both explicit grant publication and designated completion fail with cancellation. Nothing remains private after end. |
| Selected integration, 2 | TestReviewEngineOutput / acquired, borrowed | JSON 1. One physical open and release or zero for a loan. Check at Collect and again at output Close. |
| Selected integration, 1 | TestReviewMixedConversion | A successful value conversion rejects subsequent context conversion. TestMixedAttempts covers both orders, error and panic plus concurrent and callback Close. |
| Additional cancellation observation | TestFinalRequest / true, false | One final successful append cancels a live root's derived request. New delegates under WithoutCancel and hides the destination. Roll back scratch and backing before disposal, preserve prior publication. The control retains only backing plus prior work. TestTerminalBeforeCompletion also refuses an already drained destination. A literal root-originated offer has no X2f operation. |
| Composition controls | TestX2eSettlementRight | Four rows, eager and lazy, nested 1 then outer 2/3, outer 1 then nested 2 then outer 3, opaque outer 1/2. Exactly one open, live during loan, one outer-exit release and no second release. |

[F-S3](evidence/F-s3.txt) failed exactly the twelve review leaves and passed all six aliases. [Fable off](evidence/F-off.txt) failed all six aliases at the outer deadline. Both had behavioral assertion failures and exit 1. This negative control is Fable's existing switch. N never participates in qualification.

## Additional checks

* TestIdleEndWins, TestAdmittedWins and TestFirstUseRacesEnd combine a parked request, a blocked factory and rollback, and 2,000 unscheduled competitions. TestCX10PendingSettlement crosses abort/handoff with blocked factory and rollback, early release and private cleanup. TestIndependentRootProgress admits a publication while private cleanup is blocked.
* TestCX03NestedCancellation, TestLazyRequest, TestCX01CX02SameRunAndReuse and TestUnrelatedAndPublishedRows exercise masked cancellation, actual read values, deadline, cause, foreign/expired request, retained roots, row lifetime and concurrent publication. TestBorrowedForEachIter observes physical liveness after the borrowed helper returns.
* TestCX04AdmissionAndClaims, TestCX08Leases, TestEmbeddingRefusal, TestCX09Conversion and TestResultConversionBarrier cover competing copies, both orders of independent lease disposal, checked adoption, budget persistence with no initial ledger, and a blocked conversion rollback. TestRollbackAndFaultOrder checks partial rollback, preserved causes, panic and continued cleanup. TestPhysicalPeak compares physical peak with the ledger. TestLiveChurn cycles one million claims at widths one and eight. Retention uses weak references, positive and parent controls, and a separate retained VM guard.
* TestCX05CX06ConsumerMatrix, TestDestinationRollback and TestCX07PublishBeforeMutation cover aliases, borrowed inputs, construction, post-mutation error and panic, read failure and prior publication. TestBypass requires zero lookups for native sources with zero capacity, and a managed path for wrappers. The separate audit checks native loop and host iteration counts.
* TestVMGuardClock covers None, Basic and Full including LIMIT with bounded lookahead, cancellation, panic and catch. TestNestedResume requires two successive outer iterations, each with its own caught inner failure. TestCatchPreservesCleanup requires both error identities. TestTailCustody and the migrated tail alias test preserve real caller values and borrowed inputs across function exit. No arbitrary bytecode claim.

## Regression accounting

[Full case inventory](evidence/regressions.tsv) includes every failed test and subtest, skipped case, additional case and absent child. A leaf has no observed descendants. A top-level test without children also counts as a leaf. These columns must never be summed. No blanket exclusion tags were applied to X. The historical F fixture tags are confined to controls.

| Run | Top pass / fail / skip | Leaf pass / fail / skip |
|---|---:|---:|
| B0, eight packages | 956 / 0 / 1 | 7,177 / 0 / 16 |
| X, same selection | 870 / 87 / 1 | 6,886 / 293 / 16 |
| M, targeted fixture migration | 19 / 0 / 0 | 122 / 0 / 1 |

Seven X packages failed. Only engine/internal/session passed the complete selection. M is a separate test-only copy. Its passes do not cancel any X failures. Two later REVERSE optimizer children were unreachable after an earlier fatal assertion on X and passed after migration.

| Failed X leaves | Cause and disposition |
|---:|---|
| 100 | Explicit producer or standalone migration subsequently passed in M. |
| 50 | Remaining producer migration, 26 unmanaged context/scan witnesses and 24 unregistered outputs or returned resources. |
| 53 | Changed evaluation rules, 32 frame/register assertions, 15 alias or cell assertions and 6 manually seeded tracker tests. |
| 90 | Outside the declared route, 68 broader output/codec adoption cases, 13 debugger, 4 stream, 5 hand-written bytecode. |

[Fixture edits](migrate.go) register the private action or destination, transfer existing duties at the producer and explicitly provide standalone authority. Where derived context identity differs the test checks Done and Err, with separate request-value and cause witnesses. A JSON pre-hook cancels before admission. Requiring an already opened cursor there conflicts with refusal before open. The replacement checks zero starts, reads and closes. A separate after-open case keeps the original cancellation bound of 256 and one release. All original immediate physical assertions remain on other migrated cases.

The inherited Astra transform also replaces adoption with checked transfer, migrates selected producer fixtures and changes private frame tracking expectations to publication counts. Other historical white-box checks for the retired frame tracker still fail. They do not demonstrate an execution-account leak. The full SDK, output hook, stream and debugger migrations have no acceptance evidence here. The [initial suite](evidence/X-first.jsonl.gz) exposed three in-scope materialization message changes. Restoring the released diagnostics cleared those failures. [Initial migration](evidence/M-first.jsonl.gz) exposed the pre-hook ordering. [First API attempt](evidence/api-first.txt) rejected a changed generic parameter name. The name was restored without relaxing the oracle.
