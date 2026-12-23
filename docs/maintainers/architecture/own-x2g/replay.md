# Replaying OWN.X2g

Use a full Ferret clone, Go 1.27.4, Git, Bash, tar, sha256sum, NUL-aware
find/sort/xargs and a C compiler. [Host details](evidence/host.txt) record the
Apple M2 Max run. Current main and the historical policy base both resolved
to `6c656a22056df37da4103596ba31510b4801c0f6`, with no intervening drift.
All [replay objects](evidence/pins.txt) were available locally. If an object
is missing, fetch its exact revision from origin before cloning the disposable
history. The historical generator also creates F and B4 as intermediates.
Neither participates in this campaign.

## Inputs and builds

Start at the new research module. Keep the layout below, including the names
`history` and `exports`. The linked history clone is temporary and depends on
the source clone's objects. Do not prune them during replay. The evidence
directory below is new and separate from the archived results.

```bash
set -eu
g=$PWD
repo=$(git rev-parse --show-toplevel)
t=$(mktemp -d)
w=$t/exports
e=$t/results
x=$t/history/docs/maintainers/architecture/own-x2f
pin=bf7fc3f25af78b77f440b6dac0f16007ea09a05f
mkdir -p "$w" "$e"
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1 GOCACHE="$t/cache"
git clone --quiet --local --shared --no-checkout "$repo" "$t/history"
git -C "$t/history" checkout --quiet --detach "$pin"
(cd "$x"; go run . "$w" > "$e/pins.txt"; bash freeze.sh "$w" > "$e/freeze-original.txt")
diff -u "$x/evidence/pins.txt" "$e/pins.txt"
diff -u <(tail -n +3 "$x/evidence/sources.txt") <(tail -n +3 "$e/freeze-original.txt")
sha256sum -c evidence/inputs.txt
go test -count=1 ./...
go vet ./...
```

The pinned [freeze](evidence/freeze-original.txt) matches the historical
exports and generator hashes. Only the host Go version line differs.
The first baseline build encountered a [cache permission error](evidence/cache-error.txt).
The isolated cache above worked. Keep the baseline before implementing
the stages. In a replay the generator is already present.

```bash
screen() {
  "$1/x2f-X.test" -test.run='^$' \
    -test.bench='^Benchmark(VM|Count|Reverse|Engine|Destination)$/^(constant|nested17|scan8|borrow8|host2|reuse|success)$' \
    -test.benchmem -test.benchtime=60ms -test.cpu=2 -test.count=3
}
(cd "$x"; go run ./bench "$w" build X > "$e/baseline-build.txt" 2>&1; screen "$w" > "$e/screen-X.txt")
mv "$w/X/pkg/x2fbench" "$t/baseline-fixtures"
```

Use the following functions to reuse X2f's selectors verbatim.
The historical scripts write under the caller's evidence directory.
Each view aliases one complete stage as X for those tools. Only the
migrated selection sees the test-only M copy.

```bash
qualify() {
  mkdir -p "$e/$1/evidence"
  (cd "$e/$1"; bash "$x/qualify.sh" "$2")
}
broad() {
  (cd "$e/$1"; bash "$x/suite.sh" "$w" "$1"; bash "$x/migrated.sh" "$2"; cat evidence/*.status)
  (cd "$x"; go run ./cmd/api "$2" > "$e/api-$1.txt" 2>&1)
}
stage() {
  go run . "$w" "$1"
  mkdir "$t/view-$1"
  ln -s "$w/$1" "$t/view-$1/X"
}
stage_screen() {
  (cd "$x"; go run ./bench "$t/view-$1" build X > "$e/$1/build.txt" 2>&1
   screen "$t/view-$1" > "$e/screen-$1.txt")
}
qualify X "$w"
broad X "$w"
(cd "$x"; go run ./cmd/probe "$w" > "$e/probe-X.txt" 2>&1)
stage R
qualify R "$t/view-R"
stage_screen R
mv "$w/R/pkg/x2fbench" "$t/fixed-fixtures"
go run ./cmd/probe "$x" R > "$e/probe-R.txt" 2>&1

stage G
for id in M-G N-X N-G; do go run . "$w" "$id"; done
for id in alpha B0; do ln -s "$w/$id" "$t/view-G/$id"; done
ln -s "$w/M-G" "$t/view-G/M"
go run ./cmd/probe "$x" G > "$e/probe-G.txt" 2>&1
qualify G "$t/view-G"
broad G "$t/view-G"
diff -u <(grep -E 'entries|removed|added' "$e/api-X.txt") <(grep -E 'entries|removed|added' "$e/api-G.txt")
go run ./cmd/delta "$e/X/evidence/X.jsonl" "$e/G/evidence/G.jsonl"
go run ./cmd/delta "$e/X/evidence/M.jsonl" "$e/G/evidence/M.jsonl"
```

The unmodified [qualification script](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/qualify.sh)
runs normal tests once and race tests three times with the recorded filter.
The broader script writes the test exit code to a status file. Check it
explicitly. A compiler failure or timeout does not establish a matching
regression. The comparator also accepts archived .jsonl.gz files.

## Additional checks and timing

```bash
for id in X G; do
  (cd "$w/$id"
   go vet ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/runtime ./pkg/engine \
     ./pkg/stdlib/collections ./pkg/encoding/json ./pkg/review ./pkg/xqualification \
     > "$e/vet-$id.txt" 2>&1 || echo "vet exit $?" >> "$e/vet-$id.txt"
   make compile-32bit > "$e/386-$id.txt" 2>&1
   go build -gcflags='github.com/MontFerret/ferret/v2/pkg/...=-m=2' \
     ./pkg/vm ./pkg/stdlib/collections ./pkg/sdk > "$t/escape-$id.txt" 2>&1)
done
diff -u "$e/vet-X.txt" "$e/vet-G.txt"
(cd "$w/G"; GOTOOLCHAIN=go1.26.0 go test -v -count=1 -timeout=120s \
  ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification)
GOTOOLCHAIN=go1.26.0 go test -count=1 ./...
for tree in X R G N-X N-G M M-G; do
  (cd "$w/$tree"; export LC_ALL=C
   find . -type f ! -path './pkg/x2fbench/*' -print0 | sort -z | xargs -0 sha256sum | sha256sum | sed "s/  -/  $tree/")
done > "$e/sources.txt"
diff -u evidence/sources.txt "$e/sources.txt"
stage_screen G
go run ./bench "$w" build X G R N-X N-G > "$e/build.txt" 2>&1
```

Inspect all ten preflights and stop other jobs before starting. The executable
digests depend on absolute paths and toolchain. The [benchmark guide](bench/README.md)
defines the paired estimators and the duplicate check. No CPU affinity was set.

```bash
go run ./bench "$w" run 150ms > "$e/samples.txt" 2>&1
go run ./bench "$w" analyze < "$e/samples.txt" > "$e/summary.tsv"
go run ./bench "$w" analyze < evidence/samples.txt | diff -u evidence/summary.tsv -
```

After timing, inspect actual compiled call sites separately. The escape
reports extract matching allocation and inlining lines from the package
compiler logs above. The fixture report filters the following diagnostics
for the standalone call, escaping callback and devirtualization decisions.

```bash
for id in X G; do
  (cd "$w/$id"; go test -c -o "$t/check-$id.test" \
    -gcflags='github.com/MontFerret/ferret/v2/pkg/x2fbench=-m=2' \
    ./pkg/x2fbench > "$t/fixture-$id.txt" 2>&1)
  go tool objdump -s '/(lifetime.Open|runtime.ForEach|collections.reverseList|collections.Count|vm.\(\*execState\).iterate|lifetime.\(\*Boundary\).Stop|lifetime.\(\*Boundary\).Detach)$' \
    "$w/x2g-$id.test" | grep -E '^TEXT|CALL|CAS[A-Z]*[[:space:]]'
done
```

To inspect early layout attempts, use a separate temporary copy of the
module, replace compact.go with the corresponding archived text file and
regenerate from X. The pre-literal variants use the probe anchor
`run := new(execution)` in place of `run := &execution{`.
The literal-only variant had a compiler check only. Keep earlier input
trees apart from qualified final exports.

The supplemental direct transfer competition uses a test-only overlay.

```bash
for id in R G; do
  printf '{"Replace":{"%s/pkg/internal/lifetime/competition_test.go":"%s/testdata/competition_test.go"}}\n' "$w/$id" "$g" > "$t/$id.overlay"
  (cd "$w/$id"
   go test -overlay="$t/$id.overlay" -v -count=1 -run '^TestTransferDuringDetach$' ./pkg/internal/lifetime
   go test -overlay="$t/$id.overlay" -race -count=3 -v -run '^TestTransferDuringDetach$' ./pkg/internal/lifetime)
done
```

The one follow-up and control investigation used the following commands.

```bash
go run ./bench "$w" focus Count/borrow8 500ms > "$e/focus.txt" 2>&1
go run ./bench "$w" analyze < "$e/focus.txt" > "$e/focus.tsv"
diff -u <(grep '^binary ' "$e/samples.txt") <(grep '^binary ' "$e/focus.txt")
cd "$w"
for id in N-X N-G; do
  echo "$id"
  (cd "$id"; sha256sum pkg/stdlib/collections/count.go pkg/runtime/iterator.go pkg/x2fbench/{common,ordinary,x2f}_test.go)
  go tool objdump -s '/(runtime.ForEach(Iter)?|stdlib/collections.Count(.func1)?|x2fbench.\(\*host\).Iterate|x2fbench.\(\*rows\).Next|x2fbench.BenchmarkCount.func1)$' "x2g-$id.test" > "$t/$id.asm"
  awk '/^TEXT/ {print $2;next} {print $1,$4,($4=="CALL"?$5:"-")}' "$t/$id.asm" > "$t/$id.ops"
  sha256sum "$t/$id.ops"
  grep -E '^TEXT|CALL' "$t/$id.asm" | sed 's/[[:blank:]]*$//'
done > "$e/control.txt"
diff -u "$t/N-X.ops" "$t/N-G.ops" || test "$?" -eq 1
```
