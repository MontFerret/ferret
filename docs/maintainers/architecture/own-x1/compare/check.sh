#!/usr/bin/env bash
# Run after replay.sh, supplying the same external output path.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$(cd "$1" && pwd)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 GOFLAGS=-mod=readonly
targets='^Test(DetachedTerminalCleanup|MaterializeCanceledRootRetainsDiscoveredResources|CodecDiscoversStoredMutationBeforeKeyWriteFailure|ProductionCallContextKeepsLegacyOwnership|IsolatedAcquisitionSurvivesProtectedCall|ForLoopHonorsBorrowedCursorDeclarations|Lifecycle_.*|FreshCursor.*|Acquire.*|PrivatePublicationAndDetachedResult|DrainAttemptsEveryReleaseInOrder|CapacityReservationAndConversion|OverlappingDetachedResults|LateMaterializerFactoryRollsBack)$'
for label in main feature; do
 (
  cd "$out/src-$label"
  cp "$here"/testdata/probes/*.go ownx1/
  go test -count=1 -v -run '^Test(Modern|Public)' ./ownx1 > "$out/$label-probes.txt"
  go test -race -count=1 ./ownx1 > "$out/$label-race.txt"
  go test -count=1 -v -run "$targets" . ./pkg/vm ./pkg/runtime ./pkg/engine/internal/session ./pkg/sdk ./pkg/internal/ownership ./pkg/internal/materialization > "$out/$label-targets.txt"
  if grep -qE 'no tests to run|FAIL|SKIP' "$out/$label-targets.txt"; then exit 1; fi
 )
done
cd "$out/src-feature"
go test -count=1 -v -run '^Test(RawVM.*|SuccessfulHost.*|GroupedWaitReleaseErrorsStayFailures)$' ./test/integration/vm > "$out/feature-delivery.txt"
grep -q '^--- PASS: TestSuccessfulHostCallDefersCleanupToDetachedResult' "$out/feature-delivery.txt"
