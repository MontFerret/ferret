# Experimental record

The frozen [March experiments](initial/results.md) test competing policies. This second series measures four source snapshots, checks actual raw and public lifetimes and exercises the contemporary explicit ownership API separately. The [comparison](comparison.md) interprets the results. No production code was replaced.

## Replay

From the Git root with all four [revisions](comparison.md#revisions) fetched, Go 1.27.4, a working race toolchain, module dependencies and benchstat on PATH, use a fresh output directory.

```sh
labdir=docs/maintainers/architecture/own-x1
out=$(mktemp -d)
bash "$labdir/initial/replay.sh" "$out/march"
bash "$labdir/initial/additional.sh" "$out/march"
bash "$labdir/compare/installed.sh" "$out/march"
bash "$labdir/compare/replay.sh" "$out/revisions"
bash "$labdir/compare/check.sh" "$out/revisions"
bash "$labdir/compare/staged.sh" "$out/revisions"
bash "$labdir/compare/destinations.sh" "$out/revisions"
```

The comparison replay creates archives without docs, adds research-only test packages there and saves binaries and logs in the output tree. The tests characterize these snapshots, including unexpected behavior. Treat a changed count as a reason to inspect the new program. These are not compatibility requirements.

Same [host, toolchain and GC settings](initial/results.md#replay-and-limitations) as the first series. [Benchmark driver](compare/replay.sh) uses ten fresh processes per revision, rotating which revision starts each round. Nine workloads per process, 150 ms targets, compilation outside the timer, GOMAXPROCS 2. Timing is serial. The [table](compare/raw/table.md) reports medians, interpolated quartiles and reciprocal throughput. [Head-to-head deltas](compare/raw/paired.md) compare medians. [Benchstat](compare/raw/contrast.txt) compares each branch against the common ancestor. No multiple-comparison correction. Treat small timing differences cautiously.

## Revision comparison

Median ns/op, including successful terminal cleanup. The last two columns compare feature to main.

| Workload | March | Base | Main | Feature | Δ time | Δ B / allocs per run |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scalar | 24.17 | 95.71 | 95.635 | 100.41 | +5.0% | +16 / 0 |
| Scalar with new VM | 407.75 | 962.5 | 952.4 | 999.7 | +5.0% | +80 / 0 |
| 128 arithmetic rows | 5,843 | 7,559 | 7,496.5 | 7,430 | −0.9% | +16 / 0 |
| 128 UDF calls | 9,950 | 12,758.5 | 12,810 | 12,388 | −3.3% | +16 / 0 |
| 128 variadic host calls | 7,073 | 9,107.5 | 9,246 | 10,368 | +12.1% | +1,152 / 9 |
| 128 fixed host calls | 5,755.5 | 7,792.5 | 7,763.5 | 8,996.5 | +15.9% | +1,152 / 9 |
| 64 nested arrays, one host call | 2,203 | 2,645 | 2,681 | 2,741 | +2.2% | +128 / 1 |
| One fresh nested handle | 287.95 | 561.65 | 572.35 | 610.55 | +6.7% | +128 / 1 |
| 128 fresh nested handles | 11,662.5 | 26,466 | 26,237.5 | 27,553.5 | +5.0% | +1,152 / 9 |

[March](compare/raw/march.txt), [base](compare/raw/base.txt), [main](compare/raw/main.txt) and [feature](compare/raw/feature.txt) contain every sample. The variadic and fixed callbacks return their argument. Neither opens a resource. The feature's per-attempt bookkeeping is visible even without acquisitions. Its route includes one initial slot and refills in groups of 16. A 128-call loop needs eight more groups, consistent with the allocation step relative to one call. Other branch changes also affect the path. The experiment does not isolate the price of one instruction or prove that removing those slots is safe.

### Controls and failed assumptions

- The frozen March suite asserted all ordinary outputs on the plain path and checked only errors inside the installed adapter benchmark. A [follow-up check](compare/installed.sh) repeated the same recursive checks with the adapter enabled in a separate archive package. [All seven matched](compare/raw/installed-check.txt) on three runs each. The original timing samples stand.
- First use of the historical top-level FOR on main returned NONE. The harness now explicitly returns the loop expression on every revision. The [common programs](compare/testdata/common/workloads_test.go) check every value three times before timing in separate tests. March O1 and contemporary Full are each optimizing pipelines with different passes. The adapters differ in source construction, callback signatures, result API and fresh-VM teardown. March returns a value. Current runs close a raw result after each invocation. No benchmark-only VM mode or encoder participates. The four-revision trend cannot isolate ownership cost.
- An initial nested-handle run expected VM result close to release children. The second run already had two open handles instead of one. The [corrected workload](compare/testdata/common/handles_test.go) keeps a reusable caller list on **all** revisions, verifies live nested values outside timing and supplies the required physical releases after raw close. A second physical close fails. Costs include acquisition, nested collection construction, accounting and release. These cheap pointer closers do no I/O.
- [Raw probes](compare/testdata/probes/notes.md) cover None, Basic and Full. [Native output probes](compare/testdata/probes/output_test.go) distinguish callback, encoding, delivery and closure. See [main](compare/raw/main-probes.txt) and [feature](compare/raw/feature-probes.txt). The released data and query outputs matter as much as timing. Main and feature also passed the [race check on main](compare/raw/main-race.txt) or [feature](compare/raw/feature-race.txt) and 56 selected repository tests across seven packages ([main](compare/raw/main-targets.txt), [feature](compare/raw/feature-targets.txt)). The feature passed [21 more integration tests](compare/raw/feature-delivery.txt) for cleanup and delivery. Counts refer to top-level repository tests.

## What the existing explicit path costs in isolation

[Staged driver](compare/staged.sh) measures a fresh execution, zero or more issued callbacks using SDK host acquisition, detachment of NONE and result close. No FQL, codec or release I/O. Ten 150 ms samples per branch, alternating process order. [Medians and quartiles](compare/raw/staged.md), raw [main](compare/raw/main-stage.txt) and [feature](compare/raw/feature-stage.txt).

| Acquisitions | Main ns/op | Feature ns/op | B/op on each | Allocs/op on each |
| ---: | ---: | ---: | ---: | ---: |
| 0 | 59.82 | 59.655 | 160 | 5 |
| 1 | 301.5 | 299.35 | 624 | 16 |
| 128 | 26,206.5 | 26,296 | 45,328 | 1,159 |

An empty explicit owner and handoff cost five allocations in this construction. Adding 127 real SDK acquisitions adds 1,143 allocations, nine per additional acquisition on this path including host wrappers. These figures cannot be added to raw VM timings to predict integration.

With capacity 32 and 31 used, conversion acquired the last slot. With 32 used, the materializer ran but its factory never started. Both tests closed exactly 32, even though the detached root was NONE. A retired execution could no longer admit. The [main](compare/raw/main-stage-test.txt) and [feature](compare/raw/feature-stage-test.txt) race runs confirm shared accounting. A resource limit can change conversion success. The value 32 is a fixture, not a recommended default.

## Indirect factories

A review of the proposed callback declaration exposed a missing case. [TestReverseAtCapacity](compare/testdata/destinations/reverse_test.go) calls the actual stdlib Reverse function over a two-element custom list with a closable destination. One pending reservation holds the only slot. This is a Go call to the stdlib and staged invoker, outside FQL dispatch. Both [main](compare/raw/main-destinations.txt) and [feature](compare/raw/feature-destinations.txt) passed under the race detector.

| Context | Destination | New calls | After owner drain |
| --- | --- | ---: | --- |
| Issued | Declared managed | 0 | Refused at capacity |
| Issued | Undeclared | 1 | Reversed list still usable, caller closed once |
| Direct wrapper over issued | Declared managed | 1 | Reversed list still usable, caller closed once |

The helper delegates to BuildCollection (`pkg/stdlib/collections/reverse.go:49`). An undeclared destination defaults to plain construction. Direct context intentionally selects standalone behavior (`pkg/runtime/collections_build.go:62–120`, `pkg/runtime/call_context.go:38–79`). The caller can settle both successful cases under today's contract. Removing implicit handling without covering these factories would leave a gap. A proposed permission has to cover what the callback invokes as well as what it explicitly creates.

The same script ran the repository's collection builders and managed query modifier tests under the race detector. [Five on main](compare/raw/main-helpers.txt) and [six on feature](compare/raw/feature-helpers.txt) passed. Both VMs currently call Queryable for direct and list forms (`pkg/vm/query.go:24–193`). ManagedQueryable and its modifiers accept an issued context (`pkg/runtime/queryable.go:24–93`). The helper test selects an integer and checks the backing list and release counter before drain. A genuinely dependent child through FQL, raw result close and encoding remains untested.

## Review and validation record

The independent assessment is frozen at `ab26af85`. Review covered the complete OWN.X1 change against the policy and code base at `6c656a22`. A fresh reviewer inspected the staged comparison on top of that assessment (index tree `f2746b73441868230d14d1575a996a0b524ffbd9`) including the source, logs and claims. The main finding was a missing rule for indirect acquisitions. The added REVERSE experiment above reproduced the distinction on both heads. The revised recommendation addresses private authority, transitive operations, dynamic rejection, managed query adapters and the cost of concurrent pending reservations. The benchmark audit reproduced all 109 table rows from raw samples. Its output-coverage question led to the installed-adapter check.

The [replay commands](#replay) document the local test and timing runs, including the separate pressure run described in the March record. Additional final checks included `go test -race -count=1 ./ownx1 ./pkg/ownx1stage` in both modern archives and `go test -count=1 -run '^Test(Ordinary|Items)$' ./ownx1` across the four snapshots. The selected historical tests also passed together under the race detector. All seven scripts passed `bash -n`. The final review checks the entire diff with `git diff --cached --check 6c656a22`, the isolated Go fixtures with `gofmt -l`, internal links, source paths and the unchanged historical materials. The full repository suite, live drivers and hosted qualification are outside this local research validation.
