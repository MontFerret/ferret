# Reproducing the evidence

## Analyze the saved data first

Start in `docs/maintainers/architecture/own-x2i` with Bash and Go 1.27.4. The standard-library driver can check the committed rounds without regenerating Ferret. Use a fresh scratch directory with a simple absolute path. All output below stays outside the checkout. These commands describe replay of the evidence. The completed run's original budget and live guard remain external and must never be reinitialized.

```bash
set -eo pipefail
src=$PWD
repo=$(git rev-parse --show-toplevel)
scratch=$(mktemp -d)
scratch=$(cd "$scratch" && pwd -P)
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1 GOFLAGS=
export GOCACHE="$scratch/gocache" GOPROXY=off
bounded_command() { /usr/bin/perl -e 'alarm shift; exec @ARGV or die $!' "$@"; }
go test -count=1 -timeout=60s ./...
go vet ./...
go build -o "$scratch/lab" .
lab="$scratch/lab"
screen=(App/lazy1000 Cursor/lazy8 App/fixed App/native1000 Cursor/lazy128 App/scan1000)
"$lab" analyze survey <evidence/survey/samples.txt | diff - evidence/survey/summary.tsv
"$lab" analyze screen "${screen[@]}" <evidence/slot2/samples.txt | diff - evidence/slot2/summary.tsv
"$lab" analyze confirm <evidence/confirmation/samples.txt | diff - evidence/confirmation/summary.tsv
```

The [26-file manifest](evidence/survey/freeze.txt) covers the driver, tests, corpus and fixtures including the five unchanged files from X2f. Binary hashes depend on compiler and platform. The [host record](evidence/reference/host.txt) includes the base and policy hashes. Normalized saved text uses `$scratch` for temporary roots and trims trailing horizontal whitespace outside the raw sample streams. JSON event files use `gzip -n -9`.

## Generate the inputs

A full Git clone needs the exact [generated input pins](evidence/reference/generate.txt), the three revisions below and the dependency cache for the Go toolchains. See [X2g replay](https://github.com/MontFerret/ferret/blob/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g/replay.md#inputs) and [X2f historical objects](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/replay.md#inputs). The original host had the objects and toolchains locally. Use the exact revisions even if a PR moves.

```bash
g=062bbe7f43944ce9718470e0f6fcac6caef68184
f=bf7fc3f25af78b77f440b6dac0f16007ea09a05f
h=b7e5061206fdb59411c6bc999dab73a7ece15075
w="$scratch/w"
p="$scratch/slot2"
q="$scratch/qualification"
git clone --shared --no-checkout "$repo" "$scratch/ref"
git -C "$scratch/ref" checkout --detach "$g"
gdir="$scratch/ref/docs/maintainers/architecture/own-x2g"
fdir="$w/x2f-src/docs/maintainers/architecture/own-x2f"
git -C "$repo" show "$h:docs/maintainers/architecture/own-x2h/testdata/entry_test.go" >"$scratch/entry_test.go"
(cd "$gdir"
 go test -count=1 ./...
 go vet ./...
 bounded_command 600 go run . "$w" >"$scratch/generate.txt"
 bounded_command 300 go run ./cmd/freeze "$w" >"$scratch/sources.txt")
test "$(git -C "$w/x2f-src" rev-parse HEAD)" = "$f"
diff -u evidence/reference/sources.txt "$scratch/sources.txt"
head -n 21 evidence/survey/freeze.txt | shasum -a 256 -c -
tail -n 5 evidence/survey/freeze.txt | (cd "$fdir/bench/testdata" && shasum -a 256 -c -)
mkdir "$p" "$q"
ln -s "$w/x2f-src" "$p/x2f-src"
for arm in G NG view-G; do ln -s "$w/$arm" "$p/$arm"; done
```

The pinned generator creates its own detached X2f checkout inside the disposable clone's outputs. [The interrupted source listing](evidence/reference/interrupted.txt) matched the first 11 lines of the recovered full listing. The original G [focus](evidence/reference/focus.jsonl.gz) and [overlay](evidence/reference/witness.txt) checks used the same selections as the normal commands below before the survey.

## Survey and attempts

All measurements used a serial host and the driver command limit, with 120 s per process. Run measurement commands alone. The instrumented build checks outputs twice per application and invokes the inherited assertions with `2x`. Its benchmark clocks do not enter the analysis. The uninstrumented executable runs only the requested selection.

```bash
bounded_command 600 "$lab" build "$w" "$scratch/survey" G NG B0 >"$scratch/survey-build.txt" 2>&1
"$lab" run "$scratch/survey" 300s survey >"$scratch/survey.txt" 2>&1
bounded_command 150 "$lab" memory "$scratch/survey" G >"$scratch/survey-memory.txt" 2>&1
overlay_for_export() {
    printf '{"Replace":{"%s/pkg/internal/lifetime/x2h_test.go":"%s"}}\n' "$1" "$2" >"$3"
}
one="$scratch/slot1"
mkdir "$one"
cp -R "$w/G" "$one/C"
cp "$scratch/entry_test.go" "$one/"
(cd "$one" && git apply --unidiff-zero "$src/trials/1/wrapper.patch")
(cd "$one/C" && git apply --unidiff-zero "$src/trials/1/trial.patch")
overlay_for_export "$one/C" "$one/wrapper_test.go" "$one/overlay.json"
first='^Test(UnenteredScope|EnterNestsUnderEnclosing|EnterKeepsDestinationRule|IdleEndWins|AdmittedWins|ScopeLayout|WrappedEntry|CompleteScopeLayout)$'
code=0
(cd "$one/C" && go test -overlay="$one/overlay.json" -v -count=1 -timeout=120s -run "$first" ./pkg/internal/lifetime) >"$one/target.txt" 2>&1 || code=$?
test "$code" = 1
grep '^--- FAIL: TestCompleteScopeLayout ' "$one/target.txt"
cp -R "$w/G" "$p/C"
(cd "$p/C" && git apply --unidiff-zero "$src/trials/2/trial.patch")
overlay_for_export "$p/C" "$scratch/entry_test.go" "$p/overlay.json"
second='^Test(SpareAfterJoin|FirstUseRacesEnd|AdmittedWins|ScopeLayout|ScopeFirstAdmission|ScopeEarlyRelease|SiblingUnlink|RootTerminalsShareOneDrain|WrappedEntry|CX10PendingSettlement|CX11Retention|LiveChurn)$'
(cd "$p/C"
 go test -count=1 -timeout=120s -overlay="$p/overlay.json" -v -run "$second" ./pkg/internal/lifetime ./pkg/xqualification
 go test -v -count=1 -timeout=120s -race -run '^TestSpareAfterJoin$' ./pkg/internal/lifetime)
bounded_command 400 "$lab" build "$p" "$p/screen" G C >"$p/build.txt" 2>&1
"$lab" run "$p/screen" 180s screen "${screen[@]}" >"$p/screen.txt" 2>&1
bounded_command 150 "$lab" memory "$p/screen" G C >"$p/memory.txt" 2>&1
```

The [original witness failure](evidence/slot2/before-repair.txt) used the same second selection with [before-repair.patch](trials/2/before-repair.patch) on a clean G instead of the corrected patch. Its only failing test was TestSpareAfterJoin. It received no timing. The [selection record](design.md) describes the adapter, repair and stopping rule.

## Qualify the selected trial

These are the normal, race, compatibility, broader, migrated, inventory, export and vet commands. The pinned scripts are unchanged. The `X` and `M` names in their output refer to each view's ordinary and migrated trees. The scripts' exit statuses for the broader selections are saved inside `evidence/*.status`. Examine these and the case comparisons together.

```bash
cp -R "$w/NG" "$p/NC"
cp -R "$w/MG" "$p/MC"
for arm in NC MC; do (cd "$p/$arm" && git apply --unidiff-zero "$src/trials/2/trial.patch"); done
mkdir "$p/view-C"
ln -s ../C "$p/view-C/X"
ln -s ../MC "$p/view-C/M"
ln -s "$w/alpha" "$p/view-C/alpha"
ln -s "$w/B0" "$p/view-C/B0"
(cd "$gdir" && go build -o "$q/regress" ./cmd/regress)
(cd "$fdir" && go build -o "$q/api" ./cmd/api && go build -o "$q/inventory" ./cmd/inventory)
for arm in G C; do
  out="$q/$arm"
  view="$p/view-$arm"
  mkdir -p "$out/evidence"
  (cd "$out"
   bounded_command 480 bash "$fdir/qualify.sh" "$view"
   bounded_command 300 bash "$fdir/suite.sh" "$view" X
   bounded_command 300 bash "$fdir/migrated.sh" "$view"
   cat evidence/*.status)
  (cd -P "$p/$arm"
   go test -json -count=1 -timeout=120s ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification >"$out/focus.jsonl"
   overlay_for_export "$PWD" "$scratch/entry_test.go" "$out/overlay.json"
   go test -overlay="$out/overlay.json" -count=1 -timeout=120s -v -run '^TestWrappedEntry$' ./pkg/internal/lifetime >"$out/witness.txt"
   go test -overlay="$out/overlay.json" -race -count=3 -timeout=180s -v -run '^TestWrappedEntry$' ./pkg/internal/lifetime >"$out/witness-race.txt"
   test "$(grep -c '^--- PASS: TestWrappedEntry ' "$out/witness.txt")" = 1
   test "$(grep -c '^--- PASS: TestWrappedEntry ' "$out/witness-race.txt")" = 3
   code=0
   bounded_command 240 go vet ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/runtime ./pkg/engine ./pkg/stdlib/collections ./pkg/encoding/json ./pkg/review ./pkg/xqualification >"$out/vet.txt" 2>&1 || code=$?
   echo "focused go vet exit $code"
   code=0
   bounded_command 360 go vet ./... >"$out/vet-all.txt" 2>&1 || code=$?
   echo "all go vet exit $code")
  (cd "$fdir" && bounded_command 300 "$q/api" "$view") >"$out/api.txt" 2>&1
  grep -E '^(alpha|B0|X|added|removed) ' "$out/api.txt" >"$out/exports.txt"
done
"$q/regress" -added "$q/G/focus.jsonl" "$q/C/focus.jsonl"
for suite in X M; do
  "$q/regress" "$gdir/evidence/G/$suite.jsonl.gz" "$q/G/evidence/$suite.jsonl"
  "$q/regress" "$q/G/evidence/$suite.jsonl" "$q/C/evidence/$suite.jsonl"
done
(cd "$q/G" && bounded_command 300 bash "$fdir/suite.sh" "$w" B0)
cp "$q/G/evidence/B0.jsonl" "$q/C/evidence/"
for arm in G C; do
  (cd "$q/$arm" && "$q/inventory" >inventory.tsv)
  diff -u "$fdir/evidence/regressions.tsv" "$q/$arm/inventory.tsv"
  diff -u "$gdir/evidence/vet-G.txt" "$q/$arm/vet.txt"
done
diff -u "$q/G/vet-all.txt" "$q/C/vet-all.txt"
diff -u "$q/G/exports.txt" "$q/C/exports.txt"
```

The [six tree hashes](evidence/qualification/trees.txt) use the X2g SHA-256 definition. In each source root (`$w/G`, `$p/C`, `$w/NG`, `$p/NC`, `$w/MG` and `$p/MC`) run `find . -type f ! -path './pkg/x2fbench/*' -print0 | LC_ALL=C sort -z | xargs -0 shasum -a 256 | shasum -a 256`. The following cross-checks require the locally available minimum toolchain. No cross-built binary is run.

```bash
for arm in G C; do
  for target in minimum linux386; do
    (cd -P "$p/$arm"
     if [ "$target" = minimum ]; then export GOTOOLCHAIN=go1.26.0
     else export GOOS=linux GOARCH=386 CGO_ENABLED=0
     fi
     go version
     go env GOOS GOARCH CGO_ENABLED
     out="$q/compile/$arm-$target"
     mkdir -p "$out"
     bounded_command 360 go build ./pkg/...
     if [ "$target" = linux386 ]; then
       bounded_command 240 go vet ./pkg/internal/lifetime ./pkg/sdk ./pkg/runtime ./pkg/stdlib/collections ./pkg/review ./pkg/xqualification
     fi
     bounded_command 360 go test -c -o "$out/" ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/runtime ./pkg/stdlib/collections ./pkg/review ./pkg/xqualification
     test "$(find "$out" -name '*.test' -type f | wc -l)" -eq 7)
  done
done
```

## Confirmation

Follow the [frozen protocol](confirmation.md). Each build directory must be fresh. Check the audits, actual options, executable identities and the pre-freeze review before the first timing. The final directory contains the sole campaign builds. The separately built audit copies are never sampled. The driver reads `vm.loadavg` with macOS `sysctl`. There was no CPU pinning.

```bash
bounded_command 600 "$lab" build "$p" "$p/final" G C NG NC >"$p/final-build.txt" 2>&1
(cd "$p/final" && shasum -a 256 *.test)
"$lab" run "$p/final" 1200s confirm >"$p/confirmation.txt" 2>&1
"$lab" analyze confirm <"$p/confirmation.txt" >"$p/summary.tsv"
```
