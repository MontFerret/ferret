# PERF.1 · Benchmark incidents on main

**26 December 2026** · [Pinned main](https://github.com/MontFerret/ferret/commit/57927983c2074eeb133f5be4cee1cac598c99af2) · [22 findings](findings.csv) · [Evidence and replay](replay.md)

**Ten findings persist against their original hosted baseline. Twelve remain
inconclusive.** All 22 historical reports reproduce from archived pairs. No
finding has positive hosted recovery evidence or an incompatible workload.

**First follow-up** — review the one extra allocation per run of these
host-calling queries. The direct call context introduced in [#1148](https://github.com/MontFerret/ferret/pull/1148)
accounts for it in local profiles. The [ownership qualification](../../architecture/resource-ownership-qualification.md#paired-performance)
already records this cost for a value-bearing parent. Decide whether the
16 bytes are acceptable before considering an optimization. A retained
context must keep its own parent, cancellation and hook behavior. A mutable
pool could expose another run's parent. Keep the current baselines and holds in place.

## Issue decisions

TRIM rose from 40 to 56 B/op and from 2 to 3 allocs/op. COUNT_DISTINCT rose
from 4 to 5 allocs/op. All nine benchmarks still show those changes on the
EPYC 9V74 against the **accepted** baseline. Only ten of the fifteen findings
use that baseline. For the other five, the original **previous** baseline shows
the same increases in five-sample screening and local pairs. Four hosted
comparisons against `01b3ee1a` are still needed.

| Issue | Benchmark | Hosted decision against the reported reference |
| --- | --- | --- |
| #1237 | TRIM chars Full | Both persist |
| #1238 | TRIM chars None | Allocations persist, bytes inconclusive |
| #1239 | COUNT_DISTINCT None | Allocations persist |
| #1240 | COUNT_DISTINCT Basic | Allocations inconclusive |
| #1243 | TRIM default Full | Both inconclusive |
| #1245 | TRIM chars Basic | Both persist |
| #1248 | TRIM default Basic | Both persist |
| #1249 | TRIM default None | Allocations persist, bytes inconclusive |
| #1250 | COUNT_DISTINCT Full | Allocations persist |

**All seven latency decisions remain inconclusive.** The main screen uses
the original `7ddea064` screen as the reference. The historical column uses
fresh confirmation pairs. The two columns have different samples.

| Issue | Benchmark | Historical paired change | Main screen | Follow-up |
| --- | --- | ---: | ---: | --- |
| #1236 | UDF transitive capture Basic | +38.93% | +10.77% | Recheck against original baseline |
| #1241 | UDF transitive capture Full | +32.14% | +7.20% | Recovery queued |
| #1242 | Global COLLECT aggregate Full | +32.71% | −5.41% | Recovery queued |
| #1244 | WAITFOR VALUE present Full | +25.56% | +0.57% | Recovery queued |
| #1246 | Global COLLECT aggregate None | +38.95% | −5.22% | Recovery queued |
| #1247 | MATCH constant None | +28.04% | +0.87% | Recovery queued |
| #1251 | Global COLLECT aggregate Basic | +40.69% | −4.10% | Recovery queued |

The six queued checks need a compatible scheduled runner. #1236 still
crosses the 10% warning threshold (118,181 → 130,907 ns/op), even though
it improved against the immediately preceding measurement. It has no queued
recovery check. A smaller increase alone cannot establish recovery.

## Attribution

**Allocations.** In the [benchmark loop](../../../../test/spec/bench_runner.go#L59-L84),
the seeded Go context carries a value. On the first host call of each run
the [VM](../../../../pkg/vm/vm.go#L529-L536) wraps it. The
[default return](../../../../pkg/runtime/call_context.go#L54-L60) boxes
`directCallContext{parent}` into the interface. Allocation profiles across
both TRIM forms and COUNT_DISTINCT at None, Basic and Full place the additional
16 bytes here. The site appears at `93541bfb` and remains in `a9fe980b` and
pinned main. It is absent in the parent `b4c281cd` and `01b3ee1a`.
Fresh pairs across that single commit add one allocation and 16 bytes
in both Basic probes. These profiles identify a local cause. The hosted
measurements establish the change in counts without a hosted stack trace.

**Latency.** Each of the 112 archived latency pairs was slower on the candidate.
The increases are visible in both orders. The only intervening [production change](https://github.com/MontFerret/ferret/commit/6c656a22056df37da4103596ba31510b4801c0f6)
checks JSON floats. These queries run the VM and close the reusable result.
[Close](../../../../pkg/vm/result.go#L133-L146) clears the root and drains
closers. A disposable panic probe in the changed float case never fired for
the seven benchmarks. Separate untimed runs verified the complete results,
including the aggregate and all 500 UDF values.

On the Mac the same-binary controls moved +0.89% (#1251) and −0.21% (#1244).
The historical builds moved −1.54% and +5.09% respectively. For #1244 the
encoder-only overlay on the original checkout moved +0.33% (p = 0.105).
The historical candidate and overlay both shifted the linked addresses
of `VM.Run`, `runCore` and `Result.Close` by 240 bytes from the baseline.
This shows a layout difference, but the effect of layout on hosted time
remains unknown. The cause is unresolved. There is no evidence to justify
changing the JSON checks.

## Evidence limits

[Hosted pairs](hosted.csv) and [Mac diagnostics](diagnostics.csv) are
separate. All seven local latency comparisons against main met the recovery
margin (−3.31% to +4.29%, adjusted p ≤ 0.01064). The Mac was under
background load, and those observations cannot establish hosted recovery.
The decision column in [findings.csv](findings.csv) requires paired evidence
on the original cohort and reference. The [replay notes](replay.md) explain
the tests, order splits, source artifacts, and checksums.
