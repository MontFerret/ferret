# Task 2.7i.2 evidence

This directory retains compact, replayable evidence. Historical 2.7i and 2.7i.1
records are unchanged. Measurements here are Linux/amd64, AMD EPYC 9V74,
Go 1.27.4, not the historical Darwin/arm64 M2 Max campaign.

## Revisions and fixtures

- Candidate source: `afaf3053` (regressions `8a33a96f`, production implementation `2188a25d`).
- Original: `7ddea06439c4110e5ae54be0cfb09849d267fc7b`.
- Reviewed 2.7i: `df49fce16dcdfd45afd7f8bfcbf4e55b0fc83a50`.
- 2.7i.1 implementation: `31d7996ae8f03312506b550b12409ceafe6a6ad5`.
- Reviewed 2.7i.1 head: `642641305debc094b97e37fae2fa196cbd347262`.

Fetch the existing PR branch before replay. The remote head still matched the
reviewed head at the start of this task. No intervening commits existed.

For the primary comparison, copy the reviewed `pkg/vm/call_context_bench_test.go`,
`pkg/vm/pool_bench_test.go`, and `pkg/engine/session_benchmark_test.go` into the
original checkout. This supplies identical borrowing, pool and replacement-hook
fixtures without changing production code. Build each revision independently:

```sh
go test -c -o "$BINARY_DIR/$REVISION-vm.test" ./pkg/vm
go test -c -o "$BINARY_DIR/$REVISION-engine.test" ./pkg/engine
go test -c -o "$BINARY_DIR/$REVISION-materialization.test" ./pkg/engine/internal/session
python3 campaign.py "$BINARY_DIR" "$OUTPUT_DIR"
benchstat "$OUTPUT_DIR/original.txt" "$OUTPUT_DIR/reviewed.txt" "$OUTPUT_DIR/final.txt"
```

The campaign uses six order-balanced permutations, one CPU, a fixed affinity
(CPU 2 in this container), one-second samples and prebuilt binaries. Adapt the
affinity to an available CPU when replaying, and record that change. Do not run
builds, verification or profiles concurrently with primary timing. The container
allowed CPUs 0–4 and a four-CPU cgroup quota. Shared-host scheduling noise remains
possible; statistical nonsignificance is not proof of equal latency.

## Additional probes

The permanent `BenchmarkHostAttemptStorage` isolates route/view storage; its
static-site labels intentionally become equivalent after removing static sizing.
The reviewed fixture passes the site count to `nextHostAttempt`; the candidate
has no such argument. `BenchmarkHostInvocation` exercises real compiled programs,
including dynamic zero calls. Existing session benchmarks supply replacement-hook
controls. `BenchmarkHostAttemptLateLookup` excludes its initial resolution.

```sh
go test -run '^$' -bench '^BenchmarkHostInvocation$' -benchmem -cpu=1 -benchtime=200ms ./pkg/vm
go test -run '^TestHostAttemptLayout$' -v -bench '^BenchmarkHostAttempt' -benchmem -cpu=1 ./pkg/vm
FERRET_RETENTION_EVIDENCE=1 go test -v -count=1 \
  -run '^TestHost(AttemptRetentionEvidence|LifecycleRetentionEvidence)$' ./pkg/vm
go test -run '^$' -gcflags='-m=2' ./pkg/vm
```

Post-GC experiments report total fixture allocations and live-heap deltas, not
pure view bytes. Holder slices are separately identified; their capacity and
transient growth contribute to the totals. Small negative live deltas are
baseline/runtime noise, not negative memory use. There are no machine-specific
heap-size CI assertions. Weak-pointer correctness controls separately check
closed raw VM/result reclamation and required parent/reporter reachability.

CPU/allocation profiles use the host-loop benchmark separately with
`-test.benchtime=2s -test.cpuprofile=... -test.memprofile=...`; inspect both
`alloc_space` and `inuse_space`. Compiler diagnostics and profiles are attribution
evidence, not timed samples. Large binaries/profiles stay outside Git.

## Review limitations

Native session `runScope` coallocates execution and materialization context
views. Retaining a host context can retain the sibling materialization parent,
including an original caller replaced by a before-run hook. This predates this
change and is bounded per retained run. Clearing that context would break
retained codec-context behavior; splitting allocations needs a separate measured
trade-off. Raw VM reclamation tests do not establish absence of this native path.


The paired `retention-probe-*.go.txt` overlays add one reference per actual batch
and sampled peak heap without changing production code. Map the relevant
checkout's absolute `pkg/vm/host_attempt_retention_test.go` path to the probe's
absolute path in a Go overlay JSON `Replace` object, then run the opt-in retention
command with `-overlay=<json>`. The reviewed probe uses the former site-count
argument; the candidate probe uses demand-driven issuance. Peak samples occur
every 4,096 calls and at loop completion; they are not exact maximum heaps.


The longer sequence check uses the same precompiled primary binaries and CPU
settings, six alternating reviewed/candidate orders, and `-test.benchtime=3s`.
`sequence-long-*.txt` retains samples and benchstat output. The additional
reviewed/candidate VM executables use the identical committed
`host_invocation_bench_test.go`; each runs `-test.run=^TestHostAttemptLayout$`,
`-test.v`, `-test.bench=^BenchmarkHost(Invocation|AttemptStorage|AttemptLateLookup)$`,
`-test.cpu=1 -test.benchmem -test.benchtime=200ms` on CPU 2. Its 67 leaves per
revision are exploratory; one sample does not establish a timing delta.
The native replacement-hook host benchmark uses `-test.benchtime=1s` separately.


Final clean verification source is `afaf30539d8a123baad038b98378a28f35af8471`.
Run `make verify-full` with Go 1.26.0 and the pinned tools on PATH. The first full
attempt's test suites passed, then revive found a redundant type in a benchmark.
The one-line correction and complete rerun passed; the rerun uses valid Go cache
hits and reports 92 package `ok` entries. `test-counts.txt` and `coverage.txt`
come from the separate fresh JSON runs, not inferred from cached parent results.
The standalone `/usr/bin/time` helper was unavailable; Bash's timer captured the
successful gate's elapsed 10.376 seconds. Linux/386 execution was unavailable;
its compile-only result is explicitly separate from the failed execution attempt.


The `consulted-probe-*.go.txt` overlays additionally resolve each scope before
settlement. `consulted-sparse32-final.txt` and the sparse32 leaf in
`consulted-retention-unbatched.txt` retain identical indices/counts and expose
sealed-scope amplification within a backing batch. The unbatched source overlay
changes only `size := 16` to `size := 1`; merge that file replacement with the
consulted retention probe in the overlay JSON. The six alternating one-second
`unbatched-comparison-*.txt` sequence samples use the primary CPU/benchmem flags.
The reviewed implementation is not a correctness-equivalent scope-identity
baseline. This residual F2 trade-off requires maintainer acceptance.


Final independent review leaves one material finding open: consulted private
state in unrelated sibling views is retained by the shared batch (§6.4 of the
task). Equal-index measurements show 16-fold live bookkeeping amplification.
The unbatched alternative is 16.40% slower in its six-sample sequence comparison
and increases allocations from six to 65. Under task §13, this is a concrete
architecture decision for the maintainer; neither task nor performance acceptance
is claimed. The PR remains a draft proposal pending that decision.

Committed text logs have trailing whitespace removed to satisfy `git diff --check`. Numeric samples and observations are unchanged; the offline bundle retains original tool output.
