# Replay

Use Bash, Git, a Go installation with a C compiler and the full repository history. The [host and hashes](evidence/host.txt) record this run. The first four Git hashes are the main base, its REVIEW.md blob, X2g and X2f. `go env` printed an empty GOMAXPROCS field. The explicit process environment, driver output and benchmark suffixes show two Ps.

## Generate and qualify

Start in the root of the X2h branch. Ensure the historical objects in [the generator log](evidence/generator.txt) exist locally. If needed, fetch the exact missing SHA from origin. See [X2f inputs](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/replay.md#inputs). The scratch clone borrows Git objects from this checkout. Keep it available for the whole replay.

```sh
set -eu
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1 GOFLAGS=
go version
scratch=$(mktemp -d)
scratch=$(cd "$scratch" && pwd -P)
w=$scratch/w
ref=$scratch/ref
g=$ref/docs/maintainers/architecture/own-x2g
git clone --quiet --local --shared --no-checkout . "$ref"
git -C "$ref" checkout --detach 062bbe7f43944ce9718470e0f6fcac6caef68184
test -z "$(git -C "$ref" status --porcelain)"
(cd "$g" && go run . "$w" >"$scratch/generate" &&
  go run ./cmd/freeze "$w" >"$scratch/freeze" &&
  diff -u evidence/sources.txt "$scratch/freeze")
cd docs/maintainers/architecture/own-x2h
go test -count=1 ./...
go vet ./...
go run . "$w" "$ref" entry >"$scratch/entry.sources"
diff -u evidence/sources.txt "$scratch/entry.sources"
(cd "$w/tools" && GIT_DIR="$ref/.git" go test -count=1 ./... &&
  go vet ./... && go build -o "$scratch/bench" ./bench)
time bash qualify.sh "$w" "$ref" "$scratch/q"
time bash compile.sh "$w" "$scratch/binaries"
```

The full freeze diff above is for Go 1.27.4. A compiler change must be reported and its generated digests checked before proceeding. X2g creates its own detached X2f worktree in scratch. Its generator also produces historical arms required as inputs. They receive no X2h timings. The new driver derives H from G and MH from MG and makes NH from H by switching off automatic scopes. The copied analyzer uses Git to replay inherited fixture tests, hence the explicit Git directory for that command.

[Qualification commands](qualify.sh) invoke X2f's three unchanged scripts and API and inventory checkers. The expected broader test failures are recorded in status files. Inspect them, the complete vet diagnostics and the drift and comparison files. If a comparison fails, preserve the current outputs and separate host drift from the candidate delta. [Compile checks](compile.sh) require the installed 1.26.0 toolchain for the minimum run. Keep those results distinct from execution.

## Freeze and inspect the binaries

```sh
bench=$scratch/bench
"$bench" "$w" build G H NG NH >"$scratch/build.txt" 2>&1
(cd "$w" && { git diff --no-index --unified=0 G H || test $? = 1; }) >"$scratch/implementation.diff"
for id in G H; do
  (cd "$w/$id" && go test -c -o "$scratch/$id.diag" \
    -gcflags='github.com/MontFerret/ferret/v2/pkg/...=-m=2' ./pkg/x2fbench) >"$scratch/$id.compiler" 2>&1
done
for id in G H NG NH; do
  bin=$w/x2h-$id.test
  go tool objdump -s 'lifetime\.(Open|lookup|authorityValue|decodeAuthority|Entry|entry.Into|\(\*Boundary\).Enter)$|runtime\.ForEach$|collections\.reverseList$|vm\.\(\*execState\).iterate$' "$bin" >"$scratch/$id.asm"
  go tool objdump -s 'lifetime\.(prepare|\(\*Boundary\)\.(End|Finish|Complete))$|runtime\.ForEach\.deferwrap1$|collections\.reverseList\.deferwrap1$|vm\.\(\*(execState|traversal|Result)\)\.(popGuard|end|Root|Close)$|x2fbench\.BenchmarkVM\.func1$' "$bin" |
    grep -E '^TEXT|CALL|CASALW' >"$scratch/$id.other"
  (cd "$w/$id" && "$bin" '-test.run=^$' '-test.bench=^Benchmark(Count|Reverse|VM)$/^(scan8|borrow8|host2|nested17)$' -test.benchmem -test.benchtime=1000x -test.cpu=2 -test.count=1 -test.timeout=300s) >"$scratch/$id.alloc"
done
```

The driver checks physical work in separate audit executables, then compiles with audit false and runs a two-iteration smoke. Ignore all preflight clocks. Check that the retained timed hashes agree across preflight and campaign. Absolute build paths affect hashes. The separate diagnostic binaries are never sampled. [Compiler excerpts](evidence/code) select inline and escape evidence from boundary.go, guard.go, iterator.go and reverse.go. Inspect the whole path in the disassembly, including the indirect read.

The actual sequence first built G with `go build -o "$scratch/gbench" ./bench` in X2g and `"$scratch/gbench" "$w" build G`. The [pre-change smoke](evidence/screen/before.txt) used the allocation command above with x2g-G.test and 40ms instead of 1000x. The two shape screens preceded qualification. To reproduce either, start a fresh scratch generation with `split` or `entry` in the driver, build G and H and run the following serially. Keep the output from each attempt separate.

```sh
for row in Count/scan8 Count/borrow8 Reverse/host2 VM/nested17; do
  log=$scratch/${row#*/}
  "$bench" "$w" focus "$row" 40ms G H dup=H >"$log.txt" 2>&1
  "$bench" "$w" analyze H/G dup=H/G H/dup=H <"$log.txt" >"$log.tsv"
done
```

## Final campaign and evidence replay

After all checks and reviewer activity stop, use the entry export and preflighted executables. Follow the [frozen decision rule](sampling.md). Run once, keeping the log even on failure.

```sh
time "$bench" "$w" run 150ms G H NG dup=H NH >"$scratch/samples.txt" 2>&1
"$bench" "$w" analyze H/G dup=H/G H/dup=H G/NG H/NH NH/NG <"$scratch/samples.txt" >"$scratch/summary.tsv"
for id in G H; do
  go tool objdump -s 'runtime\.ForEachIter$|x2fbench\.(\(\*cursor\).Next|BenchmarkCursor.*|lazy|sourceTable.Iterate)$' "$w/x2h-$id.test" >"$scratch/$id.cursor"
done
```

For the saved evidence alone, use the reconstructed analyzer and comparator. No retiming is needed.

```sh
"$bench" "$w" analyze H/G dup=H/G H/dup=H G/NG H/NH NH/NG <evidence/samples.txt | diff -u evidence/summary.tsv -
for shape in split entry; do
  for row in scan8 borrow8 host2 nested17; do
    log=evidence/screen/$shape/$row
    "$bench" "$w" analyze H/G dup=H/G H/dup=H <"$log.txt" | diff -u "$log.tsv" -
  done
done
(cd "$w/tools" && go build -o "$scratch/regress" ./cmd/regress)
q=evidence/qualification
for suite in X M focus; do
  "$scratch/regress" "$q/G/$suite.jsonl.gz" "$q/H/$suite.jsonl.gz" | diff -u "$q/compare-$suite.txt" -
done
```

Logs replace the disposable root with literal `$scratch`. Text logs trim trailing whitespace. JSON streams preserve event data and use `gzip -n -9`. The pinned historical archive is referenced in place. The [packages report](evidence/qualification/packages.txt) includes SHA-256 values for the regenerated inventories. The linked Git worktree used by X2f belongs to the disposable clone only.
