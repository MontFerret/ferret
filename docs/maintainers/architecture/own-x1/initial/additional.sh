#!/usr/bin/env bash
# Follow replay.sh with its output directory as argument.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$(cd "$1" && pwd)
cd "$out/source"
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 GOFLAGS=-mod=readonly
cp "$here"/testdata/extra/*.go .
go test -count=1 -v -run '^Test(CaughtLoop|Rebind|Guarded)$' . | sed 's/[[:space:]]*$//' > "$out/extra.txt"
go test -count=1 -race -run '^Test(CaughtLoop|Rebind|Guarded)$' . > "$out/extra-race.txt"
# Reverse pair order every round. Use fresh processes and identical benchmark binary.
: > "$out/rotated.txt"
for i in {1..10}; do
  modes=(Ordinary Installed)
  if (( i % 2 == 0 )); then modes=(Installed Ordinary); fi
  for mode in "${modes[@]}"; do
    "$out/check" -test.run '^$' -test.bench "^Benchmark$mode$" -test.benchmem -test.benchtime 150ms >> "$out/rotated.txt"
  done
done
grep '^BenchmarkOrdinary/' "$out/rotated.txt" > "$out/plain.txt"
sed -n 's/^BenchmarkInstalled\//BenchmarkOrdinary\//p' "$out/rotated.txt" > "$out/scope.txt"
go run "$here/testdata/analysis/summarize.go" 10 plain="$out/plain.txt" scope="$out/scope.txt" > "$out/rotated.md"
(cd "$out" && benchstat plain.txt scope.txt) | sed 's/[[:space:]]*$//' > "$out/rotated-contrast.txt"
cp "$here"/testdata/pressure/*.go ownx1/
go test -count=1 -v -run '^TestPressure$' ./ownx1 > "$out/pressure.txt"
go test -count=1 -race -run '^TestPressure$' ./ownx1 > "$out/pressure-race.txt"
