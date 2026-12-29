# Replaying OWN.X2e

Use a complete local Ferret checkout, Go 1.26 or later, Git, tar and a C compiler for race tests. Run from this directory. The [module](go.mod) owns only research tools. Generated source and binaries live outside the checkout. The recorded host used [these settings](evidence/environment.txt) and a fresh dedicated Go build cache, reusing it for every arm.

## Frozen inputs

| Role | Commit |
| --- | --- |
| Released alpha.64 | `e48730424a7c1466c81b4fb34c826180b9c65be3` |
| B0 | `e11ab2346763e0e873b0bea35af2b45122571aee` |
| Policy and branch base | `6c656a22056df37da4103596ba31510b4801c0f6` |
| A-B1s and A-B4 | `19b37765288d1c1074fefa0de7c48fa5eb4af083` |
| F-S3 | `c99aed82dd381b7eff5e60748b81e2ffeb4a19e9` |

Both draft heads and main matched the preparation pins on the initial remote check. Keep the two X2d directories separate. The [Astra pins](https://github.com/MontFerret/ferret/blob/19b37765288d1c1074fefa0de7c48fa5eb4af083/docs/maintainers/architecture/own-x2d/experiments/pins.tsv) must all resolve, including both X2c histories. A shallow clone may need additional refs. Check the actual object IDs, since PR heads can move.

The original packet SHA-256 was `817b68b20d8809e43c4eb51e1cdc8d4daf43a02cdc2a053ff0f5fe09b3690773`. Both [reference files](testdata/reference) are byte-for-byte copies. The packet's Linux runs and published X2d timings are not samples in this study.

```sh
set -eu
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1
repo=$(git rev-parse --show-toplevel)
e=$PWD
w=$(mktemp -d)
export GOCACHE="$w/cache"
b="$w/exports"
a="$w/A/docs/maintainers/architecture/own-x2d/experiments"
f="$w/F/docs/maintainers/architecture/own-x2d/experiments"
git clone -q --shared --no-checkout "$repo" "$w/A"
git -C "$w/A" checkout -q --detach 19b37765288d1c1074fefa0de7c48fa5eb4af083
git clone -q --shared --no-checkout "$repo" "$w/F"
git -C "$w/F" checkout -q --detach c99aed82dd381b7eff5e60748b81e2ffeb4a19e9
(cd "$a" && GIT_DIR="$w/A/.git" go run . "$b" alpha B0 B1s B4)
(cd "$f" && go run ./cmd/x2d -work "$w/fable2" tree)
cp testdata/reference/*.go "$f/qual/"
```

The Fable tree step writes in its own disposable clone. Its other generated builds are unused. Explicit `GIT_DIR` avoids an empty archive when the Astra generator runs under a nested directory on this Git version. Keep the source checkout available while using the shared clones.

## Controls before adaptation

```sh
for spec in s3:TestX2eSettlementRight off:TestX2eSettlementRight s3:TestReview
do
  mode=${spec%:*}
  name=${spec#*:}
  pat="^$name"
  if test "$name" != TestReview; then pat="$pat$"; fi
  status=0
  (cd "$f" && OWNX2D_SCOPE=$mode go test -race -count=1 -v \
    -modfile="$w/fable2/mods/b4.mod" -tags=ownx2d_managed,ownx2d_stripped \
    -run "$pat" ./qual) >"$w/F-$mode-$name.txt" 2>&1 || status=$?
  echo "$spec exit $status"
done
go test ./...
go vet ./...
go run . "$b" "$f" "$a"
status=0
(cd "$b/X2e" && go test -race -v -count=1 -timeout=90s ./pkg/x2e/unchanged) \
  >"$w/unchanged.txt" 2>&1 || status=$?
echo "unchanged exit $status"
(cd "$b/X2e" && go test -race -v -count=1 -run '^TestHiddenPair$' ./pkg/x2e/qual)
```

Inspect the named assertions in [the evidence map](../qualification.md). Reference outcomes in order are 0, 1, 1 and X2e unchanged exits 1. A race, build error, panic, timeout or unrelated failure cannot satisfy a negative control. HiddenPair succeeds when it reproduces the ambiguity. Exclude it from positive counts.

[The generator](main.go) refuses an existing X2e directory. It copies A-B1s, imports three structural VM files and selected consumer bodies from A-B4, then applies the [ledger changes](ledger.go), [return protocol](testdata/candidate/pkg/internal/lifetime), [consumer wiring](consumers.go), [fixtures](fixtures.go), [adaptations](controls.go) and [inherited assertions](inherit.go). No dependency on an edited production tree. Inspect the generated change with `diff -ru "$b/B1s" "$b/X2e"`.

## Qualification

```sh
(cd "$b/X2e" && go test -count=1 -timeout=90s -skip 'HiddenPair' -v \
  ./pkg/x2e/qual ./pkg/xqualification)
(cd "$b/X2e" && go test -race -v -count=3 -skip 'HiddenPair|LiveChurn|CX11Retention' \
  -timeout=150s ./pkg/x2e/qual ./pkg/xqualification)
(cd "$b/X2e" && go vet ./pkg/internal/lifetime ./pkg/x2e/qual ./pkg/xqualification \
  ./pkg/runtime ./pkg/sdk ./pkg/stdlib/collections ./pkg/engine)
for id in B0 X2e; do
  (cd "$b/$id" && go vet ./pkg/vm) || echo "$id VM vet exit $?"
done
go run "$b/tools/api.go" "$b" "$a"
(cd "$b/partner-X2e" && go test -race -v -count=3 ./...)
for id in B0 B1s B4 F-S3 X2e
do
  dir="$b/$id"
  tags=""
  if test "$id" = F-S3; then
    dir="$w/fable2/trees/b4"
    tags="-tags=ownx2d_managed,ownx2d_stripped"
  fi
  status=0
  (cd "$dir" && OWNX2D_SCOPE=s3 go test -json -count=1 -timeout=120s $tags \
    ./pkg/runtime/... ./pkg/vm/... ./pkg/sdk/... ./pkg/stdlib/... ./pkg/engine/... \
    ./pkg/encoding/... ./test/integration/vm ./test/spec/...) >"$w/$id.jsonl" 2>&1 || status=$?
  echo "$id exit $status"
done
go run "$b/tools/regress.go" "$w"
```

The API and regression commands are generated from Astra's analyzers. The former compares compiled exports including value and pointer method sets. The latter requires terminal package events, separates the spec harness's synthetic failures, and prints every failing leaf with one abbreviated diagnostic per name. The raw JSON logs stay disposable. In their native filenames and traces `B1s` and `B4` mean **A-B1s** and **A-B4**. Fable's patched b4 export appears only as **F-S3** or as the separately labeled off control.

## Timing

After the correctness gates, run on an otherwise idle machine. Use one fresh binary directory. Never time the instrumented build.

```sh
go run ./cmd/measure prepare "$w" "$w/bench" "$a" >"$w/preflight.txt"
go run ./cmd/measure run "$w" "$w/bench" "$a" >"$w/samples.txt"
go run ./cmd/analyze <"$w/samples.txt" >"$w/summary.txt"
go run ./cmd/analyze <evidence/samples.txt | diff -u evidence/summary.txt -
```

[Preparation](cmd/measure/main.go) makes isolated copies, builds once, checks ordinary results and physical work, then smoke tests two iterations. The original [preflight](evidence/preflight-first.txt) built and checked all timed binaries before the separate instrumentation transform rejected an ambiguous anchor. After narrowing that anchor, `go run ./cmd/measure probe "$w" "$w/bench" "$a"` rebuilt just the [untimed probe](evidence/probe.txt) with a fresh probe directory. A clean prepare runs both steps. A failed shell timing launch is [retained](evidence/timing-launch-error.txt). The campaign used `/usr/bin/time -p` and the unchanged five executables.

The [analyzer](cmd/analyze/main.go) requires one complete sample per applicable row and round, and rejects duplicate or malformed data. It reports per-arm medians, within-round relative and absolute changes, and quartiles computed as the medians of the two halves. Interpret these using the [performance record](../performance.md).

A second clean `prepare` in a [fresh directory](evidence/preflight-clean.txt) passed all five builds, two-iteration smoke runs and the separate probe. Its rebuilt executables were outside the timed campaign. The [first analysis](evidence/footer-error.txt) rejected the shell timing footer. The three timing lines are preserved in [environment.txt](evidence/environment.txt) and all benchmark rows are preserved in [samples.txt](evidence/samples.txt).

For the narrow diagnostic after timing, add a test file only to the disposable X2e measurement copy. The already-built executable stays unchanged.

```sh
cp testdata/bench/diagnose.go "$w/bench/X2e/pkg/vm/xmeasure/diagnose_test.go"
(cd "$w/bench/X2e" && go test -run '^$' -bench '^BenchmarkDiagnostic$' \
  -benchmem -count=8 -benchtime=100ms -cpu=2 ./pkg/vm/xmeasure) >"$w/diagnose.txt"
benchstat "$w/diagnose.txt"
```

The optional benchstat command summarizes the separate [diagnostic samples](evidence/diagnose.txt).

## Final regeneration check

With the paths above and a fresh destination, regenerate from Astra and compare the candidate and both generated tools. [The final race pass](evidence/clean-race.txt) includes retention and churn.

```sh
(cd "$a" && GIT_DIR="$w/A/.git" go run . "$w/clean-exports" B1s B4)
go run . "$w/clean-exports" "$f" "$a"
diff -qr "$b/X2e" "$w/clean-exports/X2e"
diff -qr "$b/tools" "$w/clean-exports/tools"
(cd "$w/clean-exports/X2e" && go test -race -v -count=1 -skip 'HiddenPair' \
  -timeout=150s ./pkg/x2e/qual ./pkg/xqualification)
```
