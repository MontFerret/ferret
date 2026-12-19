# Build manifest

Status of the baseline's own test suite on each experimental build. The suite
is the 84 packages of `e11ab2346763e0e873b0bea35af2b45122571aee`, run with
`go test -count=1 ./...`. On B3 and B4 it runs with the build tag
`ownx2d_stripped`, which compiles out the functions listed under
[Not run](#not-run-on-b3-and-b4). No test was deleted and no assertion was
changed. Raw output is in `evidence/regress-b*.txt`.

B1, B2 and B3 are diagnostic controls. B4 is the candidate, and it is a
prototype: it migrates consumers, not the baseline's test fixtures, so every
fixture that relied on a removed mechanism fails by construction.

| Build | Packages passing | Failing top-level tests | Functions not run |
| --- | --- | --- | --- |
| B0 | 84 | 0 | 0 |
| B1 | 83 | 1 | 0 |
| B2 | 83 | 1 | 0 |
| B3 | 79 | 18 | 49 |
| B4 | 74 | 48 | 49 |

## Causes

| Code | Cause | Migration that addresses the cause (not run) |
| --- | --- | --- |
| C | Context identity. The fixture compares the context it receives with the caller's by `!=` | Compare by value or cancellation, or begin the execution at the caller |
| T | Legacy tracker removed. The fixture's host function returns a plain `io.Closer` and expects the VM to find and close it | Register in the producer with `sdk.AcquireCloser` |
| I | Closer inference removed. The fixture's cursor or destination is released only when a consumer notices that it implements `io.Closer` | Register in `Iterate` or `New` with `sdk.Acquire`. Unit tests that call a consumer on a bare context also need an authority, for example `sdk.Standalone` |
| U | Path not migrated by the prototype: debugger sessions and stream subscriptions | A decision on the ownership form of that path ([decisions](../decisions.md#outstanding-decisions), E7) |

The last column is a prediction. No failing baseline test was migrated and
rerun.

The attribution rests on an audit of an earlier revision of B4, which failed
44 of these 48 tests. The other four execute `OpClose` on a plain closer in
hand-written bytecode. They began to fail when review removed the last
type-based arm of `OpClose`, and they pass again on a scratch copy with that
arm restored. The audit restored each removed inference close on
a scratch copy and reran the six packages that contain a test failing only on
B4. Each
restoration fixed the tests attributed to it and introduced no failure in
those packages. `SHUFFLE` tests needed two restorations, the destination close
and the `ForEach` close. With all six restored, those packages failed only the
B3 tests and the identity test. For causes T and I, scratch fixtures that
register through `sdk.Acquire` were released exactly once on the paths on
which the unmigrated fixtures fail. These audit runs are not part of the
committed evidence.

The 18 B3 failures are identical on B4, so the evidence cannot separate T from
U. U marks the three tests where registering the producer would not be enough.

No failure is attributed to a defect of the candidate mechanism. Each failing
test stops at its first failed assertion, so later assertions in the same test
are unobserved.

## B1 and B2

| Package | Test | Cause |
| --- | --- | --- |
| `test/integration/vm` | `TestStdlibCompletesBeforeVMCancellationBoundary` (6 subtests) | C |

## B3

The 18 tests marked "B3" in the next table. Their output on B3 and B4 is
identical apart from timings.

## B4

| Package | Test | Cause | Removed mechanism the fixture relied on | Also fails on |
| --- | --- | --- | --- | --- |
| `pkg/engine` | `TestDebugTerminationRetainsResourceCleanupFailures` | U | Debugger termination reported the tracker's deferred closers. A debug run begins no execution | B3 |
| `pkg/engine` | `TestSessionRunClosesResultWhenRequestedCodecIsMissing` | T | Root closer adopted by `vm.Result` | B3 |
| `pkg/engine` | `TestSessionAfterRunFailurePreservesOutputAndResourceOwnership` (`missing_codec`) | T | Same | B3 |
| `pkg/engine` | `TestRunPanicClosesMaterializedResultAndTemporaryResources` (`after_hook`) | T | Same | B3 |
| `pkg/runtime` | `TestForEachPreservesTraversalAndCloseErrors` | I | `runtime.ForEach` | |
| `pkg/sdk` | `TestDecodeIteratorFailuresAndCancellation` | I | SDK decode | |
| `pkg/sdk` | `TestDecode` (one case) | I | SDK decode | |
| `pkg/stdlib/collections` | `TestRegisteredCompatibilityPreservesHostFailures` | I | `ForEach` (12 subtests), `REVERSE` destination (4) | |
| `pkg/stdlib/collections` | `TestCollectionContextStates` | I | `ForEach` | |
| `pkg/stdlib/collections` | `TestLayeredScanCancellationPreservesCauses` | I | `ForEach` | |
| `pkg/stdlib/collections` | `TestReverseClosesPopulatedDestination` | I | `REVERSE` destination | |
| `pkg/stdlib/collections` | `TestReverseFailureOwnership` | I | `REVERSE` destination | |
| `pkg/stdlib/collections` | `TestOwnedScans` | I | `ForEach` | |
| `pkg/stdlib/collections` | `TestScanEqualityAndBorrowedValues` | I | `ForEach` | |
| `pkg/stdlib/collections` | `TestIncludesClosesAfterNonemptyExhaustion` | I | `ForEach` | |
| `pkg/stdlib/objects` | `TestImmutableMergeDestinationOwnership` | I | `MERGE` destination | |
| `pkg/stdlib/objects` | `TestMutableMergePreservesTraversalAndCleanupErrors` | I | `ForEach`, called by the fixture | |
| `pkg/stdlib/objects` | `TestFromEntriesSinglePassAndTupleCapabilities` | I | `ForEach` | |
| `pkg/stdlib/objects` | `TestObjectHostErrors` | I | `ForEach` | |
| `pkg/stdlib/objects` | `TestFromEntriesStrictPairShapeAndCombinedFailure` | I | `ForEach` | |
| `pkg/stdlib/random` | `TestReservoirCompletesAfterCancellationDuringDraw` | I | `ForEach`, called by the fixture | |
| `pkg/stdlib/random` | `TestRandomCollectionValues` | I | `ForEach`, called by the fixture | |
| `pkg/stdlib/random` | `TestRandomCollectionTraversalErrors` | I | `ForEach` by the fixture, `SHUFFLE` destination | |
| `pkg/stdlib/random` | `TestRandomCollectionCancellationOwnership` | I | `ForEach`, called by the fixture | |
| `pkg/stdlib/random` | `TestShuffleDestinationFailures` | I | `SHUFFLE` destination, `ForEach` by the fixture | |
| `pkg/stdlib/random` | `TestShuffleCancellationAfterHostOperations` | I | `ForEach`, called by the fixture | |
| `pkg/stdlib/random` | `TestShufflePreservesTraversalAndBothCleanupErrors` | I | `SHUFFLE` destination, `ForEach` by the fixture | |
| `pkg/vm` | `TestTailCallEliminationPreservesResourceAliases` | T | Register ownership, deferred closers | B3 |
| `pkg/vm` | `TestLifecycle_LoadParamOverwritesOwnedRegisterWithoutOwningParam` | T | Close of an overwritten owned register | B3 |
| `pkg/vm` | `TestLifecycle_ReturnedOwnedResourceClosedByResultClose` | T | Root closer adopted by `vm.Result` | B3 |
| `pkg/vm` | `TestLifecycle_RuntimeErrorAfterOwnedResourceCreation` | T | Drain at failed run end | B3 |
| `pkg/vm` | `TestLifecycle_NoLeakedOwnershipAfterError` | T | Root closer adopted by `vm.Result` | B3 |
| `pkg/vm` | `TestRunResultKeepsReturnedDirectCloserAliveUntilClose` | T | Same | B3 |
| `pkg/vm` | `TestRun_BenchmarkResultModeReusesHandleAfterClose` | T | Root closer adopted by the benchmark handle | B3 |
| `pkg/vm` | `TestFailedRunClosesDiscardedDeferredClosers` | T | Drain at failed run end | B3 |
| `pkg/vm` | `TestLifecycle_ArrayPushReloadedValueClosesExactlyOnce` | I | `OpClose` on a plain closer, in hand-written bytecode | |
| `pkg/vm` | `TestLifecycle_ExplicitCloseOneAliasLeavesOtherStale` | I | Same | |
| `pkg/vm` | `TestOpClose_DoesNotDoubleCloseTrackedValueAtRunEnd` | I | Same | |
| `pkg/vm` | `TestOpClose_DuplicateAliasClosesExactlyOnce` | I | Same | |
| `test/integration/vm` | `TestStdlibCompletesBeforeVMCancellationBoundary` | C | n/a. Would then fail its close count for cause I | B1, B2 |
| `test/integration/vm` | `TestStandaloneForClosesDiscardedIterator` | I | VM traversal close | |
| `test/integration/vm` | `TestDiscardedAndReturnlessForCloseReturnedResources` | T | Register ownership | B3 |
| `test/integration/vm` | `TestCollectScopeSortHiddenResources` | T | Register and cell ownership | B3 |
| `test/integration/vm` | `TestImmutableMergeHostResultLifecycle` (`fail=true`) | I | `MERGE` destination | |
| `test/integration/vm` | `TestStreamGroupCallbackPanicsFollowPanicPolicy` (`read/*`) | U | Tracker closed an established stream at run end | B3 |
| `test/integration/vm` | `TestWaitforEventSynchronizationCancellationClosesSubscriptions` | U | Same | B3 |
| `test/spec/exec` | `TestExecutionAssertionControls` (8 `native_*` cases) | T | Register ownership, root adoption | B3 |
| `uapi` | `TestMissingOutputCodecFailsAtEncodingAndPreservesCleanup` | T, and U for `debug_session` | Root closer adopted by `vm.Result` | B3 |

Totals for B4: 29 I, 15 T, 3 U, 1 C. A mixed test is counted once, by the cause
of most of its failing subtests.

## Not run on B3 and B4

49 functions, 48 tests and one benchmark, 34 in `pkg/vm` and 15 in
`pkg/vm/internal/mem`, are white-box code for tracker types and fields that no
longer exist. They carry `//go:build !ownx2d_stripped`, either on their file
or after being moved verbatim to `pkg/vm/zz_ownx2d_excluded_test.go`. Their
packages pass on B0, B1 and B2, where all of them run. They are not passes of
B3 or B4.

| Package | Original file | Functions not run |
| --- | --- | --- |
| `pkg/vm` | `debug_close_test.go` | `TestDebugExecutionCloseReturnsAndCachesVMCloseError`, `TestDebugExecutionTerminationRetainsOnlyCleanupErrors`, `TestVMCloseReturnsAndCachesRetainedCleanupError` |
| `pkg/vm` | `pool_test.go` | `TestPoolCloseClosesRetainedIdleVMs`, `TestPoolDuplicateReleaseOfClosedVMDoesNotBypassTotalCapacity`, `TestPoolReleaseAfterCloseClosesBorrowedVM`, `TestPoolReleaseIgnoresDuplicateReleaseOfIdleVM`, `TestPoolReleaseOfManuallyClosedVMIgnoresDuplicates`, `TestPoolReleaseWhenIdleIsFullClosesDroppedVMAndFreesCapacity` |
| `pkg/vm` | `tail_call_bench_test.go` | `BenchmarkTailCallEliminationExecution` |
| `pkg/vm` | `tail_call_test.go` | `TestTailCallEliminationFrameOwnedResourcesAcrossOuterRecovery`, `TestTailCallEliminationFrameOwnedResourcesOnCancellationAndReuse`, `TestTailCallEliminationFrameOwnedResourcesOnFailure`, `TestTailCallEliminationReusesWindowAcrossRuns`, `TestTailCallEliminationTransfersFrameOwnedResourceAliases` |
| `pkg/vm` | `vm_cell_lifecycle_test.go` | `TestLifecycle_CalleeCellsPreserveCallerHandles`, `TestLifecycle_CellOverwriteAndCleanupCloseValuesExactlyOnce`, `TestLifecycle_MultipleCellsCleanupIndependently` |
| `pkg/vm` | `vm_lifecycle_test.go` | `TestLifecycle_AliasesAcrossFrameBoundaries`, `TestLifecycle_ErrorDuringFrameReturnCleansUpCallee`, `TestLifecycle_ExplicitCloseRemovesOwnership`, `TestLifecycle_OverwriteLastAliasTriggersDeferred`, `TestLifecycle_OverwriteOneAliasKeepsOthersAlive`, `TestLifecycle_SameCloserInMultipleRegisters`, `TestLifecycle_TransferWithMultipleAliases` |
| `pkg/vm` | `vm_test.go` | `TestReturnToCaller_ClosesDiscardedOwnedValuesButPreservesBorrowedArgs`, `TestReturnToCaller_KeepsOwnershipWhileCallerAliasRemains`, `TestReturnToCaller_MatchingDestinationDoesNotNeedExtraTracking`, `TestReturnToCaller_TransfersReturnedOwnedCloserToCaller`, `TestTailCallUdf_DuplicateOwnedArgsStayLiveUntilLastAliasClears`, `TestTailCallUdf_FreshWindowTransfersOwnedArgsAndClosesDiscardedValues`, `TestTailCallUdf_ReusedWindowTransfersOwnedArgsAndClosesDiscardedValues`, `TestUnwindToProtected_ClosesOwnedResourcesOfUnwoundFramesOnly`, `TestVMCloseClosesTrackedOwnedResources` |
| `pkg/vm/internal/mem` | `alias_tracker_test.go` | `TestAliasTracker_DecUntracked`, `TestAliasTracker_Delete`, `TestAliasTracker_IncDec`, `TestAliasTracker_MultipleClosers`, `TestAliasTracker_Reset`, `TestAliasTracker_ZeroValue` |
| `pkg/vm/internal/mem` | `owned_resources_test.go` | `TestOwnedResourcesExtractManyTransfersUniqueClosers`, `TestOwnedResourcesReleaseIsTerminalForStaleAliases`, `TestOwnedResourcesTrackIsIdempotent` |
| `pkg/vm/internal/mem` | `resource_key_test.go` | `TestCanTrackValueRejectsCommonScalars`, `TestIteratorTrackingSkipsPlainIteratorsButTracksClosableOnes`, `TestOwnedResourcesResolvedHelpers`, `TestOwnedResourcesSkipNonComparablePlainClosers`, `TestResourceKeyOfRejectsNonComparablePlainClosers`, `TestResourceKeyOfTracksNonComparableResourcesByID` |

Three groups among them also covered mechanics that B3 and B4 keep, and that
coverage is lost with the exclusion: caller cell handles across a callee
return (`TestLifecycle_CalleeCellsPreserveCallerHandles`), window reuse and
argument transfer in tail calls (the `TestTailCallElimination*` and
`TestTailCallUdf_*` functions above), and pool and close-error caching
(`TestPool*`, `debug_close_test.go`), which used a tracked closer only as a
probe.

## Producers and paths not migrated

| Path | State in B4 |
| --- | --- |
| Baseline test fixtures | Not migrated. This is causes T and I above |
| Debugger sessions | A debug run begins no execution. An acquiring producer fails with `ErrUnmanaged`. A cursor traversed under the debugger has no release path |
| Stream subscriptions (`WAITFOR EVENT`) | Released only by an executed `OpClose`. Not released on cancellation or a read panic. A subscription that also registers gets two release signals on success |
| Collectors and sorters | No longer closed. Their `Close` only clears references. Resource-free |
| Engine output and materialization | Engine-side codec discovery is unchanged. The VM-fed handoff of a root closer is gone. A registered producer is released by `Result.Close` |
| `Result.AdoptValue` and codec iterators | Unchanged, still by inference |
| `POP`, the only other stdlib construction through `Factory.New` | Not scoped. Its destination is published |
| Direct traversals in `runtime.ToInt` and `runtime.ToFloat` over a collection, and in the codec iterator | Not scoped. A cursor they open is published and ends with the result |
| `go vet ./pkg/vm/...` | Fails on B0 with four `copylocks` findings unrelated to this work. B3 and B4 report the same four. Observed by hand, not by the driver |
