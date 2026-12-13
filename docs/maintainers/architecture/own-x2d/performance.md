# Matched measurements

[All observations](experiments/evidence/samples.txt) and [all medians, throughput and comparisons](experiments/evidence/summary.txt) are the numerical record. Follow [the replay procedure](experiments/README.md). The recommendation concerns the integrated implementation on this host.

## Controls

| Build | Root | Exact consumers | Legacy VM accounting | Result and engine |
| --- | --- | --- | --- | --- |
| B0 | Baseline | No | Present | Unmodified `e11ab234` |
| B1 | Automatic | No | Present | Old set plus policy |
| B2 | Automatic | S3 | Present | Old set plus policy |
| B3 | Baseline | No | Stripped | Old result and encoding |
| B1s | Automatic | No | Stripped | Explicit result and encoding |
| S1 / S2 | Automatic | Separate boundary | Stripped | Explicit result and encoding |
| B4 | Automatic | S3 | Stripped | Explicit result and encoding |

B1/B0 measures integration of execution authority while carrying the old result. B2/B1 adds exact scopes while retaining the old tracker. B3/B0 strips register, frame, cell and deferred ownership paths. B1s/B3 includes the change in result and encoding. B4/B1s isolates the exact consumer changes on that stripped design. B4/B0 is the net effect. No assertion that these changes add linearly. In particular B2 is a diagnostic with overlapping authorities. Only the stripped scoped builds exercise independent custody in qualification.

## Method

Apple M2 Max, Darwin/arm64, Go 1.27.4, `GOMAXPROCS=2`, `GOGC=100`. Sixteen interleaved rounds, nine arms, one fresh process per arm, 100 ms per benchmark target, 4,384 observations. Round order rotates and reverses. `dup` repeats the same B0 binary. No parallel project tests during the reported timing run. An earlier 150 ms pilot overlapped other work and predated the SDK filename correction. It was superseded in full. The [existing engine benchmark](experiments/evidence/before.txt) is a preflight only.

Each operation includes its own fixed costs. [Raw VM programs](experiments/testdata/common/common_test.go) compile once, check a nonempty warm result and run with close. Fixed and variadic numbers in workload names give invocation counts. `native` uses a range, `lent` a borrowed 128-row custom collection, `nested` 16 separate eight-row host traversals inside a range. Engine rows include plan reuse, session creation or reuse, run, encoding, collection and disposal. `n8` means `RETURN 1` and `n49` the 128-call query, named by source length. Direct Helper rows use unmanaged contexts. [Managed rows](experiments/testdata/managed/managed_test.go) include authority and settlement.

Medians of per-round differences and ratios can differ from differences of marginal medians. Throughput is the reciprocal of median time. A paired increase of at least 5% triggers review. `signal` also requires a one-sided exact sign test on non-ties, Holm-adjusted below .05 within the shared workloads of each build pair. This is a local directional screen, without a claim of equivalence on inconclusive rows. Time variation and code layout can affect a run even with identical sources.

## Integrated cost

| Whole run | B0 ns | B1 ns | B2 ns | B3 ns | B1s ns | B4 ns | B4/B0 paired | Δ B / allocs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| VM/constant | 177.5 | 302.6 | 277.0 | 128.2 | 195.9 | 287.9 | +48.6% | +80 / +1 |
| VM/fixed1 | 274.1 | 310.2 | 331.6 | 208.2 | 238.2 | 335.8 | +29.5% | +80 / +1 |
| VM/fixed16 | 1758.5 | 1948.0 | 1857.5 | 1498.0 | 1782.0 | 2006.0 | -4.1% | +160 / +1 |
| VM/fixed128 | 15114.0 | 12190.5 | 14530.0 | 9418.0 | 9124.0 | 12861.5 | -10.0% | +160 / +1 |
| VM/variadic128 | 28346.5 | 17317.5 | 21647.0 | 16266.5 | 14985.0 | 19471.0 | -23.4% | +160 / +1 |
| VM/get1 | 278.6 | 362.4 | 373.1 | 191.7 | 287.1 | 363.4 | +22.8% | +80 / +1 |
| VM/get128 | 19045.0 | 12620.5 | 17253.0 | 13430.5 | 11145.5 | 17365.0 | -9.7% | +160 / +1 |
| VM/native | 10662.5 | 6472.0 | 7800.5 | 7431.5 | 6052.0 | 8776.0 | -8.3% | +160 / +1 |
| VM/lent | 9937.5 | 6793.5 | 8178.0 | 6258.5 | 6306.5 | 8968.0 | +1.5% | +160 / +1 |
| VM/nested | 12044.0 | 9816.5 | 13998.0 | 8069.5 | 9005.0 | 14173.0 | +10.2% | +1440 / +1 |
| VM/count | 904.5 | 897.2 | 1174.5 | 826.0 | 852.5 | 1182.0 | +17.9% | +160 / +2 |
| VM/length | 389.1 | 325.6 | 410.1 | 218.6 | 315.3 | 405.8 | +24.5% | +80 / +1 |
| VM/convert | 4921.5 | 3513.0 | 4106.0 | 3725.0 | 3635.0 | 4459.5 | -11.3% | +160 / +2 |
| VM/reverse | 503.9 | 462.5 | 782.5 | 344.4 | 452.0 | 688.4 | +47.0% | +160 / +2 |
| Engine/reusefalse_n8 | 2873.5 | 2436.0 | 2995.0 | 1937.0 | 2058.0 | 2568.5 | -9.3% | +24 / -2 |
| Engine/reusetrue_n8 | 2448.0 | 1609.0 | 1955.5 | 1508.0 | 1475.5 | 1987.5 | -15.1% | +24 / -2 |
| Engine/reusefalse_n49 | 15372.0 | 13477.0 | 14968.0 | 12732.5 | 10914.5 | 14653.0 | -13.3% | +104 / -2 |
| Engine/reusetrue_n49 | 17618.5 | 12152.0 | 15299.0 | 10425.5 | 10366.0 | 13972.5 | -17.0% | +104 / -2 |

**Fixed cost.** The constant VM operation went from 5.63 to 3.47 million runs/s by median latency. The paired change was +105.65 ns, above Fable's earlier 40–50 ns reference. The B1/B0 setup path added 109.7 ns, 112 bytes and one allocation. B1s/B3 added 79.0 ns, 80 bytes and one allocation. Both crossed the directional screen. B1 retains space for the old set. B4 adds 80 bytes and one allocation on a constant run. No fixed-cost exception is assumed.

**Legacy interaction.** Stripping alone moved paired getter and nested times by −23.8% and −13.7%, with unchanged allocations. With tracking present, adding exact guards raised VM COUNT by 143 ns and REVERSE by 171 ns, each with 80 bytes and one new allocation. Both crossed the screen. Without tracking, B4/B1s added 188 ns and 154 ns respectively with the same allocation penalty. The stripped net effect includes savings elsewhere. Session runs save two allocations but still allocate 24 additional bytes for short programs, 104 for the loop. These sessions also changed encoding and result handling.

**Noise.** Even duplicate B0 changed by +11.9% on constant, +12.5% on nested and −22.6% on short reused sessions. None of the B4/B0 latency comparisons passed the adjusted screen. Do not interpret the apparent engine or long-loop improvements as established gains. Allocation differences and direct inspection are stronger evidence here.

## Dispatch and synchronization

`pkg/vm/call_host.go` passes the context through cached Fn0–Fn4 and variadic calls. `pkg/vm/vm.go` passes it to ordinary key readers. `execution_cancellation.go` caches Done and tests readiness at existing safepoints. None inspect a grant. An [untimed instrumented copy](experiments/evidence/counts.txt) measured one protocol key lookup, seven mutex acquisitions and zero claim atomics for **each whole one-loop execution** at 1, 16 and 128 fixed calls, variadic calls or getters. The positive control at 128 opens measured 129 lookups, 391 locks and 256 claims. Counters exclude ordinary context internals, unrelated VM synchronization and host operations. Scoped loops pay for their traversal, independent of the number of ordinary invocations.

Within B4, 128 direct interface reads took 268.2 ns with a plain parent, 292.0 ns with an inert wrapper and 266.9 ns with a prebuilt authority, all allocation-free. Direct Done / Err calls cost 2.2 / 2.1 ns plain, 13.4 / 13.5 ns inert, 11.9 / 13.0 ns with authority. A wrapper can make an actual context method call more expensive. Passing it to a getter does not itself perform that lookup. The VM control always adds its automatic root over those parents (244.8 / 329.7 / 294.2 ns, 144 bytes and two allocations each). It cannot isolate pure forwarding by itself.

The broad B4/B1s fixed128 and get128 increases of 11.9% and 10.8% failed the adjusted screen. [Shorter interleaved runs](experiments/evidence/dispatch.txt) put those paired changes at +1.6% and +2.7%, with no extra allocations and 80 additional bytes per **loop**. The same-binary duplicate ranged from −1.4% to +1.0%. No reproducible overhead proportional to ordinary dispatch was isolated. The source and counters agree.

The [same follow-up](experiments/evidence/dispatch-summary.txt) did isolate the cost of repeated private operation boundaries. Seventeen traversals added 1,642 ns (+19.5%, 14/16 increases, adjusted p = .0063) and 1,360 bytes versus B1s. B4/B0 was +4.3% and inconclusive. Removing legacy work can offset part of the cost without making the recurring mechanism free. The wrapper, interval checks, registration and unwind are measured together.

## Comparable lifecycle work

[The reconciliation benchmark](experiments/testdata/mechanisms/reconcile_test.go) links both pinned mechanisms separately. Empty setup retains a context, seals and settles without a result. Handoff also transfers and closes an empty result or policy. The scope case invokes one empty operation under a pre-existing root and ends the child. Numbers are ns / bytes / allocations per operation.

| Matched operation | Astra | Fable | X2d |
| --- | ---: | ---: | ---: |
| setupSeal | 194.8 / 200 / 3 | 53.3 / 48 / 1 | 64.2 / 80 / 1 |
| handoffClose | 200.3 / 232 / 4 | 91.7 / 96 / 2 | 65.3 / 80 / 1 |
| scope | 200.9 / 168 / 3 | 89.5 / 112 / 1 | 103.1 / 80 / 1 |

Astra creates a combined execution and region, an atomic link and a Go value context. It also has admission checks and a completion barrier. Fable has a single compact execution context and different terminal guarantees. X2d keeps the identity, parent, pending count, lock and policy together, adding 32 bytes over Fable's 48-byte execution. X2d hands an empty policy off by value. The raw VM table includes the actual result allocation. The earlier [Astra](https://github.com/MontFerret/ferret/blob/28b435d20e949083ca788b8cbdfd6c7b8ae15e5c/docs/maintainers/architecture/own-x2c/performance.md) 152 ns / 200 B and 184 ns / 168 B and [Fable](https://github.com/MontFerret/ferret/blob/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c/performance.md) 25 ns / 48 B and 39.8 ns / 112 B describe different implementations and campaigns. The allocation shapes reproduce. Representation alone cannot explain every time difference.

## Empty scopes and real admissions

| Operation | B1s ns | S1 ns | S2 ns | B4 ns | B4 B / allocs | B4/B1s paired |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| nested | 9005.0 | 11620.0 | 14889.0 | 14173.0 | 6768 / 43 | +14.1% |
| empty | 59.0 | 56.6 | 61.0 | 65.0 | 80 / 1 | -2.9% |
| scan | 130.2 | 182.3 | 213.2 | 208.7 | 168 / 3 | +66.8% |
| measured | 70.1 | 65.5 | 69.2 | 66.1 | 80 / 1 | -3.3% |
| map | 711.1 | 613.0 | 752.3 | 790.4 | 648 / 14 | +14.2% |
| reverse | 187.6 | 247.0 | 246.5 | 290.8 | 216 / 4 | +52.7% |
| external | — | 581.4 | 556.4 | 695.5 | 320 / 8 | — |
| opens0 | 11414.5 | 12526.5 | 13183.0 | 12028.0 | 6664 / 140 | +2.1% |
| opens1 | 10952.5 | 12483.0 | 11831.0 | 12306.0 | 6744 / 142 | +3.0% |
| opens16 | 14443.5 | 14544.5 | 16084.0 | 15387.0 | 7464 / 157 | -3.2% |
| opens128 | 33641.5 | 34547.5 | 33215.5 | 36529.5 | 12840 / 269 | -2.9% |
| first | 230.4 | 244.2 | 257.6 | 269.1 | 160 / 3 | +11.3% |
| action | 242.2 | 230.8 | 249.9 | 238.6 | 160 / 3 | -0.2% |
| adapter | 241.2 | 249.4 | 288.7 | 269.2 | 176 / 4 | -2.1% |
| transfer | 168.2 | 187.2 | 192.2 | 202.2 | 160 / 3 | +2.0% |
| refusal | 160.1 | 174.2 | 177.6 | 187.1 | 160 / 3 | +3.7% |
| conversion | 359.7 | 297.4 | 350.1 | 359.7 | 224 / 3 | +4.5% |
| conversionFirst | 499.9 | 433.8 | 571.0 | 614.0 | 304 / 5 | +13.4% |
| resultTransfer | 437.3 | 411.6 | 437.1 | 479.2 | 304 / 5 | +1.1% |

The empty row measures a managed root and its end. First acquisition adds a lazy account and one record, 80 bytes and two allocations over that root, about 204 ns by marginal medians. The remaining 127 admissions add 48 bytes and one allocation each in the density series. Binding a Close method as an action adds 16 bytes and an allocation in this fixture. A direct result transfer and an initial conversion acquisition each reach 304 bytes and five allocations including run and disposal. Refusal measures a charged-limit rejection followed by the producer settling its original grant.


The managed scan is an eight-item `COUNT` without a measured length. Measured COUNT is the traversal-free control. The map is a conversion. Reverse builds an in-memory two-item list, external stages a synthetic backing with a no-op physical action. Action and adapter compare the same resource with a direct release function or a method value. All acquisition density rows execute the same 128 native calls with 0, 1, 16 or 128 opens. No filesystem, browser or network latency is included.

**Shorter paired checks.** The broad B4/B1s scan and reversal estimates were +66.8% and +52.7% but did not pass adjustment over 39 workloads. To reduce the time between arms, repeat only these two cases for another 16 rounds using the same executables. The [raw follow-up](experiments/evidence/private.txt) and [paired analysis](experiments/evidence/private-summary.txt) show the scan rising from 75.3 to 130.5 ns, paired +54.8 ns (+73.6%), and reversal from 93.9 to 156.7 ns, paired +61.7 ns (+66.8%). Both increased in 16 of 16 rounds, adjusted p = 0.000031 within this targeted pair. Both added exactly 80 bytes and one allocation for each operation. These exploratory follow-ups and the direct scope paths justify rejecting the recurring cost. No measurement here shows that all possible exact designs must incur it.

## Live obligations and retained heap

[Churn and peak witnesses](experiments/evidence/B4-focus.txt) maintain one or eight live duties over one million transfers each. High-water counts match, with zero busy actions at observation and one million releases after disposal. Synthetic physical peaks and ledger peaks match at 0, 1, 16 and 128 with zero remaining. The account retains live entries rather than a history of spent claims. A caller retaining its own spent handles still consumes memory.

[Five forced-GC repetitions](experiments/evidence/retention.txt) use weak references and positive controls. Median held-minus-dropped deltas were 80 bytes for an expired root, 160 for an expired child with its root and 48 for a spent grant. The 8 MiB payload was collectible except for an active account or a retained Go parent containing the payload. Heap deltas are approximate and do not bound provider caches. See [source size](architecture.md#size-and-boundaries) and the [public entry delta](qualification.md#released-api).
