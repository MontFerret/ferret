# Performance

Five builds are measured on identical workloads: the baseline B0, and B1 to B4
as described in the [experiment guide](experiments/README.md#builds). Each
configuration runs as a fresh process once per round, for 16 interleaved
rounds. B0 runs twice, as B0 and B0′, and the
difference between the two is the noise floor. The
[method](experiments/README.md#measurement-method) and the raw samples are in
[`experiments/evidence/bench`](experiments/evidence/bench).

The campaign ran while unrelated work was using the machine
([load per round](experiments/evidence/bench/raw/load.txt)). Other work can
only slow a sample down, so the tables use the fastest of the 16 rounds for
each benchmark and build. On that estimator B0′ differs from B0 by 0.25% at
the median and by 1.5% at most. On medians the same pair differs by up to 8.5%
on the allocation-heavy short-traversal workloads, which is too coarse for
this comparison. Both estimators are in every
[`compare-*.tsv`](experiments/evidence/bench), and `benchstat` output is
beside them. Differences below 1.5% are not findings.

Three comparisons answer three different questions, and none of them replaces
the others.

| Comparison | Question |
| --- | --- |
| B1 against B0 | What does the execution context cost by itself? |
| B4 against B3 | What does the whole new protocol cost once the legacy tracker no longer hides or adds anything? |
| B4 against B0 | What is the net effect of replacing the legacy tracker with the candidate? |

## Result against the policy

| Policy of the brief | Result |
| --- | --- |
| No ownership allocation per ordinary call | Met. Dispatch workloads gain one allocation per execution and none per call |
| No ownership lookup, lock or atomic on ordinary dispatch | Met for lookups and locks, by count: zero on every acquisition-free dispatch and Ferret-owned traversal workload measured ([counters](experiments/evidence/counters.txt)). Atomics are not counted. The patch adds no ownership code to call dispatch |
| No bookkeeping proportional to ordinary invocations | Met for ownership bookkeeping. One cost remains that is proportional to calls and is not bookkeeping: a native that polls its context pays about 1 ns more per poll, because the context it receives is one forwarding level deeper |
| Bounded fixed execution cost | About 32 ns, 64 B and one allocation per execution. That is 36% of a raw-VM `RETURN 1`, 2% through the engine and 3% through a reused session |
| No additional allocation for a scope that acquires nothing | Met in VM `FOR` loops. Not met in runtime helpers, SDK decode and stdlib constructions over a host collection: one 48-byte allocation per operation |
| 5% review trigger | Crossed by the fixed cost on the shortest raw-VM programs, and by the scope cost on host traversal and construction when measured against B3. See [what needs a decision](#what-needs-a-decision) |

## Fixed execution cost

Every execution allocates one 48-byte authority, seals it and hands off to the
result. Nothing else is done for an execution that acquires nothing.

| Workload | B0 | B1 − B0 | B4 − B3 | B4 − B0 | B4 − B0 memory, allocations |
| --- | ---: | ---: | ---: | ---: | ---: |
| `VM/const` | 90.5 ns | +36 ns (+39.2%) | +31 ns (+33.2%) | +32 ns (+35.8%) | +64 B, +1 |
| `VM/short-native-call` | 125 ns | +34 ns (+27.7%) | +34 ns (+29.1%) | +26 ns (+20.6%) | +64 B, +1 |
| `VM/short-native-loop` | 397 ns | +32 ns (+8.0%) | +32 ns (+9.1%) | -17 ns (-4.2%) | +64 B, +1 |
| `VM/short-host-traversal` | 435 ns | +34 ns (+7.8%) | +68 ns (+17.7%) | +19 ns (+4.3%) | +112 B, +1 |
| `Engine/const` | 1.35 µs | +26 ns (+1.9%) | +42 ns (+3.1%) | +28 ns (+2.1%) | +64 B, +1 |
| `Engine/short-native-call` | 1.38 µs | +30 ns (+2.2%) | +36 ns (+2.6%) | +18 ns (+1.3%) | +64 B, +1 |
| `Engine/short-host-traversal` | 1.79 µs | +41 ns (+2.3%) | +80 ns (+4.6%) | +37 ns (+2.1%) | +112 B, +1 |
| `Session/const` | 1.02 µs | +33 ns (+3.2%) | +38 ns (+3.8%) | +30 ns (+2.9%) | +64 B, +1 |
| `Session/short-native-call` | 1.05 µs | +29 ns (+2.8%) | +27 ns (+2.6%) | +17 ns (+1.6%) | +64 B, +1 |
| `Session/short-host-traversal` | 1.48 µs | +32 ns (+2.2%) | +80 ns (+5.6%) | +26 ns (+1.8%) | +112 B, +1 |

The cost is constant per execution: about 32 ns, 64 B and one allocation. It
is a large fraction of a 90 ns raw-VM `RETURN 1` and a small fraction of the
same program through the engine or a reused session. The Fable OWN.X2c study
reported 40 to 50 ns for its integrated short run.

The protocol's share, measured alone:

| `own/BenchmarkExecution` | 1 processor | 2 processors | Memory | Allocations |
| --- | ---: | ---: | ---: | ---: |
| `begin` | 16.4 ns | 11.0 ns | 48 B | 1 |
| `begin+seal` | 26.1 ns | 19.9 ns | 48 B | 1 |
| `begin+seal+result+close` | 39.4 ns | 26.7 ns | 72 B | 2 |
| `begin+seal+embedded-result+close` | 27.2 ns | 20.5 ns | 48 B | 1 |
| `begin+abort` | 23.8 ns | 18.4 ns | 48 B | 1 |

The integrated cost is higher than the protocol's share for two reasons that
are properties of the patch, not of the architecture. The result embeds the
24-byte `own.Result`, which moves it from the 64-byte to the 80-byte size
class. And every context method that host code calls goes through one more
forwarding level.

### Reconciling the OWN.X2c figures

The two reports measured different slices with different representations.

| Slice | Astra OWN.X2c | Fable OWN.X2c | This study, 1 and 2 processors |
| --- | ---: | ---: | ---: |
| Begin only | 152 ns, 200 B, 3 allocations | n/a | 16 and 11 ns, 48 B, 1 allocation |
| Begin and seal | n/a | 25 ns, 48 B, 1 allocation | 26 and 20 ns, 48 B, 1 allocation |
| Begin, seal, result, close | 195 ns, 232 B, 4 allocations | n/a | 27 and 21 ns, 48 B, 1 allocation with the result embedded as in the patch. 39 and 27 ns, 72 B, 2 allocations with a separate result |
| Empty scope | 184 ns, 168 B, 3 allocations | 39.8 ns, 112 B, 1 allocation | S0 footprint: 32 and 25 ns, 112 B, 1 allocation. S1: 22 and 14 ns, 48 B, 1 allocation. S2: 20 and 17 ns and 48 B more in an existing allocation |

The Astra figure for setup covers less lifecycle work than the Fable figure,
not more, and still costs six times as much. The difference is the
representation. Astra's begin eagerly builds a ledger with a mutex, a list, a
wait group and a `context.WithValue` link. The compact context defers all of
that to the first acquisition. Covering Astra's complete slice with the
compact representation costs 27 ns with the result embedded and 39 ns with a
separate result, a fifth to a quarter of Astra's begin alone. The
settlement barrier, which the compact OWN.X2c prototype lacked, adds nothing
to an execution that acquires nothing, because the pending counts live on the
lazily created account.

The same holds for the empty scope. The reference footprint reproduces the
Fable figure. The slim scope is cheaper, and embedding it removes its
allocation.

## Ordinary dispatch and Ferret-owned traversal

Each workload performs 128 operations of its kind per execution.

| Workload, raw VM | B0 | B0′ | B1 vs B0 | B2 vs B1 | B3 vs B0 | B4 vs B3 | B4 vs B0 | Allocations, B4 − B3 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `native-fixed1-128` | 7.15 µs | +0.1% | +1.1% | +2.3% | -15.1% | +1.2% | -14.1% | +1 |
| `native-fixed2-128` | 8.64 µs | +0.0% | -0.6% | +2.6% | -19.9% | +0.8% | -19.2% | +1 |
| `native-variadic-128` | 11.8 µs | -0.3% | +0.3% | +1.0% | -15.2% | +0.6% | -14.7% | +1 |
| `getter-128` | 8.20 µs | -0.2% | +0.6% | +0.7% | -10.1% | -0.1% | -10.2% | +1 |
| `capability-index-128` | 6.78 µs | -0.9% | -0.4% | +2.1% | -12.7% | +0.6% | -12.2% | +1 |
| `capability-length-128` | 8.78 µs | -0.2% | -1.9% | -0.2% | -35.1% | +1.1% | -34.4% | +1 |
| `native-iteration-128` | 4.89 µs | +0.6% | +1.1% | +0.1% | -10.4% | +1.2% | -9.3% | +1 |
| `native-short-traversals-128` | 31.4 µs | -0.6% | +1.8% | -0.1% | -12.4% | +1.9% | -10.8% | +1 |
| `nested-native-11x11` | 6.37 µs | +0.2% | +0.7% | +0.4% | -11.6% | +0.3% | -11.4% | +1 |
| `sort-short-traversals-128` | 183 µs | -0.0% | +1.1% | +0.9% | -34.3% | +0.5% | -34.0% | +1 |
| `collect-short-traversals-128` | 209 µs | +0.0% | -0.1% | +0.6% | -33.5% | -0.3% | -33.6% | +1 |
| `object-literal-traversals-128` | 43.7 µs | +0.8% | +1.0% | +1.1% | -9.0% | +0.7% | -8.3% | +1 |
| `loop-result-traversals-128` | 46.1 µs | +0.1% | +0.1% | +1.2% | -10.9% | +0.5% | -10.5% | +1 |
| `count-native-128` | 8.41 µs | +0.2% | +0.8% | +1.3% | -18.3% | +0.9% | -17.6% | +1 |
| `reverse-native-128` | 14.8 µs | -0.2% | +2.8% | +3.9% | -10.1% | +4.2% | -6.3% | +1 |

Against B3 the candidate is within the noise floor on every dispatch and
Ferret-owned traversal workload except two. `native-short-traversals-128` is
1.9% slower, about 4 ns per traversal, and B1 shows the same 1.8% against B0:
it is the deeper context, not a scope. `reverse-native-128` is discussed
below. The instrumented
build counts zero ownership lookups, context walks and locks on all of them.
Atomic operations are not counted. The patch adds no ownership code to call
dispatch, and CPU profiles of three dispatch workloads show no ownership
frame. The profile of `RETURN 1` shows begin, seal, handoff and result close
([profile](experiments/evidence/profile.txt)).

`reverse-native-128` costs about 4 ns more per `REVERSE` than on B3.
The context alone accounts for most of it: B1 is 2.8% slower than B0 on this
workload, because `Array.New` and population poll a context that is one
forwarding level deeper. The rest is the static type check that decides not to
open a scope. The total is 4.2% against B3, under the review trigger, and the
workload is 6.3% faster than on B0.

### The OWN.X2c latency gaps

| Gap reported in OWN.X2c | Here |
| --- | --- |
| Fable: `capability-128` +3.5% with the context alone | Not reproduced. On B1 against B0, `capability-index-128` is −0.4% and `getter-128` +0.6%, inside the noise floor. `capability-length-128` is 1.9% faster, which is outside it and unexplained |
| Astra: short raw-VM programs slower than the mechanism explains | Reproduced as the fixed cost above, and attributed below |

## Scope representations

Host traversal and construction are where a private scope exists. The table
gives the cost per scoped operation on the candidate against B3, which has no
ownership mechanism at all.

| Workload, raw VM | Scoped operations | B0 | B2 vs B1 | B3 vs B0 | B4 vs B3 | Per operation, B4 − B3 | Memory and allocations per operation | B4 vs B0 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `host-long-traversal-128` | 1 | 5.72 µs | +5.7% | -9.6% | +2.3% | +119 ns | +48 B, +0 | -7.5% |
| `host-short-traversals-128` | 128 | 30.7 µs | +62.7% | -10.5% | +14.6% | +31 ns | +48 B, +0 | +2.5% |
| `nested-host-11x11` | 12 | 6.00 µs | +28.9% | -11.0% | +8.3% | +37 ns | +48 B, +0 | -3.5% |
| `count-host-128` | 128 | 13.0 µs | +26.4% | -24.2% | +31.8% | +24 ns | +48 B, +1 | -0.1% |
| `to-array-host-128` | 128 | 21.2 µs | +16.6% | -14.2% | +19.4% | +28 ns | +48 B, +1 | +2.5% |
| `reverse-host-128` | 128 | 20.9 µs | +16.0% | -14.2% | +17.8% | +25 ns | +48 B, +1 | +1.0% |

The per-operation figures are the whole cost of an exact private lifetime that
acquires nothing: opening the scope, passing its context to the producer,
ending it, and in the VM keeping the traversal on the guard stack.

The same workloads under each [representation](scopes.md#alternatives), per
scoped operation against B3, as time and allocations:

| Workload | S0 | S1 | S2 | S3 |
| --- | ---: | ---: | ---: | ---: |
| `host-long-traversal-128` | +146 ns, +1 | +79 ns, +1 | +71 ns, +0 | +119 ns, +0 |
| `host-short-traversals-128` | +49 ns, +1 | +28 ns, +1 | +24 ns, +0 | +31 ns, +0 |
| `nested-host-11x11` | +55 ns, +1 | +35 ns, +1 | +32 ns, +0 | +37 ns, +0 |
| `count-host-128` | +42 ns, +1 | +24 ns, +1 | +24 ns, +1 | +24 ns, +1 |
| `to-array-host-128` | +45 ns, +1 | +25 ns, +1 | +26 ns, +1 | +28 ns, +1 |
| `reverse-host-128` | +40 ns, +1 | +22 ns, +1 | +23 ns, +1 | +25 ns, +1 |
| `native-short-traversals-128` | +54 ns, +1 | +32 ns, +1 | +29 ns, +0 | +4 ns, +0 |
| `count-native-128` | +1 ns, +0 | +0 ns, +0 | +1 ns, +0 | +0 ns, +0 |
| `reverse-native-128` | +44 ns, +1 | +27 ns, +1 | +27 ns, +1 | +4 ns, +0 |

S3 differs from S2 only on Ferret-owned values, where it opens no scope.
On host values S3 first runs the static type check that S2 does not need. That
is the difference between the two columns: up to 7 ns per traversal, 2.8% on
`host-short-traversals-128`, which is above the noise floor. `host-long-traversal-128` has one
scope in a 5.7 µs execution, so its row is the fixed cost and noise.

The findings are in [scopes](scopes.md#measured-cost).

### Beside the legacy tracker

B2 adds the same scopes while the legacy tracker is still present.

| Workload | S0 | S1 | S2 | S3 |
| --- | ---: | ---: | ---: | ---: |
| `host-long-traversal-128` | +219 ns | +215 ns | +232 ns | +330 ns |
| `host-short-traversals-128` | +150 ns | +134 ns | +137 ns | +153 ns |
| `nested-host-11x11` | +159 ns | +140 ns | +139 ns | +146 ns |
| `count-host-128` | +45 ns | +28 ns | +27 ns | +27 ns |
| `to-array-host-128` | +42 ns | +27 ns | +27 ns | +27 ns |
| `reverse-host-128` | +41 ns | +26 ns | +24 ns | +26 ns |

In the three `FOR` workloads this is several times the cost of the same scopes
on B4. The helper workloads cost the same on both. The scoped iterator
wrapper has a `Close` method, so the legacy tracker treats every one as an
owned resource and tracks it through its register. The interaction is a cost
of running both mechanisms and disappears with the tracker. OWN.X2c measured
its scopes in this configuration.

## Acquisition

128 operations per execution, of which d acquire.

| Family | Build | d = 0, whole execution and its allocations | d = 1, per acquisition | d = 16, per acquisition | d = 128, per acquisition |
| --- | --- | ---: | ---: | ---: | ---: |
| `published-native` | B1 | 8.04 µs, 12 | +205 ns, +2.0 | +94 ns, +1.1 | +79 ns, +1.0 |
| `published-native` | B2 | 8.13 µs, 12 | +177 ns, +2.0 | +93 ns, +1.1 | +79 ns, +1.0 |
| `published-native` | B4 | 6.52 µs, 12 | +190 ns, +2.0 | +95 ns, +1.1 | +79 ns, +1.0 |
| `private-vm-traversal` | B1 | 29.3 µs, 653 | +168 ns, +2.0 | +89 ns, +1.1 | +78 ns, +1.0 |
| `private-vm-traversal` | B2 | 49.4 µs, 653 | +291 ns, +3.0 | +174 ns, +2.1 | +158 ns, +2.0 |
| `private-vm-traversal` | B4 | 29.2 µs, 653 | +253 ns, +3.0 | +168 ns, +2.1 | +161 ns, +2.0 |
| `private-count` | B1 | 11.8 µs, 141 | +188 ns, +2.0 | +92 ns, +1.1 | +80 ns, +1.0 |
| `private-count` | B2 | 15.2 µs, 269 | +248 ns, +3.0 | +188 ns, +2.1 | +160 ns, +2.0 |
| `private-count` | B4 | 11.7 µs, 269 | +282 ns, +3.0 | +174 ns, +2.1 | +157 ns, +2.0 |
| `destination-reverse` | B1 | 21.2 µs, 400 | +162 ns, +2.0 | +90 ns, +1.1 | +83 ns, +1.0 |
| `destination-reverse` | B2 | 24.6 µs, 528 | +280 ns, +3.0 | +194 ns, +2.1 | +183 ns, +2.0 |
| `destination-reverse` | B4 | 20.8 µs, 528 | +229 ns, +3.0 | +190 ns, +2.1 | +187 ns, +2.0 |

| `own/BenchmarkAcquisition` | 1 processor | 2 processors | Memory | Allocations |
| --- | ---: | ---: | ---: | ---: |
| `execution-first` | 164 ns | 139 ns | 240 B | 3 |
| `execution-128` | 9.56 µs | 7.59 µs | 8368 B | 130 |
| `scope-first` | 186 ns | 151 ns | 224 B | 3 |
| `early-release` | 84.1 ns | 70.5 ns | 64 B | 1 |

The first acquisition of an execution creates the account. A scope's first
acquisition also creates its private set. After that an acquisition costs one
64-byte grant. Published acquisitions are held until the result closes, so
their peak equals d. Private ones end with their operation, and their peak is
one ([raw samples](experiments/evidence/bench/raw) report `peak-live`).

## The legacy tracker and the net effect

B3 removes the legacy tracker and nothing else, and is not a correct system:
it leaks every host closer ([manifest](experiments/MANIFEST.md#b3)). It
measures what the tracker costs programs that hold no resources.

| Workload | B0 | B0′ | B1 vs B0 | B3 vs B0 | B4 vs B3 | B4 vs B0 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `X1VM/scalar-loop` | 947 µs | -0.3% | -0.4% | -10.2% | +0.1% | -10.1% |
| `X1VM/filter-loop` | 657 µs | -0.1% | -1.0% | -7.5% | -0.6% | -8.1% |
| `X1VM/object-build` | 489 µs | +0.2% | -0.2% | -10.8% | -0.5% | -11.2% |
| `X1VM/nested-output` | 209 µs | -0.0% | -0.2% | -11.8% | -1.0% | -12.6% |
| `X1VM/sort-collect` | 545 µs | -0.1% | -0.7% | -6.5% | -0.9% | -7.3% |
| `X1VM/udf-calls` | 1336 µs | -0.2% | +0.1% | -7.8% | -0.0% | -7.8% |
| `X1VM/udf-recursion` | 2026 µs | -0.0% | -0.3% | -7.6% | -0.2% | -7.8% |
| `X1VM/host-calls-scalar` | 722 µs | +0.2% | -0.6% | -12.3% | -1.1% | -13.2% |
| `X1VM/host-calls-value` | 1010 µs | +0.5% | -0.1% | -15.3% | -0.7% | -15.9% |
| `X1VM/stdlib-strings` | 248 µs | +0.3% | -0.2% | -11.1% | -0.5% | -11.5% |
| `X1Engine/scalar-loop` | 961 µs | -0.3% | -1.6% | -10.4% | +0.2% | -10.3% |
| `X1Engine/filter-loop` | 664 µs | -0.0% | -1.3% | -7.4% | -0.3% | -7.7% |
| `X1Engine/object-build` | 1330 µs | -0.1% | +0.0% | -3.8% | -1.3% | -5.0% |
| `X1Engine/nested-output` | 679 µs | -0.1% | +0.5% | -3.5% | +0.2% | -3.3% |
| `X1Engine/sort-collect` | 905 µs | -0.6% | -0.3% | -3.4% | -0.6% | -4.0% |
| `X1Engine/udf-calls` | 1338 µs | -1.3% | -0.5% | -8.5% | -0.1% | -8.6% |
| `X1Engine/udf-recursion` | 2019 µs | +0.0% | +0.1% | -6.9% | -0.1% | -7.0% |
| `X1Engine/host-calls-scalar` | 720 µs | +0.5% | -0.6% | -11.6% | -1.0% | -12.4% |
| `X1Engine/host-calls-value` | 1012 µs | +0.1% | -0.5% | -15.0% | -0.8% | -15.7% |
| `X1Engine/stdlib-strings` | 302 µs | -0.4% | -0.6% | -8.9% | -0.4% | -9.3% |

The tracker costs resource-free programs up to 35%. Its cost follows the
amount of register traffic and is about zero on `RETURN 1`. The candidate keeps that gain on
everything except the fixed cost and the host scopes. The
ten workloads of the OWN.X1 study, raw and through the engine, are all faster
on B4 than on B0.

The gain must not be read as paying for the scope cost. The two are
independent. A reconstruction could remove the tracker's ordinary-path cost
without adopting this protocol, and the honest price of the protocol is the
B4 against B3 column.

| Workload | B0 | B0′ | B1 vs B0 | B3 vs B0 | B4 vs B3 | B4 vs B0 | B4 − B0 memory, allocations |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `Engine/const` | 1.35 µs | -1.0% | +1.9% | -1.0% | +3.1% | +2.1% | +64 B, +1 |
| `Engine/short-native-call` | 1.38 µs | -0.7% | +2.2% | -1.3% | +2.6% | +1.3% | +64 B, +1 |
| `Engine/short-host-traversal` | 1.79 µs | +0.2% | +2.3% | -2.4% | +4.6% | +2.1% | +112 B, +1 |
| `Engine/native-fixed1-128` | 8.60 µs | +0.2% | +1.1% | -12.0% | -0.2% | -12.1% | +64 B, +1 |
| `Engine/host-short-traversals-128` | 36.4 µs | +0.7% | +0.3% | -8.5% | +12.7% | +3.1% | +6208 B, +1 |
| `Engine/count-host-128` | 14.3 µs | +0.0% | +2.1% | -20.4% | +27.5% | +1.5% | +6208 B, +129 |
| `Engine/reverse-host-128` | 23.3 µs | -1.0% | +0.3% | -13.3% | +17.0% | +1.5% | +6208 B, +129 |
| `Session/const` | 1.02 µs | -1.3% | +3.2% | -0.8% | +3.8% | +2.9% | +64 B, +1 |
| `Session/short-native-call` | 1.05 µs | -1.0% | +2.8% | -1.0% | +2.6% | +1.6% | +64 B, +1 |
| `Session/short-host-traversal` | 1.48 µs | +0.0% | +2.2% | -3.7% | +5.6% | +1.8% | +112 B, +1 |
| `Session/native-fixed1-128` | 8.27 µs | +0.3% | +1.3% | -12.9% | -0.0% | -12.9% | +64 B, +1 |
| `Session/host-short-traversals-128` | 36.3 µs | -0.2% | -0.3% | -9.0% | +12.5% | +2.4% | +6208 B, +1 |
| `Session/count-host-128` | 14.1 µs | -0.9% | +1.2% | -22.1% | +28.5% | +0.1% | +6208 B, +129 |
| `Session/reverse-host-128` | 22.8 µs | +0.4% | +1.0% | -12.8% | +16.3% | +1.4% | +6208 B, +129 |

## Attribution

| Delta | Source |
| --- | --- |
| +64 B and +1 allocation per execution | The 48-byte authority. And 16 B because `vm.Result` grows by the embedded 24-byte `own.Result` from the 64-byte to the 80-byte size class |
| About +32 ns per execution | Begin, seal and handoff, 21 to 27 ns in isolation. The rest is the larger result and one more forwarding level on the context |
| About +1 ns per context poll in a native | `Err` forwards to the parent through one explicit method: 1.9 ns against 0.9 ns for `context.Background()`. `Deadline` and `Done` forward the same way and are not measured. A scope context adds another level, 2.9 ns |
| `reverse-native-128`, about +4 ns per call | The context polls of `Array.New` and of population, and one static type check that decides not to open a scope |
| Per host traversal in the VM, no allocation | The iterator wrapper grows from 48 to 96 bytes, one compare-and-swap ends the scope, one guard is pushed and popped |
| Per host traversal or construction in a helper, one allocation | The 48-byte scope has no existing allocation to live in |

Deltas above the noise floor that have no attribution. All are under 3%.

| Delta | Note |
| --- | --- |
| `capability-length-128`, B1 1.9% faster than B0 | Not a regression. Unexplained |
| `native-fixed1-128`, `native-fixed2-128`, `capability-index-128`, B2 2.1% to 2.6% slower than B1 | B2 is a control build with both mechanisms present. The candidate is within 1.2% of B3 on the same workloads |
| `VM/const`, B3 2.0% slower than B0 | About 2 ns on a control build |
| `Engine/count-host-128`, B1 2.1% slower than B0 | The raw-VM form of the same workload is +0.1% |

The forwarding methods were first promoted from an embedded `context.Context`.
On this toolchain a promoted interface method costs about 10 ns per call, the
same as one `context.WithValue` layer of the standard library, against 2 ns
for a method written out (`own/BenchmarkContextForwarding`). In that earlier
revision, whose samples are not part of the committed evidence,
`reverse-native-128` was a third slower on B1 than on B0. The explicit methods
removed that.

| `own/BenchmarkContextForwarding` | 1 processor | 2 processors | Memory | Allocations |
| --- | ---: | ---: | ---: | ---: |
| `parent` | 0.9 ns | 0.9 ns | 0 B | 0 |
| `authority` | 1.9 ns | 1.9 ns | 0 B | 0 |
| `scope-in-authority` | 2.9 ns | 2.9 ns | 0 B | 0 |
| `promoted-reference` | 9.7 ns | 9.6 ns | 0 B | 0 |
| `stdlib-WithValue` | 9.4 ns | 9.7 ns | 0 B | 0 |

## Retention and footprint

| Measure | Value | Evidence |
| --- | --- | --- |
| Authority, scope | 48 B each | `own/TestRepresentationSizes` |
| Result, embedded | 24 B | Same |
| Account, created by the first acquisition | 128 B | Same |
| Private set, created by a scope's first acquisition | 64 B | Same |
| Grant | 56 B, a 64-byte allocation | Same |
| Retained by an expired execution context | The 48-byte authority and its Go parent. Not the ledger and not the result | `own/TestExpiredExecutionContextRetainsNoLedger`, `own/TestExpiredExecutionContextDoesNotRetainLiveResult` |
| Retained by an ended scope context | The scope and its Go parent | `own/TestEndedScopeContextRetainsNoLedger` |
| Live metadata after acquire and release churn | None | `own/TestChurnLeavesNoBookkeeping` |
| Protocol source | 1,659 lines, about 130 of them research switches and counters | [`experiments/own`](experiments/own) |
| Integration, non-test source | +760 and −998 lines in 19 files | [`b4.patch`](experiments/patches/b4.patch) |
| Public API | No declaration of `pkg/runtime`, `pkg/sdk` or `pkg/vm` removed or changed. 12 additions in `pkg/sdk`, 2 in `pkg/vm`, one of them research-only | [API oracle](experiments/evidence/apidiff.txt) |

## What needs a decision

| Cost | Size | Affected |
| --- | --- | --- |
| Fixed execution cost | About 32 ns, 64 B and one allocation. +36% on a 90 ns raw-VM `RETURN 1`, +2% to +3% through the engine or a session | Every execution. Visible only in very short raw-VM programs |
| Helper scope over a host collection | One 48-byte allocation and about 25 ns per operation. +18% to +32% against B3 on a workload of nothing but such operations, −0.1% to +2.5% against B0 | `COUNT`, `TO_ARRAY` and other `runtime.ForEach`, `ToList` and `ToMap` callers, SDK decode, `REVERSE`, `MERGE` and `RANDOM::SHUFFLE`, when the argument is not a Ferret-owned value |
| VM scope over a host collection | About 30 ns and 48 B per traversal, no allocation. +15% against B3 on a workload of nothing but one-element traversals, +2.5% against B0 on the raw VM and +3.1% through the engine | `FOR` over a host iterable |
| Context forwarding | About 1 ns per context poll. Up to +2.8% on the workloads measured | Natives that poll their context |

The first is a bounded fixed cost, for which the brief allows an explicit
exception. The second and third are recurring traversal and construction
costs, for which it assumes none. They are confined to host collections, they
are the minimum found for an exact scope ([scopes](scopes.md#the-residual-cost)),
and net of the tracker's removal they stay within about 3% of the baseline. Whether that is acceptable is the maintainer's decision
([decisions](decisions.md#outstanding-decisions), E1 and E11).

## Limits of the measurement

One machine, an Apple M2 Max, Darwin on arm64, Go 1.27.4
([environment](experiments/evidence/bench/environment.txt)), two processors
per benchmark process.
Workloads are synthetic and each isolates one operation kind, so percentages
are upper bounds for that kind and say little about mixed programs. No hosted
campaign was run. The machine was not idle, which is why the fastest round is
reported. A complete earlier campaign on an idle machine, on a revision of the
patches that differed in one helper, gave medians within about one percentage
point of the figures here. It is not committed. The composition of the 64 B
per execution was confirmed with a scratch memory profile, also not committed.
