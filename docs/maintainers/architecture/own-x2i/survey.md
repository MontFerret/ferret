# Baseline observations

[Raw samples](evidence/survey/samples.txt) · [Paired summary](evidence/survey/summary.tsv) · [Audits](evidence/survey/build.txt) · [Memory](evidence/survey/memory.txt) · [Workloads](workloads.md)

The short survey covered 864 row observations across 64 processes. G and its duplicate each ran 18 application rows, NG ran the 15 acquisition-free rows, and B0 ran three. Neither reserved input was timed. AC power, 1-minute load averages 2.27–2.56. The same executable duplicate controls for within-schedule drift only.

## Where the cost matters

G relative to NG at each shape, with 10,000 useful items. Time differences and percentages are paired medians. Counts include a final Next per traversal returning EOF.

| Groups | Next | G µs | NG µs | Paired Δ µs | Δ % | Duplicate Δ % vs NG | Δ B | Δ allocations |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 10,001 | 97.16 | 97.12 | −0.166 | −0.16 | +0.12 | 48 | 1 |
| 10 | 10,010 | 85.07 | 84.95 | +0.008 | +0.01 | +0.99 | 480 | 10 |
| 100 | 10,100 | 50.46 | 48.59 | +1.907 | +3.95 | +4.01 | 4,800 | 100 |
| 1,000 | 11,000 | 161.21 | 138.09 | +23.148 | +16.74 | +17.07 | 48,005.5 | 1,000 |
| 10,000 stress | 20,000 | 1,276.37 | 1,055.44 | +220.355 | +20.87 | +20.84 | 480,036.5 | 10,000 |

**Decision row.** The 1,000-group reused scan has a repeatable signal in a complete query. Both G invocations were slower than NG in 16/16 pairs. G's paired interquartile interval was +15.02% to +17.19%, while duplicate versus G was −0.44% to +1.18%. The gap at that shape is about 23 ns per observed helper entry. The allocation delta follows the 48 B class at one object per boundary. These are net differences, without a causal partition between allocation, control flow and layout.

**Fixed work.** Successful session executions on G had two 48 B roots (execution and conversion), zero root locks on acquisition-free paths and three result locks. The raw row used one root and two result locks, including its timed Root read. G's fixed result took 1.139 µs, 1,408 B and 23 allocations. NG retains that work and differed by 1 ns paired. Relative to B0, G used 56 B and two allocations less but took 40 ns more (+3.66%). On native1000 G was 15.18% faster than B0. On scan1000 G took 4.08% longer and allocated 47,595.5 B more. B0 changed the whole implementation. No comparison identifies the cost of a root alone.

**Per boundary and per item.** With borrowed cursor reuse G still paid +17.84% and 1,000 allocations vs NG. The measured source called Length 1,000 times without traversal. Neither it nor native1000 added an allocation vs NG. Both had roughly 2% favorable timing drift on a bypass path. The scanning delta remained +16.19% in a fresh session and +15.43% through the raw VM. At one group most allocations are shared across arms. In particular, the cursor returns the index as a runtime value and the length of each within-group index sequence varies. All arms perform the same host work at a given shape. Comparing raw times across group counts would conflate traversal, boxing, loop work and ownership.

**Different consumers.** REVERSE at 1,000 groups cost +4.63% and 1,000 allocations against NG. Projection at that density had 1,000 embedded entries on G, a 96 B carrier on both, no allocation delta and −0.28% paired time. Both materialized 10,000 values. The cost of encoding and returned data can dominate the boundary signal.

**Active duty.** The 1,000-group lazy scan took 687.01 µs, 270,647 B and 7,780 allocations. Its audit counted 1,000 nodes on one account, 3,000 lookups, 5,003 root locks, 1,000 starts and releases, peak one duty. The refusal case made 257 requests, started 256 factories and released 256. The cleanup case observed one failed release with zero duties left. There is no equivalent NG arm. A direct comparison to the ordinary cursor would mix different provider work with ownership.

## Allocation and retention

| Warm fixture | Allocated over 64 queries, B | Max sampled HeapAlloc, B | After-GC change, B | Held output above warm live heap, B |
|---|---:|---:|---:|---:|
| scan1000 | 6,660,904 | 6,589,256 | 64 | 368 |
| borrow1000 | 4,612,560 | 5,443,832 | 0 | 368 |
| reverse1000 | 27,996,368 | 7,850,048 | 96 | 65,840 |
| project1000 | 70,927,632 | 10,260,304 | 0 | 65,840 |
| fixed | 90,520 | 3,452,184 | 0 | 368 |
| native1000 | 1,539,992 | 5,256,736 | 0 | 368 |
| lazy1000 | 17,321,920 | 7,493,344 | 96 | 368 |

Each warmed, untouched interval recorded zero allocated bytes and zero live heap change. Sampled HeapAlloc is process-wide and includes uncollected objects. The independent post-GC output snapshots returned to their warm level after disposal. The bounded run supports investigating cumulative allocation. It cannot establish long-term retention behavior or rule out transient peaks.
