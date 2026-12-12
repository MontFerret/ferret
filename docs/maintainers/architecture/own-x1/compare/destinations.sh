#!/usr/bin/env bash
# Follow comparison replay.sh using its external output directory.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$(cd "$1" && pwd)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 GOFLAGS=-mod=readonly
for label in main feature; do
 (
  cd "$out/src-$label"
  mkdir -p pkg/ownx1dest
  cp "$here"/testdata/destinations/*.go pkg/ownx1dest/
  go test -race -count=1 -v -run '^TestReverseAtCapacity$' ./pkg/ownx1dest | tee "$out/$label-destinations.txt"
  go test -race -count=1 -v -run '^Test(ManagedDefaultQueryModifiers|BuildCollection.*)$' ./pkg/runtime > "$out/$label-helpers.txt"
  grep -q '^--- PASS: TestManagedDefaultQueryModifiers' "$out/$label-helpers.txt"
  grep -q '^--- PASS: TestBuildCollectionManagedDestination ' "$out/$label-helpers.txt"
 )
done
