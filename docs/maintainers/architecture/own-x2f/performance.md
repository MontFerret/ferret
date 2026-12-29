# Cost of corrected consumer scopes

[Initial arm medians, quartiles and paired comparisons](evidence/summary.tsv) · [raw campaign](evidence/samples.txt) · [preflight and executable SHA-256](evidence/build.txt) · [workloads](bench/README.md) · [counter and size observations](evidence/probe.txt).

Use the [post-review rows](#post-review-measurements) for acquired cursors, destinations and sessions. All remaining rows use the original campaign. The two source freezes are independently reproducible.

One shared Linux VM, Xeon Platinum 8573C, Go 1.27.5, CPU affinity 1,2 and GOMAXPROCS=2. Each of 16 rounds rotates or reverses fresh processes for X, F-S3, N, B0 and the X duplicate. Each row used a 60 ms target to bound shared-host time. This is shorter than the planning estimate of 150 ms. All 80 processes and 1,376 observations were retained. No failed timing attempt. Medians below pair observations **within** each round before aggregation. The biggest absolute X/duplicate median was 4.25%, with much wider individual quartiles. That observation describes these samples only.

## What an automatic boundary costs

N changes one constant. It bypasses the automatic context around the measured ForEach, REVERSE and VM host traversal sites. Nil-safe finish and completion paths, guards, wrapper layout, custody, result and engine are retained. N links only acquisition-free benchmark cases. Its lack of private cleanup makes it unqualified for any resource claim.

| Operation | X ns/op | N ns/op | Paired Δ ns | Δ % (Q1, Q3) | Δ bytes / allocations |
|---|---:|---:|---:|---:|---:|
| COUNT scan 8 | 180.25 | 103.80 | +78.75 | +77.18 (66.43, 95.69) | +64 / +1 |
| Ordinary borrowed 8 | 166.10 | 93.21 | +71.75 | +77.28 (69.71, 85.15) | +64 / +1 |
| Host REVERSE 2 | 204.30 | 129.70 | +69.70 | +54.37 (38.28, 63.31) | +64 / +1 |
| Measured COUNT 8 | 8.04 | 8.09 | −0.06 | −0.71 (−6.14, 3.37) | 0 / 0 |
| Native REVERSE 2 | 110.25 | 108.80 | +1.60 | +1.49 (−5.22, 7.42) | 0 / 0 |
| VM nested 17 | 16,085 | 16,057.5 | +74 | +0.50 (−4.82, 15.74) | 0 / 0 |

The three large helper premiums recur on each invocation even with a reused root. Each has one lookup, one new boundary, one empty-end CAS and no ledger lock. The 56-byte context occupies a 64-byte heap size class. Length and native reversal have none of that work. The ordinary borrowed cursor is reusable and distinct from the alias regression cases.

Both X and N allocate a 112-byte host traversal carrier including the 48-byte iterator, a pointer and an embedded 56-byte boundary. F-S3 embeds a 48-byte boundary in a 96-byte wrapper. The generated guard entry in X is 40 bytes with reusable slice storage. X has 16 more bytes per host wrapper than F, so 16 host traversals plus the fixed −16 bytes explain the net +240 bytes on nested17. The CPU difference between X and N there remains inconclusive, including the [longer repeat](evidence/focus/nested17-N.tsv) at +1.19%. The embedded bytes do not disappear with the N switch.

## Original campaign against F-S3

| Row | Paired Δ ns | Δ % | Δ bytes / allocations |
|---|---:|---:|---:|
| Constant VM | +32.00 | +10.70 | −16 / 0 |
| One native / 128 natives | +22.20 / +913 | +5.65 / +6.43 | −16 / 0 each |
| One getter / 128 getters | +23.80 / +454.50 | +6.03 / +2.58 | −16 / 0 each |
| Short native loop | +69 | +5.31 | −16 / 0 |
| Nested 17 | +604.50 | +3.97 | +240 / 0 |
| Scan / borrowed / length | +7.10 / +14.35 / +0.69 | +3.92 / +9.93 / +9.51 | +16 / 0, +16 / 0, 0 / 0 |
| Host / native REVERSE | +6.65 / +0.45 | +3.43 / +0.42 | +16 / 0, 0 / 0 |
| Eager first / lazy first | −15.40 / −19.40 | −2.82 / −3.51 | −16 / 0 each |
| Potentially lazy, unopened | +1.55 | +1.30 | +16 / 0 |
| Lazy 8 / 128 | +1.00 / +40.50 | +0.17 / +2.64 | −16 / 0 each |
| Destination success / failure | −1.50 / −25.50 | −0.12 / −2.13 | −64 / −1 each |
| Reused / fresh session | −142.50 / +131.50 | −5.01 / +3.42 | −88 / −3 each |

These are the aggregate observed changes from F-S3. They include the corrected guards, bookkeeping, output integration and adapter differences. There is no control isolating any individual repair. The historical comparison has known correctness failures. Its lazy producer uses saved authority alone and its bulk promotion needs an early scratch release on the final successful append. Both destinations actually perform two opens, two reads, two mutations, a peak of two and two releases. Errors and rollback remain timed.

The audit sees one private node and one claim for an opened cursor. Lazy first, eight and 128 use the same three lookups and five lock acquisitions. All have six allocations per operation in the timing runs. X medians of 609.35 and 1,604.50 ns over eight and 128 rows imply about 8.29 ns per additional row for the whole fixture. That difference includes the ordinary scan loop and value production. The standalone account persists across cursor iterations. Audit with two iterations shows its first allocation separately.

## Fixed cost and investigations

* **Execution.** X constant costs 335.65 ns, 112 B and two allocations. B0 costs 197.65 ns, 64 B and one. The within-round net is +134.65 ns (+67.21%). F costs 293.55 ns, 128 B and two allocations. [Repeated constant](evidence/focus/constant-F.tsv) confirms +8.76% versus F in the median, slower in 15/16. [X profile](evidence/profile/X-constant.txt) locates work in Stop, Detach and mutex operations. [F profile](evidence/profile/F-constant.txt) shows its atomic seal. Each allocates a root and a result. The audit counts two root locks and two result locks including **one diagnostic Root read**, absent in timed VM runs. X has one result Close lock on that timed path. Fixed synchronization merits review. The profiles cannot price a specific lock.
* **Dispatch.** The same fixed counters occur at 1 and 128 calls with zero authority lookups, boundaries, accounts, private nodes or claims. Ordinary result lists, dispatch and getter boxing still cost allocations in all arms. [Repeated fixed128](evidence/focus/fixed128-F.tsv) fell to +3.63% with duplicate −1.76%. [Profiles](evidence/profile/X-fixed128.txt) show VM dispatch and value production. The residual CPU change is unresolved. X versus B0 is +40.16% at one native and +33.75% at one getter, but −13.44% and −14.60% at 128. These are whole runs including legacy tracking effects. The short native loop's interval crosses zero against F.
* **Host helpers.** [Borrowed repeat](evidence/focus/borrow8-F.tsv) gives +5.86% (+7.7 ns) versus F. Both pay for a context, with different allocation sizes. [Length repeat](evidence/focus/measured8-F.tsv) gives +10.40% (+0.749 ns) even though no scope executes. [Source hashes and calls](evidence/length.txt) show identical Count and fixture sources, with different compiled fallback calls and an indirect Length dispatch. There is no measured evidence assigning that sub-nanosecond difference to scopes. Treat the observed binary difference as unresolved.
* **Engine.** Reuse and fresh sessions include JSON collection. X versus B0 is +3.78% and +8.36% with two fewer allocations. A +6.27% fresh-session result against N reversed to −0.99% in the [repeat](evidence/focus/fresh-N.tsv). No private operation is exercised by this constant query. Session CPU attribution is inconclusive.

All confirmed ≥5% slowdowns require maintainer review. Neither the clear host premium nor the fixed penalty is waived by the longer B0 throughput wins. Six 100 ms follow-ups used the same binaries with a duplicate X in 16 paired rounds each. Separate CPU and allocation profiles include harness setup and sampling effects. Their clocks are excluded from comparisons. The original timings remain intact.

## Post-review measurements

[Corrections](review.md) moved the custody flag into existing root padding and guarded active destination completion against a terminal. The account is now 88 bytes before allocator rounding, down from 96. Boundary, carrier and result sizes are unchanged. We [rebuilt and preflighted](evidence/review/build.txt) all arms. These rows replace the corresponding original observations for the final decision. They include all nonempty ledger cases and both engine routes that enter conversion. Empty host REVERSE returns before the new liveness check. Unopened cursors, scans and VM-only fixtures never create an account or enter conversion. Their executed logic and sizes were unchanged. We retained their original measurements.

Each row below is a separate 16-round X, comparator and duplicate run with a 60 ms target. The 576 process observations are in the [review directory](evidence/review/) as matching TXT and TSV files. There were no failed timing attempts. The last column shows paired X/duplicate median percent. All other deltas compare X with the indicated reference. Reference F is F-S3.

| Row | Ref | X ns | Ref ns | Δ ns | Δ % (Q1, Q3) | Δ B / allocs | Dup % |
|---|---|---:|---:|---:|---:|---:|---:|
| [Cursor/eagerFirst](evidence/review/eagerFirst-F.tsv) | F | 440.6 | 486.55 | -20.65 | -4.55 (-11.76, 0.87) | -16 / 0 | 2.83 |
| [Cursor/lazyFirst](evidence/review/lazyFirst-F.tsv) | F | 446.2 | 445.75 | 5.15 | 1.17 (-6.87, 7.02) | -16 / 0 | -1.85 |
| [Cursor/lazy8](evidence/review/lazy8-F.tsv) | F | 507.1 | 497.45 | 12.15 | 2.48 (-4.17, 6.96) | -16 / 0 | 3.20 |
| [Cursor/lazy128](evidence/review/lazy128-F.tsv) | F | 1466.5 | 1448 | -3 | -0.22 (-8.49, 7.59) | -16 / 0 | -3.98 |
| [Destination/success](evidence/review/success-F.tsv) | F | 957.15 | 1010 | -54.75 | -5.37 (-12.51, 2.86) | -64 / -1 | -2.06 |
| [Destination/failure](evidence/review/failure-F.tsv) | F | 1046.25 | 1132.5 | 25.9 | 2.79 (-14.88, 15.98) | -64 / -1 | 9.64 |
| [Engine/reuse](evidence/review/reuse-F.tsv) | F | 2875.5 | 2842.5 | -26 | -0.93 (-4.67, 5.58) | -88 / -3 | -3.64 |
| [Engine/fresh](evidence/review/fresh-F.tsv) | F | 3730.5 | 3812.5 | -78.5 | -2.04 (-4.04, -0.67) | -88 / -3 | -0.90 |
| [Engine/reuse](evidence/review/reuse-N.tsv) | N | 2704.5 | 2685 | 33 | 1.25 (-1.40, 2.55) | 0 / 0 | -1.03 |
| [Engine/fresh](evidence/review/fresh-N.tsv) | N | 3772.5 | 3750.5 | 7 | 0.17 (-2.77, 4.58) | 0 / 0 | -2.93 |
| [Engine/reuse](evidence/review/reuse-B0.tsv) | B0 | 2796 | 2733 | 65.5 | 2.41 (-0.91, 6.41) | -24 / -2 | -1.29 |
| [Engine/fresh](evidence/review/fresh-B0.tsv) | B0 | 3855.5 | 3775.5 | 136 | 3.62 (-0.13, 13.90) | -24 / -2 | 0.78 |

Acquired cursors use 209 B and six allocations per operation. The final lazy fixture adds about 8.00 ns per additional row from eight to 128, with constant ownership counts. Destination cases use 506 B and 13 allocations. Reused and fresh sessions use 1,440 B / 23 and 1,904 B / 31. Memory differences against all controls reproduced. For destination failure the duplicate median reached +9.64%, larger than the +2.79% historical comparison. The timing quartiles span zero for both destination comparisons and all acquired cursor comparisons. CPU estimates for these paths remain inconclusive. The initial +8.36% fresh-session result against B0 fell to +3.62%. Whole-run comparisons across the two separate builds cannot price an individual fix.
