# Replay and evidence guide

Use a full MontFerret/ferret clone on Linux with Git, GNU coreutils, tar, Go 1.27.5 and a C compiler. This run used linux/amd64, the Go distribution with SHA-256 `174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91` and a shared Xeon 8573C. The minimum module language version is 1.26.0. Environment details are in [host.txt](evidence/host.txt).

## Inputs

[Input pins](evidence/pins.txt) are immutable. [B0 to main](evidence/drift.txt) spans ten commits. The middle ownership series changes the host interface model and its consumers. Use the released B0 engineering surface in disposable trees, plus the independent main JSON change and test. The actual branch retains all of main. At checkout the three upstream draft heads matched the brief. No X2e source or benchmark is required. The attachment's negative observations are carried into the consumer probes.

```sh
git fetch origin refs/pull/1197/head:refs/x2f/astra refs/pull/1198/head:refs/x2f/fable refs/pull/1195/head:refs/x2f/fable-c
cd docs/maintainers/architecture/own-x2f
while read -r label sha; do git cat-file -e "$sha^{commit}" || git fetch origin "$sha"; done < evidence/pins.txt
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1
go version
go test -count=1 ./...
go vet ./...
w=$(mktemp -d)
go run . "$w" > "$w/pins.txt"
bash freeze.sh "$w" > "$w/sources.txt"
diff -u evidence/sources.txt "$w/sources.txt"
```

Use an empty output directory. The driver loads the two own-x2d generators in separate trees and points Astra's Git calls at the enclosing checkout. It generates alpha, B0 and B4, applies Fable's cumulative B4 patch and non-test own sources to B0 for F, and overlays the corrected implementation onto Astra's stripped, structurally guarded B4 for X. M differs from X only in test producers. N changes the Automatic constant in the private lifetime package. A checkout missing historical objects must fetch the exact SHAs. A moved branch alone is insufficient.

## Verification

The scripts write evidence in this research directory. Use a disposable checkout or save the existing evidence elsewhere before replay. Run all checks even when an expected negative arm returns nonzero. Inspect both output and exit status.

```sh
bash controls.sh "$w"
go run ./cmd/api "$w" >evidence/api2.txt 2>&1
bash qualify.sh "$w"
bash suite.sh "$w" B0
bash suite.sh "$w" X
bash migrated.sh "$w"
go run ./cmd/inventory >evidence/regressions.tsv
gzip -n -9 -f evidence/{B0,X,M}.jsonl
go run ./cmd/probe "$w" >evidence/probe.txt 2>&1
```

[Control logs](evidence/F-s3.txt) must show the named physical assertion failures. A timeout, panic or compiler failure is invalid. The X general selection has expected migration and scope failures. Its recorded status must be read together with the [case inventory](evidence/regressions.tsv). The inventory accepts compressed or uncompressed raw Go JSON. It rejects incomplete and unclassified failing tests. The separately generated probe uses per-operation serial counters. Its reported clocks are excluded.

## Measurement

Keep the original 16 rounds and updated evidence separate. After all checks and other jobs stop, run each command serially. Choose two allowed CPUs on another host and record any difference. The following commands use the final export and repeat the comparisons reached by the review changes. The full build still checks every fixture, including the acquisition-free ones.

```sh
set -eu
go run ./bench "$w" build >evidence/review/build.txt 2>&1
for pair in Cursor/eagerFirst:F Cursor/lazyFirst:F Cursor/lazy8:F Cursor/lazy128:F Destination/success:F Destination/failure:F Engine/reuse:F Engine/fresh:F Engine/reuse:N Engine/fresh:N Engine/reuse:B0 Engine/fresh:B0
do
 row=${pair%:*}
 ref=${pair#*:}
 name=evidence/review/${row#*/}-$ref
 taskset -c 1,2 go run ./bench "$w" focus "$row" 60ms "$ref" >"$name.txt" 2>&1
 go run ./bench "$w" analyze <"$name.txt" >"$name.tsv"
 tail -2 "$name.tsv"
done
```

## Original campaign

To reproduce the initial source exactly, use a second disposable checkout of this commit. Start at the repository root with the environment above. Reverse the four-file review patch there only.

```sh
d=docs/maintainers/architecture/own-x2f
gzip -dc "$d/evidence/review/corrections.patch.gz" | git apply -R --directory="$d"
cd "$d"
w=$(mktemp -d)
go run . "$w" >"$w/pins.txt"
bash freeze.sh "$w" | diff -u evidence/review/initial-sources.txt -
```

The original executable identities and comparison set are preserved in the top-level evidence directory. The first build preceded the review. Its qualification and race logs have the prefix `initial-` in [the review directory](evidence/review/).

```sh
go run ./bench "$w" build >evidence/build.txt 2>&1
taskset -c 1,2 go run ./bench "$w" run 60ms >evidence/samples.txt 2>&1
go run ./bench "$w" analyze <evidence/samples.txt >evidence/summary.tsv
bash followup.sh "$w"
bash profiles.sh "$w"
bash bypass.sh "$w" >evidence/length.txt
```

[Measurement guide](bench/README.md) defines input sizes, arms and statistics. The campaign used /tmp/gen3 after checking byte equality with a clean /tmp/frozen export. The first API pass used /tmp/gen2, identical except for additional qualification test functions. Post-review qualification, API, probe, build and affected timings used /tmp/finalx. Both generated trees reproduced their hashes in fresh exports. B0 and F correctness controls used /tmp/w. Absolute paths, build IDs, environment and Go caches can change binary hashes across replays. The analyzer requires one identity throughout a campaign and the same executable for X and dup. The raw files preserve command lines, run order, iterations, memory metrics and all timings. Names ending in -first preserve earlier validation attempts. No previous timing campaign was discarded.
