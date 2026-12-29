# Paired consumer measurements

Run from the parent research module after the four disposable trees have been generated and correctness has been established. Set `w` to the export directory. Keep `GOMAXPROCS=2`, `GOGC=100`, `GOWORK=off`, `GOTOOLCHAIN=local` and the same Go compiler and host throughout. Stop other jobs before timing. Use a fresh output directory for each attempt, including failed ones.

```sh
set -e
out=$(mktemp -d)
go test ./bench
go vet ./bench
go run ./bench "$w" build >"$out/build.txt" 2>&1
go run ./bench "$w" run 60ms >"$out/samples.txt" 2>&1
go run ./bench "$w" analyze <"$out/samples.txt" >"$out/summary.tsv"
```

For a targeted recheck using the same executables, select an exact workload and a comparator from `F`, `N` or `B0`. The analyzer recognizes the focus header and still requires all 16 rounds with the duplicate X executable.

```sh
go run ./bench "$w" focus VM/get128 100ms F >"$out/get128.txt" 2>&1
go run ./bench "$w" analyze <"$out/get128.txt" >"$out/get128.tsv"
```

## What runs

`build` installs shared test files under `pkg/x2fbench` in the generated exports only. It accepts a trailing subset of arm names for individual preflights. Each arm first runs two checked iterations with physical counters. It then compiles the timing executable with a constant false audit flag, exercises each row twice and records SHA-256. Both preflights require the full expected inventory. Disregard the preflight times. The timed code retains the same lease state transitions, failure injection, duplicate-release checks and real cleanup. No ledger instrumentation is linked by the driver.

| Arm | Rows | Basis |
|---|---:|---|
| X | 21 | Corrected candidate |
| F | 21 | Frozen Fable B4 with S3, its managed and stripped tags, and the same budget of 256 |
| N | 14 | Candidate with automatic boundaries disabled, only acquisition-free cases linked |
| B0 | 9 | Legacy VM and engine comparisons |
| dup | 21 | Identical X executable, verified by digest |

The common VM cases follow [Astra's harness](https://github.com/MontFerret/ferret/blob/19b37765288d1c1074fefa0de7c48fa5eb4af083/docs/maintainers/architecture/own-x2d/experiments/testdata/common/common_test.go). Each operation runs an already compiled, warmed VM and closes its raw result. The constant and 1/128 fixed-native and getter rows include execution, result, loop and value costs. They do not isolate dispatch by subtraction. The native loop has eight iterations. The nested case has one native range plus 16 host traversals of eight values each. Preflight verifies all 128 ordered results and 144 host Next calls including exhaustion. Engine rows run an already compiled constant plan through JSON collection and output close with either a reused session or a fresh session closed per iteration.

COUNT, REVERSE and cursor rows reuse a standalone root outside the loop. COUNT compares a fresh eight-row cursor, measured length without iteration and a reusable borrowed cursor with no release duty. The borrowed fixture is separate from the correctness suite's nested aliases. Both ordinary reversal inputs have two values. Eager and lazy early exits read only the first of eight rows. The unopened cursor reaches EOF without a factory. Lazy scans of 8 and 128 rows include EOF and a single physical open. Their difference spans 120 more reads. Only the first read acquires. F uses its saved Iterate context, while X also validates the actual Next request.

External construction includes a fresh standalone root and teardown per operation. Both paths open scratch and backing, peak at two, read and mutate twice, and release each lease once. Success retains only backing through operation exit. Failure occurs after the second mutation and rolls back both before root disposal. F promotes all private duties at completion, so its adapter releases scratch on the known final successful append. X publishes only designated backing. The adapter compensates for a semantics difference and its work is timed.

## Reading the output

The runner serializes fresh processes, rotates the starting arm by one every two rounds, and reverses each second round. It records host metadata, binary hashes, UTC starts, commands, iteration counts and raw Go benchmark lines. Each full run has 80 processes and 1,376 observations. Keep every round. The analyzer rejects wrong order, incomplete or duplicate rows, missing PASS markers and mismatched duplicate identities.

The first table reports 16 observations per arm and workload. The second pairs X and the comparator by round before taking medians, both for `100 × (X/reference − 1)` and the independent absolute time, byte and allocation differences. Lower and upper quartiles are medians of the lower and upper eight sorted observations. The slower count uses a strict positive time difference. Duplicate variation is a contemporaneous observation only. For N, the subtraction leaves the candidate's root, result, common control flow and embedded wrapper storage in place. F comparisons include the entire correction and adapter differences. B0 compares against legacy tracking.
