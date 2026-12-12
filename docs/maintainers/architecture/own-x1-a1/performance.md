# The price of the ordinary path and of a real acquisition

**Ordinary calls can keep their allocation count.** They still pay for normal dispatch and isolated cleanup diagnostics. The primary builds made raw results larger and C's ordinary compatibility adapter had a measurable latency cost. C had a substantial advantage when a declared producer seldom opened anything. Much of B's penalty came from issuing authority eagerly. The measured difference nearly disappeared when every call opened a resource.

## Comparison design

Modern raw timings include result close and use Full optimization with a reused VM. FreshVM also includes VM construction and close. March uses O1 and returns a bare value without either close. Eager uses the engine default and includes public delivery. Overlap includes two runs. Register times environment construction alone. Output is checked separately from timing. Managed runs also check aggregate starts, refusals and closes. A run returning the right value with the wrong physical state fails qualification. Rates are sequential operations per second, computed from median ns/op. No concurrency scaling or I/O throughput is implied.

Each binary runs in a fresh process for each round with a 150 ms Go benchmark target and `-test.cpu=2`. Each rotation is followed by its reverse. [Replay](replay.md) records the host, pins, environment and commands. The [analyzer](testdata/stats/main.go) reports medians, quartiles and within-round paired changes. Ratios of separate medians may differ. Raw rows contain operation counts, allocation counts and bytes. All runs were local. Benchmark processes were serial within and across these campaigns, but background load included some independent builds and tests. There was no core pinning or thermal control. Treat small timing differences, particularly overlapping quartiles, as inconclusive. The repeated controls make large effects easier to distinguish from host variation.

| Campaign | Raw samples and order | What it isolates |
| --- | --- | --- |
| [Original replay](evidence/before/table.md) | [10 rounds](evidence/before/), [benchstat](evidence/before/contrast.txt) | Re-establish the four revisions. The original Items rescue list is unsuitable as ownership evidence. |
| [Seven builds](evidence/ordinary/table.md) | [14 rounds](evidence/ordinary/), [order](evidence/ordinary/order.log) | 7 ordinary shapes and 21 scale cases on the same source programs. Earlier integrated build. |
| [Unmanaged control](evidence/matched/table.md) | [16 rounds](evidence/matched/), [order](evidence/matched/order.log) | Final ordinary runs against the same VM stripped of experimental owner fields and dispatch changes. [Earlier repetition](evidence/control/table.md). |
| [Managed programs](evidence/density/table.md) | [18 rounds](evidence/density/), [order](evidence/density/order.log) | 14 common rows and C's cached recipe. [Earlier repetition](evidence/managed/table.md). |
| [Deferred B](evidence/deferred/table.md) | [18 rounds](evidence/deferred/), [order](evidence/deferred/order.log) | Change when permission is created. Same four density cases. |
| [Result layout](evidence/layout/table.md) | [14 rounds](evidence/layout/), [order](evidence/layout/order.log) | C and a smaller result with the same dispatch. |

March has a different return protocol. Main and base lack the published teardown's host isolation. Published teardown uses legacy discovery. They are historical whole-system references. The unmanaged control is equivalent on the measured **ordinary** programs only. A does not provide B/C's common independent admission guarantee, including nested and conversion work. Its times price a restricted provider model. B and C share the ledger and exercise the same physical obligations in the conditional case. B additionally lends access to eligible helpers. C's unrestricted operation scope is stronger than PrivateOnly. These differences limit generalization even when reported FQL results coincide.

## Ordinary calls

During the original [paired replay](evidence/before/paired.md), the 128 fixed-call loop measured 8,285 ns on main and 9,801 ns on teardown, adding 1,152 B and nine allocations. In the seven-way run the corresponding medians were 8,410 and 9,658 ns with the same allocation difference. March ran in 6,210.5 ns, common base in 8,339.5. A/B/C measured 8,651.5 / 8,572.5 / 9,065 ns. These controls combine changes in classification, VM implementation and failure guarantees.

The final matched run better separates ownership integration from ordinary execution. Times are ns/op. The allocation count in the last column applies to all four builds.

| Program | Unmanaged | A | B | C | B/op unmanaged → candidates | allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Scalar | 107.8 | 141.4 | 139.4 | 139.6 | 80 → 112 | 1 |
| Fresh VM | 1,132.5 | 1,182 | 1,182 | 1,218 | 2,504 → 2,664 | 22 |
| Arithmetic loop | 7,137.5 | 7,178.5 | 7,189 | 7,225.5 | 4,456 → 4,488 | 11 |
| UDF | 12,831 | 12,681.5 | 12,931 | 12,872 | 4,456 → 4,488 | 11 |
| 128 fixed | 8,515 | 8,560.5 | 8,636.5 | 8,854.5 | 5,608 → 5,640 | 20 |
| 128 variadic | 10,154.5 | 10,202.5 | 10,092.5 | 10,607 | 7,656 → 7,688 | 148 |
| 64 nested arrays | 2,705.5 | 2,698.5 | 2,737 | 2,709 | 2,792 → 2,824 | 132 |

Fixed throughput was 117,440 / 116,816 / 115,788 / 112,937 executions/s in column order. C's lifted fixed path was +5.3% paired versus unmanaged, with a +1.8% to +7.3% middle half. Its lifted variadic path was +5.9%. A and B were within 1.2% on both shapes. The earlier control showed +5.6% and +4.3% for C. The direct typed FixedNative comparison against B's ordinary registration was +2.7% for C, with the same 5,640 B and 20 allocations. This latter row has a different harness from Ordinary/Fixed. It is inappropriate to subtract their absolute times to infer the cost of one adapter.

**Attribution.** The ordinary callback path in [dispatch](testdata/build/main.go) allocates no new ownership context, issues no authority and performs no reservation, ownership locking, classification, graph walk or reference count. A and B inspect cached use. C dispatches a typed target and checks the Outcome. A larger zero record, route pointer, result transfer and empty drain still have a price. The 29–32% scalar slowdown alone rules out describing the primary implementations as free. Registration of a fixed and conditional function cost C 58 allocations and 3,728 B versus B's 53 and 3,589 B. That measures environment construction. Warmup and cold plan compilation are separate.

[Scale](testdata/src/scale.txt) repeats fixed, one-argument variadic and five-argument staged calls. At 1, 2, 16, 17, 18, 128 and 65,536 calls, fixed B used 9, 10, 10, 11, 12, 20 and 134,687 allocations. Teardown has the same counts. A fresh attempt uses the route's first slot, then batches of 16 start at 2, 18 and so on. The 17th call also crosses a result growth boundary, visible as +512 B from 16, versus +128 B at 18. One-argument variadic calls add one allocation per call in these rows. The five-argument path reuses scratch. At 65,536 calls C's fixed, variadic and staged medians were 6.02, 6.61 and 8.04 ms. The count difference between main and teardown at that scale includes 4,096 attempt batches and the route. Loop values and output storage are substantial in every build.

The [plain](evidence/final/plain-escape.txt), [A](evidence/final/A-escape.txt), [B](evidence/final/B-escape.txt) and [C](evidence/final/C-escape.txt) compiler excerpts show batch and argument escapes plus the candidate-specific paths. Escape analysis identifies sites, not how often they run. Cancellation checks, diagnostic attempt settlement and atomic isolation remain on all matched ordinary paths. The paired control and the [identity accessor probe](traversal.md) are independent checks on the attribution.

## Can a scalar avoid the larger record?

The [compact variation](testdata/build/main.go) of C carries the configured limit and moves both the legacy closer set and the transferred record out of line. It skips an empty handoff and drain, allocating a detached record on transfer of actual work or on conversion. The [paired measurement](evidence/layout/table.md) cut a scalar from 112 to 64 B and from 129.8 to 102.4 ns, a −20.8% paired median. Fixed and variadic ordinary loops saved the same 48 B with no convincing timing difference. The cost moved to results carrying work. A nested alias, conversion and eager delivery each added one allocation, and a pair of overlapping results added two. Total bytes on those rows held steady. This comparison changes layout and empty-path control flow together. It demonstrates that the larger ordinary result is avoidable. It does not establish an optimal layout or a speedup relative to a simultaneous unmanaged control. [FQL](evidence/final/compact.txt) and [race](evidence/final/compact-race.txt) checks covered this variation.

## How often does a capable function open anything?

[Conditional](testdata/src/managed.txt) always performs 128 calls. Each immediate return is the input integer. A live return reads as 42 and retires at raw close. All modes check physical start and close counts. The table uses the separate deferred campaign, shown as median ns / allocations per execution.

| Actual opens | B eager | B first use | C direct Outcome |
| ---: | ---: | ---: | ---: |
| 0 | 31,248 / 791 | 15,883 / 276 | 11,571.5 / 148 |
| 1 | 31,905 / 803 | 16,658.5 / 296 | 12,372 / 168 |
| 16 | 37,774.5 / 953 | 24,644.5 / 521 | 20,293 / 393 |
| 128 | 76,176 / 2,073 | 81,476 / 2,201 | 74,986 / 2,073 |

With no opens, B first use removes 515 allocations relative to eager B. It still uses 6,144 B and 128 allocations more than C, one revocable wrapper per attempt. At one open the difference is 6,176 B and 128 allocations. C's conditional return avoids ownership work on the immediate branch. At 128 opens the lazy wrapper makes B more expensive. The [primary campaign](evidence/density/table.md) independently put C at −62.1%, −60.4%, −44.2% and −0.2% paired against eager B. The dense interval spans zero. C's reusable recipe saved 128 allocations and 2,048 B versus its dense capturing return. Reuse only applies to an operation with stable inputs.

A measured 14,987 ns and 276 allocations on the zero-open conditional, then 20,795.5 ns and 413 allocations at 128 opens. It still issues a domain context on each capable invocation. Provider batching avoids independent reservation, expiry and fault bookkeeping. Its cost cannot establish a speedup at B/C guarantees.

## Physical effects and the rest of the pipeline

- In the **100,000 protected failures** test, all candidates produced 100,000 NONE values in both versions. Private work peaked at one physical handle, completed 100,000 opens and closes, refused zero and left zero active at return. Publishing first peaked at 32, left 32 active, refused 99,968 starts and retired 32 at close. For B/C each live handle represents a separate obligation. For A the provider tracks those handles behind one root. These are maxima in the stated fixture. A caller with many open results can multiply them.
- **Cleanup latency** was measured around raw Close only, after inspecting 128 values, with ten warmups and 1,000 observations per point. These are clock-limited in-memory releases. Raw ns sequences are in [A](evidence/final/A.txt), [B](evidence/final/B.txt) and [C](evidence/final/C.txt). A's p50 at 0/1/16/128 was 41/42/125/708 ns. B's was 42/83/542/4,000 and C's 41/83/541/4,000. At 128 the p95 was 750 / 9,833 / 9,666 ns and p99 was 875 / 21,333 / 20,958 ns. These tails include host variation. Physical SQL and browser latency was not inferred from them.
- **Other managed rows** put B/C near 71 µs for 128 private successes and 75 µs for protected private failures. Paired differences in overlapping results, nested aliases and eager public delivery were small. A first acquisition in raw conversion cost 807.8 / 789.3 ns including execution and disposal, with B/C at 22/21 allocations. Real session encoding of one open cost 2,313.5 / 2,279.5 ns including Collect and Close. The opaque wrapper and discarded 8 MiB cases had identical allocation counts across A/B/C. [Heap retention](heap.md) measures the separate question of what stays reachable.
- **Research targets.** Allocation count for ordinary callbacks, eliminating cleanup classification on moves and avoiding unconditional discovery are attained on the measured paths. Full legacy behavior is not. Costs proportional only to actual managed work are approached by C's conditional branch, missed by eager B and limited by fixed per-result and guard costs. Private settlement is prompt for cooperating providers. Completed payloads clear in the heap probes. Expired scope parents and exact pending errors prevent a general bounded-retention claim.
