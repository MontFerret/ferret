#!/usr/bin/env bash
# After initial/replay.sh. Repeat its seven output assertions with the empty adapter.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$(cd "$1" && pwd)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 GOFLAGS=-mod=readonly
cd "$out/source"
mkdir -p ownx1installed
cp "$here"/../initial/testdata/historical/{plain,batch}_test.go ownx1installed/
sed 's/run := plain(t, w)/run := withBoundary(t, w, true)/' \
  "$here/../initial/testdata/shared/workloads_test.go" > ownx1installed/workloads_test.go
grep -q 'run := withBoundary(t, w, true)' ownx1installed/workloads_test.go
go test -count=1 -v -run '^TestOrdinary$' ./ownx1installed > "$out/installed-check.txt"
