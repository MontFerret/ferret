#!/bin/bash
set -eu
out=$PWD/evidence
cd "$1/M"
code=0
go test -count=1 -timeout=120s -json -run '^Test(ForEachPreservesTraversalAndCloseErrors|Decode|DecodeIteratorFailuresAndCancellation|SessionRunClosesResultWhenRequestedCodecIsMissing|SessionRunReturnsOutputWhenResultCleanupFails|SessionRunClosesNestedLiveValuesDiscoveredDuringEncoding|RunResultKeepsReturnedDirectCloserAliveUntilClose|Run_BenchmarkResultModeReusesHandleAfterClose|TailCallEliminationPreservesResourceAliases|StandaloneForClosesDiscardedIterator|ReverseHostResultLifecycle|RegisteredCompatibilityPreservesHostFailures|OwnedScans|ScanEqualityAndBorrowedValues|IncludesClosesAfterNonemptyExhaustion|ReverseClosesPopulatedDestination|ReverseFailureOwnership|JSONWritesIterableBeforeClosingAndSettlesFailures|JSONCancellationAfterOpen)$' ./pkg/runtime ./pkg/sdk ./pkg/engine ./pkg/vm ./pkg/stdlib/collections ./pkg/encoding/json ./test/integration/vm >"$out/M.jsonl" 2>&1 || code=$?
echo "M exit $code" >"$out/M.status"
exit "$code"
