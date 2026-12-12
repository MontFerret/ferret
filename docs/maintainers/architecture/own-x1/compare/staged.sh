#!/usr/bin/env bash
# Isolated internal API only, using the archives from replay.sh.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$(cd "$1" && pwd)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 GOFLAGS=-mod=readonly
for label in main feature; do
 (
  cd "$out/src-$label"
  mkdir -p pkg/ownx1stage
  cp "$here"/testdata/staged/*.go pkg/ownx1stage/
  go test -race -count=1 -v ./pkg/ownx1stage > "$out/$label-stage-test.txt"
  go test -c -o "$out/$label-stage.bin" ./pkg/ownx1stage
  : > "$out/$label-stage.txt"
 )
done
cd "$out"
for round in {1..10}; do
  order=(main feature)
  if ((round%2==0)); then order=(feature main); fi
  for label in "${order[@]}"; do
    "./$label-stage.bin" -test.run '^$' -test.bench '^BenchmarkStaged$' -test.benchmem -test.benchtime 150ms >> "$label-stage.txt"
  done
done
go run "$here/../initial/testdata/analysis/summarize.go" 10 main=main-stage.txt feature=feature-stage.txt > staged.md
