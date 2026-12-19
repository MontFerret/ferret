#!/bin/bash
# Run from own-x2h with a fresh evidence destination outside the exports.
set -eu
w=$1
g=$2/docs/maintainers/architecture/own-x2g
f=$w/x2f-src/docs/maintainers/architecture/own-x2f
q=$3
here=$PWD
mkdir "$q"
(cd "$w/tools" && go build -o "$q/regress" ./cmd/regress && go build -o "$q/probe" ./cmd/probe)
(cd "$f" && go build -o "$q/api" ./cmd/api && go build -o "$q/inventory" ./cmd/inventory)

for id in G H; do
  echo "qualify $id"
  out=$q/$id
  view=$w/view-$id
  mkdir -p "$out/evidence"
  (
    cd "$out"
    bash "$f/qualify.sh" "$view"
    bash "$f/suite.sh" "$view" X
    bash "$f/migrated.sh" "$view"
    cat evidence/*.status
  )
  (
    cd "$w/$id"
    go test -json -count=1 -timeout=120s ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification >"$out/focus.jsonl"
    printf '{"Replace":{"%s/pkg/internal/lifetime/x2h_test.go":"%s/testdata/entry_test.go"}}\n' "$PWD" "$here" >"$out/overlay.json"
    go test -overlay="$out/overlay.json" -count=1 -v -run '^TestWrappedEntry$' ./pkg/internal/lifetime >"$out/witness.txt"
    grep -q '^--- PASS: TestWrappedEntry ' "$out/witness.txt"
    go test -overlay="$out/overlay.json" -race -count=3 -v -run '^TestWrappedEntry$' ./pkg/internal/lifetime >"$out/witness-race.txt"
    test "$(grep -c '^--- PASS: TestWrappedEntry ' "$out/witness-race.txt")" = 3
    status=0
    go vet ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/runtime ./pkg/engine ./pkg/stdlib/collections ./pkg/encoding/json ./pkg/review ./pkg/xqualification >"$out/vet.txt" 2>&1 || status=$?
    echo "$id vet exit $status"
  )
  (cd "$f" && "$q/api" "$view") >"$out/api.txt" 2>&1
  "$q/probe" "$w" "$id" >"$out/probe.txt" 2>&1
done

"$q/regress" "$q/G/focus.jsonl" "$q/H/focus.jsonl" >"$q/compare-focus.txt"
for suite in X M; do
  "$q/regress" "$g/evidence/G/$suite.jsonl.gz" "$q/G/evidence/$suite.jsonl" >"$q/drift-$suite.txt"
  "$q/regress" "$q/G/evidence/$suite.jsonl" "$q/H/evidence/$suite.jsonl" >"$q/compare-$suite.txt"
done
(cd "$q/G" && bash "$f/suite.sh" "$w" B0)
for id in G H; do
  if [ "$id" = H ]; then cp "$q/G/evidence/B0.jsonl" "$q/H/evidence/"; fi
  (cd "$q/$id" && "$q/inventory" >inventory.tsv)
  diff -u "$f/evidence/regressions.tsv" "$q/$id/inventory.tsv"
done
diff -u "$q/G/vet.txt" "$q/H/vet.txt"
for id in G H; do
  diff -u "$g/evidence/vet-G.txt" "$q/$id/vet.txt"
  grep 'physical .*ownership' "$q/$id/probe.txt" >"$q/$id/counts.txt"
  grep -E '^(alpha|B0|X|added|removed) ' "$q/$id/api.txt" >"$q/$id/exports.txt"
done
diff -u "$q/G/exports.txt" "$q/H/exports.txt"
diff -u "$q/G/counts.txt" "$q/H/counts.txt"
echo 'Inventories and compiled exports agree.'
