# Replay and evidence guide

Use a full MontFerret/ferret clone with Git, Go and a C compiler. This run used darwin/arm64 on an Apple M2 Max with Go 1.27.4. [Host details](evidence/host.txt) · [input pins](evidence/pins.txt).

Two things differ from the X2f run and are deviations, not improvements. X2f used Go 1.27.5 on linux/amd64 with two pinned CPUs. This host has no CPU affinity control, and Go 1.27.4 was the installed toolchain. Every arm, including X, was rebuilt and measured here. No number from the X2f host is subtracted from, or compared with, a number from this one.

## Inputs

```sh
git fetch origin refs/pull/1200/head
git cat-file -e bf7fc3f25af78b77f440b6dac0f16007ea09a05f^{commit}
cd docs/maintainers/architecture/own-x2g
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1
go version
go test -count=1 ./...
go vet ./...
w=$(mktemp -d)/w
go run . "$w" >"$w.generate.txt"
go run ./cmd/freeze "$w" >evidence/sources.txt
```

The X2f generator also needs the historical objects named in [its own replay guide](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/replay.md#inputs). Fetch those exact commits if the clone lacks them.

The driver needs an empty or absent output directory. It adds a detached Git worktree of the pinned X2f commit at `$w/x2f-src`, checks that it is clean, and runs X2f's own generator from it. That produces alpha, B0, B4, F, X, N and M exactly as X2f did. The driver then derives:

| Tree | Content |
|---|---|
| R | X plus [Stage A](testdata/stage-a) |
| G | R plus [Stage B](testdata/stage-b) and the [guard edit](integrate.go). The final candidate. |
| NG | G with the `Automatic` constant set to false, as X2f derived N from X |
| MG | G plus X2f's X-to-M test migration, applied file by file |
| view-R, view-G | Symbolic links that present a candidate under the tree names X2f's scripts expect |

`cmd/freeze` fails unless the seven inherited trees have the digests X2f recorded. An overlay may replace only the two lifetime sources. Any other collision stops generation, as does a migration that touches a file the candidate changed. Remove the worktree afterwards with `git worktree remove --force "$w/x2f-src"`.

## Verification

X2f's pinned scripts and tools run unchanged from the pinned checkout. They write to `evidence/` under the current directory, so each tree gets its own directory.

```sh
here=$PWD
x2f=$w/x2f-src/docs/maintainers/architecture/own-x2f
for id in X R G; do
  view=$w; [ $id = X ] || view=$w/view-$id
  mkdir -p "$w/q/$id/evidence"; cd "$w/q/$id"
  bash "$x2f/qualify.sh" "$view"
  [ $id = R ] || { bash "$x2f/suite.sh" "$view" X; bash "$x2f/migrated.sh" "$view"; }
done
cd "$w/q/X" && bash "$x2f/suite.sh" "$w" B0 && cp evidence/B0.jsonl ../G/evidence/
cd "$here"
for id in X R G; do (cd "$w/$id" && go test -json -count=1 -timeout=120s ./pkg/internal/lifetime ./pkg/review ./pkg/xqualification) >"$w/q/$id/focus.jsonl"; done
go run ./cmd/regress -added "$w/q/X/focus.jsonl" "$w/q/R/focus.jsonl"
go run ./cmd/regress -added "$w/q/X/focus.jsonl" "$w/q/G/focus.jsonl"
go run ./cmd/regress "$w/q/X/evidence/X.jsonl" "$w/q/G/evidence/X.jsonl"
go run ./cmd/regress "$w/q/X/evidence/M.jsonl" "$w/q/G/evidence/M.jsonl"
(cd "$x2f" && go build -o "$w/inventory" ./cmd/inventory && go build -o "$w/api" ./cmd/api)
(cd "$w/q/G" && "$w/inventory") | diff - <(git show bf7fc3f25af78b77f440b6dac0f16007ea09a05f:docs/maintainers/architecture/own-x2f/evidence/regressions.tsv)
(cd "$x2f" && "$w/api" "$w/view-G")
go run ./cmd/probe "$w"
```

`suite.sh` exits zero and records the test status, which is nonzero for X and for G: the broader selection has X2f's expected migration and scope failures. `cmd/regress` compares two raw runs by case identity, outcome and normalized failure text, and exits nonzero on any difference. With `-added` it also lists, and accepts, cases that only the candidate has and that passed. The pinned inventory tool then classifies G's run with X2f's own rules, and the result must equal X2f's committed inventory byte for byte. The pinned API tool treats the view's `X` as the candidate.

Linux/386 was checked by compilation only:

```sh
cd "$w/G"
GOOS=linux GOARCH=386 CGO_ENABLED=0 go build ./pkg/...
GOOS=linux GOARCH=386 CGO_ENABLED=0 go vet ./pkg/internal/lifetime ./pkg/sdk ./pkg/runtime ./pkg/stdlib/collections ./pkg/review ./pkg/xqualification
GOOS=linux GOARCH=386 CGO_ENABLED=0 go test -c -o "$w/386/" ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/runtime ./pkg/stdlib/collections ./pkg/review ./pkg/xqualification
```

## Measurement

Run after every check has finished, with nothing else of yours running. Record the load first. The driver records it again at the start of every round.

```sh
cd "$here"
go build -o "$w/bench" ./bench
"$w/bench" "$w" build X R G NX NG B0 >evidence/build.txt 2>&1
"$w/bench" "$w" run 150ms X R G dup=G NX NG B0 >evidence/samples.txt 2>&1
"$w/bench" "$w" analyze R/X G/R G/X X/NX G/NG G/dup=G X/B0 G/B0 <evidence/samples.txt >evidence/summary.tsv
"$w/bench" "$w" analyze R/NX NG/NX dup=G/X dup=G/R NG/R NX/X NG/G <evidence/samples.txt >evidence/replicates.tsv
```

`build` installs X2f's fixture files unchanged from the pinned checkout, runs every fixture once with physical assertions enabled, then builds one timed executable per arm without them. `run` executes 16 rounds. Each round starts every arm as a fresh process, in an order that rotates and alternately reverses. `dup=G` runs G's own executable again as the noise control. NX and NG link only acquisition-free fixtures. B0 runs constant execution and the two engine rows only. `analyze` rejects a log with a missing row, a wrong order, a false duplicate or two arms sharing one executable. It pairs observations within each round before taking medians and quartiles.

`focus WORKLOAD TIME ARM...` runs one row for the same 16 rounds. The [preliminary screens](evidence/screen) and the follow-up used it. The decomposition and the profiles are diagnostics and ran after the campaign, never beside it.

```sh
"$w/bench" "$w" focus Count/borrow8 600ms G R X dup=G NX NG >evidence/followup/borrow8.txt 2>&1
"$w/bench" "$w" analyze G/X dup=G/X G/R R/X X/NX G/NG NG/NX G/dup=G <evidence/followup/borrow8.txt >evidence/followup/borrow8.tsv
go run ./cmd/decompose "$w" >evidence/decompose.txt 2>&1
go run ./cmd/mutate "$w" >evidence/mutations.txt 2>&1
```

`cmd/mutate` always exits zero. Read its output: a block with three `ok` lines is an undetected mutation. One of its ten detections depends on scheduling.

## Committed evidence

Logs were copied from the work directory with its absolute path replaced by `$w`. Nothing else was edited. The summaries reproduce from the committed samples with the `analyze` commands above. The [oracle run on X](evidence/oracle-X.txt), [escape decisions](evidence/escape.txt) and the profiles were produced by one-off commands on scratch copies. Each file states what was run.

Three freezes exist, and only test files differ between the last two.

| Freeze | What ran on it |
|---|---|
| [Pre-review](evidence/pre-review/sources.txt) | The first review pass and the screens under `evidence/screen`. |
| [Campaign](evidence/campaign-freeze/sources.txt) | The timed campaign, the follow-up and the profiles. Its qualification log, case comparison and mutation notes are kept beside it. |
| [Final](evidence/sources.txt) | Every qualification file outside those two directories, the counters, the escape decisions, the mutation run and the diagnostic. |

An executable's hash includes its build path. The final trees were copied to the campaign's work directory path and rebuilt there, and [all twelve hashes equal the campaign's](evidence/rebuild.txt). To repeat that check, generate the final freeze, measure, and compare the `binary` lines of `build.txt` with those in `samples.txt`.
