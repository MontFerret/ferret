# Matched execution and consumer measurements

Run from the OWN.X2g research module after generating and qualifying the exports. Set `w` to their absolute parent directory. The runner reads the [pinned X2f fixtures](https://github.com/MontFerret/ferret/tree/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/bench/testdata) from `$w/../history/docs/maintainers/architecture/own-x2f/bench/testdata`. Use the same host, compiler, environment and flags for every arm.

| Arm | Timed rows | Role |
|---|---:|---|
| X | 21 | Corrected, frozen X2f reference |
| G | 21 | Final candidate |
| dup | 21 | Same G executable and working directory |
| R | 8 | Fixed-path stage, when retained separately |
| N-X, N-G | 4 each | Corresponding implementations with automatic scopes disabled |

Each control runs only COUNT scan and borrow, host REVERSE and the nested VM traversal. Its executable omits the acquired cursor and destination fixtures. Controls retain wrapper storage and support scope attribution only. R covers those four rows plus VM constant, both engine session routes and eager first acquisition. If R is absent or identical to G, omit it from the build and append `no-R` to both timing commands below.

## Commands

Use a fresh output directory for each attempt. Retain failed logs. Build and inspect the preflight before timing.

```sh
set -eu
export GOWORK=off GOTOOLCHAIN=local GOMAXPROCS=2 GOGC=100 CGO_ENABLED=1
out=$(mktemp -d)
go test -count=1 ./bench
go run ./bench "$w" build X G R N-X N-G >"$out/build.txt" 2>&1
```

The build copies the same test sources into each applicable disposable export. With `audit=true` it checks outputs and physical work for two iterations of each selected row. It then compiles with `audit=false`, checks the same inventory for two iterations and stores the timing executable's SHA-256. Ignore both sets of preflight clocks. See the [original workload definitions](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/bench/README.md#what-runs) for fixture reuse and timing boundaries. VM rows close each result, engine rows collect JSON and close the output, and destination cases include root disposal. The X2f adapter is used unchanged across full arms.

Stop other builds, tests, profiles and review tasks before the run. The runner checks executable digests before starting 16 paired rounds. Each round uses a fresh process per arm, rotating every two rounds and reversing alternate rounds. With R this yields 96 processes and 1,264 samples. Without R it yields 80 processes and 1,136 samples.

```sh
go run ./bench "$w" run 150ms >"$out/samples.txt" 2>&1
go run ./bench "$w" analyze <"$out/samples.txt" >"$out/summary.tsv"
```

For the single permitted longer follow-up, select the decisive noisy row and record the reason and duration before running. This example includes both controls. Other rows automatically select only their applicable arms. Reuse the original binaries and compare the recorded digests against the initial campaign.

```sh
go run ./bench "$w" focus Count/scan8 500ms >"$out/focus.txt" 2>&1
go run ./bench "$w" analyze <"$out/focus.txt" >"$out/focus.tsv"
```

## Reading the tables

The analyzer checks the campaign header, binary identities, G and duplicate equality, round order, executable names and options, complete row inventories and successful exits. The first table gives arm medians and timing quartiles. The second reports medians of within-round absolute differences and percentage differences, computed separately. In A/B the percentage is `100 × (A/B − 1)`. The slower count uses strictly positive time differences. Quartiles are medians of the sorted lower and upper halves.

The last table computes `(G − N-G) − (X − N-X)` within each round before aggregation. Negative values indicate a smaller automatic-scope premium. This difference stays in absolute units because either premium can cross zero. Compare the G/dup variation before drawing CPU conclusions, and assess bytes and allocation counts separately.
