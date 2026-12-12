#!/usr/bin/env bash
# Run from the repository root. Supply a NEW directory outside the checkout.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
mkdir "${1:?supply a fresh output directory}"
out=$(cd "$1" && pwd)
revision=5f387ebcfc956840d42a146f7a55f49766e809ff
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 GOFLAGS=-mod=readonly
mkdir "$out/source"
git archive "$revision" | tar -xf - -C "$out/source"
cd "$out/source"
mkdir ownx1
cp "$here"/testdata/{historical,shared}/*.go ownx1/
cp "$here"/testdata/probes/*.go .
go version
go test -count=1 -v -run '^TestX1' . > "$out/probes.txt"
go test -count=1 -v ./ownx1 > "$out/tests.txt"
go test -count=1 -race . ./ownx1 -run '^Test(X1|Graph|Lifecycle|Batch|External|Independent|DeliveryPanic|Reuse|Ordinary)' > "$out/race.txt"
go test -c -o "$out/check" ./ownx1
for i in {1..5}; do
  "$out/check" -test.v -test.run '^Test(GraphRetention|HeapRegisters)$' >> "$out/heap.txt"
done
for i in {1..10}; do
  "$out/check" -test.run '^$' -test.bench . -test.benchmem -test.benchtime 100ms >> "$out/bench.txt"
done
# Match benchmark names for the empty scope comparison, preserving original runs.
grep '^BenchmarkOrdinary/' "$out/bench.txt" > "$out/plain.txt"
sed -n 's/^BenchmarkInstalled\//BenchmarkOrdinary\//p' "$out/bench.txt" > "$out/scope.txt"
go run "$here/testdata/analysis/summarize.go" 10 March="$out/bench.txt" > "$out/summary.md"
benchstat "$out/plain.txt" "$out/scope.txt" | sed "s|$out/||g;s/[[:space:]]*$//" > "$out/contrast.txt"
