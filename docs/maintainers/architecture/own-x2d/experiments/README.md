# Replaying OWN.X2d

Run from this directory in a Git checkout. [All nine commits](pins.tsv) must be present as objects. The historical X2c inputs live at the same path in separate commits. Keep both. In a shallow checkout fetch missing histories into local refs first, for example `git fetch origin refs/pull/1194/head:refs/own-x2d/astra refs/pull/1195/head:refs/own-x2d/fable`. A moved PR ref is insufficient if its pinned commit is missing.

[The generator](main.go) checks the pins and uses `git archive` and `tar` to create fresh trees. It refuses existing output trees. The [consumer](scopes.go), [result and assertion](migration.go) and [producer](producers.go) edits are executable Go source transforms against the exact baseline. [Templates](testdata) supply additional and replacement files. There is no dependency on a locally modified Ferret source file. This directory is a separate module. No root module or workspace edit is needed.

## Environment and compilation

Recorded on Darwin/arm64, Apple M2 Max, Go 1.27.4, module language version 1.26.0. Use a writable temporary directory and a populated Go module cache or allow normal Go dependency downloads. A C toolchain is required for race tests. Commands below use a POSIX-like shell with Go tooling.

```sh
export GOWORK=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly
export GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1
w=$(mktemp -d)
export GOCACHE="$w/cache"
go test ./...
go version
go vet ./...
go run . "$w/build"
go run ./cmd/api "$w/build" > "$w/api.txt"
(cd "$w/build/partner-B4" && go test -race -count=3 -v)
go run ./cmd/probe "$w/instrumented" > "$w/counts.txt"
```

[API](cmd/api/main.go) uses compiled export data, exported fields and method sets on values and pointers. It checks the exact removal allowlist, prints additions and builds a separate author module per oracle. [Counters](cmd/probe/main.go) generate another B4, instrument only its internal protocol and assert actual host invocation counts. Never benchmark the instrumented tree.

## Functional checks

```sh
for id in B4 S1 S2
do
  (cd "$w/build/$id" &&
    go test -count=1 -v -timeout=120s ./pkg/xqualification &&
    go test -race -count=3 -timeout=180s -skip 'LiveChurn|Retention' ./pkg/xqualification)
done
(cd "$w/build/B4" && go test -count=5 -v -run '^TestCX11Retention$' ./pkg/xqualification)
(cd "$w/build/B0" && go vet ./pkg/vm)
(cd "$w/build/B4" && go vet ./pkg/xqualification ./pkg/internal/lifetime ./pkg/vm ./pkg/sdk ./pkg/engine ./pkg/runtime ./pkg/stdlib/collections ./pkg/encoding/...)
```

Both generated VM vet invocations report the baseline debug index copy warnings. The suite below intentionally runs every arm even after a failure. The comparison inventory uses package terminal events and includes all failed leaf names. It separates the specification harness's synthetic panic events. No failing package becomes a pass.

```sh
mkdir "$w/suite"
for id in B0 B1 B2 B3 B1s S1 S2 B4
do
  (cd "$w/build/$id" &&
    go test -json -count=1 -timeout=90s ./pkg/runtime/... ./pkg/vm/... ./pkg/sdk/... \
      ./pkg/stdlib/... ./pkg/engine/... ./pkg/encoding/... ./test/integration/vm ./test/spec/...) \
      > "$w/suite/$id.log" 2>&1
  echo "$id $?"
done
go run ./cmd/regress "$w/suite" > "$w/regressions.txt"
```

See [results](../qualification.md) and [complete failure inventory](evidence/regressions.txt). Tests inside `pkg/xqualification` are intentionally separate from this regression selection. Instrumentation and benchmark packages are also outside it.

## Timing

```sh
go run ./cmd/measure "$w/build" > "$w/samples.txt"
go run ./cmd/analyze < "$w/samples.txt" > "$w/summary.txt"
go run ./cmd/analyze < evidence/samples.txt | diff -u evidence/summary.txt -
```

The [driver](cmd/measure/main.go) builds once, prints executable SHA-256 and size, checks each suite for two iterations, then interleaves fresh processes. Each round rotates the starting point in pairs and reverses the second order. `dup` reuses the B0 executable. B4 alone links adapters to frozen Astra and Fable sources, read with `git show`. The benchmark wrappers are shared across applicable builds. Build paths and build IDs can change binary hashes across replays.

[Analyzer](cmd/analyze/main.go) checks completion, counts and repeated observations before computing the [tables](evidence/summary.txt). [Raw observations](evidence/samples.txt) include UTC start stamps and benchmark iteration counts. See [performance](../performance.md) for scope, costs and exclusions.

## Assertion review

The independent review covered the uncommitted generator, assertion changes and additional focused fixtures on the pinned main policy. Recompute the recorded SHA-256 on macOS from this directory with LF checkouts.

```sh
(printf '%s\n' main.go migration.go producers.go scopes.go cmd/api/main.go
 find testdata/core testdata/replace testdata/scopes testdata/tests testdata/partner -name '*.go') |
 LC_ALL=C sort | xargs shasum -a 256 | shasum -a 256
```

## Targeted timing

Two shorter interleaved follow-ups reduce elapsed time between related arms and reuse the same executables. Run after the full campaign.

```sh
go run ./cmd/measure "$w/build" '^BenchmarkManaged$/^(scan|reverse)$' 100ms B1s B4 > "$w/private.txt"
go run ./cmd/analyze subset < "$w/private.txt"
go run ./cmd/measure "$w/build" '^BenchmarkVM$/^(fixed128|get128|nested)$' 100ms B0 B1s B4 dup > "$w/dispatch.txt"
go run ./cmd/analyze subset < "$w/dispatch.txt"
```
