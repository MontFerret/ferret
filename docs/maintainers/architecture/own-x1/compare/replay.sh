#!/usr/bin/env bash
# Run in the Git root with a fresh external output path.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
mkdir "${1:?supply a fresh output path}"
out=$(cd "$1" && pwd)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 GOFLAGS=-mod=readonly
labels=(march base main feature)
revisions=(5f387ebcfc956840d42a146f7a55f49766e809ff 7ddea06439c4110e5ae54be0cfb09849d267fc7b 6c656a22056df37da4103596ba31510b4801c0f6 8a328d479cdc6884420767fca009d9ba7d6b99c0)
go version
for i in 0 1 2 3; do
  label=${labels[i]}
  src=$out/src-$label
  mkdir "$src"
  git archive "${revisions[i]}" -- . ':!docs' | tar -xf - -C "$src"
  mkdir "$src/ownx1"
  cp "$here"/testdata/common/*.go "$src/ownx1/"
  if [[ $label == march ]]; then
    cp "$here"/testdata/march/*.go "$here"/../initial/testdata/historical/{plain,batch}_test.go "$src/ownx1/"
  else
    cp "$here"/testdata/current/*.go "$src/ownx1/"
  fi
  (
    cd "$src"
    go test -count=1 -v ./ownx1 > "$out/$label-tests.txt"
    go test -c -o "$out/$label.bin" ./ownx1
  )
done
cd "$out"
# Rotate the starting revision each round.
for round in {0..9}; do
  for offset in 0 1 2 3; do
    label=${labels[(round+offset)%4]}
    "./$label.bin" -test.run '^$' -test.bench '^Benchmark(Items|Ordinary)$' -test.benchmem -test.benchtime 150ms >> "$label.txt"
  done
done
go run "$here/../initial/testdata/analysis/summarize.go" 10 march=march.txt base=base.txt main=main.txt feature=feature.txt > table.md
go run "$here/../initial/testdata/analysis/summarize.go" 10 main=main.txt feature=feature.txt > paired.md
benchstat base.txt main.txt feature.txt | sed 's/[[:space:]]*$//' > contrast.txt
