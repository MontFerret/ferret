# One matched campaign

**The fixed raw call triggered the G/P warning in both invocations.** The complete fixed session stayed below it. The largest recurring allocation increase was the dense host scan, even though its net time against P was uncertain. Count each row separately.

[Protocol](evidence/cost/protocol.md) · [Freeze](evidence/cost/freeze.txt) · [Host](evidence/cost/host.txt) · [Build](evidence/cost/build.log) · [Untimed checks](evidence/cost/audit.log) · [Coverage blocks](evidence/cost/coverage.txt.gz) · [Raw](evidence/cost/raw.txt) · [Exits](evidence/cost/status.log)

The [public harness](testdata/cost/bench_test.go) follows [X2i's workloads](https://github.com/MontFerret/ferret/blob/ae9e710fedf25bc2de03c24b7aed71760312bb61/docs/maintainers/architecture/own-x2i/workloads.md). P is the pinned production commit. G is the historical generated tree. D below is a second invocation of **the identical G executable**. NG disables automatic scopes and keeps the root and carrier work. Only acquisition-free inputs were compared. Shared setup, warm-up and final shared teardown were untimed. Each query included disposal.

On this Apple M2 Max, Darwin arm64, Go 1.27.4, GOMAXPROCS 2, GOGC 100, battery at preflight, the one serial run took 52.6 seconds. Six rows × four processes × 16 rounds = 384 observations. No exclusions, retries or adjustment for host drift. Each four-round schedule balances process positions. Target 100 ms per row with fixed within-process order. No concurrent build or review. Untimed binary coverage counted one Run and one raw result Close per query on each tree. Fixed raw read 18 after adding one to 17. Sessions also did one conversion and collected JSON 18 or [10000]. G and NG had one execution root plus a conversion root only for sessions. P had those Run and conversion calls but no G lifetime roots. BeginResult calls Begin, so [the driver](cmd/pairs/main.go) subtracts it when counting execution roots.

## P as reference

Arm columns are median **ns / bytes / allocations per query**. The next columns give paired G/P time quartile, median and upper quartile in percent, paired D/P median and the number of slower rounds for G and D. The final column gives the median paired G minus P difference. Different medians need not subtract to the median difference.

| Row | P | G | G/P % Q1 · median · Q3 | D/P % | Slower G · D | Δ ns / B / allocations |
|---|---|---|---|---:|---|---|
| Fixed raw | 125.9 / 64 / 1 | 170.95 / 96 / 2 | 33.71 · **35.90** · 36.67 | 34.20 | 16 · 16 | +45.15 / +32 / +1 |
| Fixed session | 1,120 / 1,464 / 25 | 1,144 / 1,408 / 23 | 0.58 · 2.09 · 2.96 | 1.84 | 12 · 12 | +23.5 / −56 / −2 |
| Native 1,000 | 92,116.5 / 24,483 / 1,785 | 75,076 / 24,058 / 1,779 | −19.07 · −18.57 · −17.99 | −18.85 | 0 · 0 | −17,111 / −425 / −6 |
| Scan 1 | 97,421 / 80,543 / 9,788 | 96,414.5 / 80,166 / 9,783 | −1.80 · −1.14 · −0.11 | −1.84 | 3 · 2 | −1,108.5 / −376.5 / −5 |
| Scan 100 | 50,898.5 / 7,329 / 241 | 49,857.5 / 11,705 / 335 | −2.68 · −2.01 · −1.35 | −1.97 | 1 · 1 | −1,028 / +4,376 / +94 |
| Scan 1,000 | 157,724.5 / 56,485 / 2,785 | 159,051.5 / 104,065 / 3,779 | −1.24 · 0.45 · 1.00 | 0.08 | 10 · 8 | +706 / +47,580 / +994 |

The warning needs ≥5% median and ≥12 slower pairs **in each invocation**. It is research triage. G/P includes unrelated implementation differences. No subtraction isolates the latency of a particular root, lock or codec. The two fixed paths already move in opposite directions on allocation counts. Bytes are cumulative allocation, with no measurement of retained memory here.

## NG as diagnostic control

| Row | Paired G/NG % Q1 · median · Q3 | Slower G | D/NG median % | Δ ns / B / allocations G−NG | D/G % Q1 · median · Q3 |
|---|---|---:|---:|---|---|
| Fixed raw | −0.56 · 0.09 · 2.25 | 9 | −0.41 | +0.15 / 0 / 0 | −1.69 · −1.10 · −0.29 |
| Fixed session | −0.50 · −0.09 · 0.39 | 6 | 0.17 | −1 / 0 / 0 | −1.15 · 0.13 · 0.64 |
| Native 1,000 | −1.80 · −0.78 · 0.05 | 4 | −1.43 | −584 / 0 / 0 | −1.90 · −0.43 · 1.33 |
| Scan 1 | −0.78 · 0.03 · 0.98 | 8 | −0.61 | +32.5 / +48 / +1 | −1.65 · −0.69 · 1.09 |
| Scan 100 | 3.92 · 4.51 · 5.91 | 16 | 4.25 | +2,144.5 / +4,801 / +100 | −1.17 · −0.31 · 0.41 |
| Scan 1,000 | 16.05 · 17.48 · 18.42 | 16 | 17.01 | +23,266 / +48,004 / +1,000 | −0.88 · −0.15 · 0.87 |

[Absolute quartiles](evidence/cost/absolute.tsv) and [all paired quartiles and directions](evidence/cost/paired.tsv) include D and NG, ties and all three units. [Summary](evidence/cost/summary.tsv) uses unrounded inputs. The tiny dense G/P timing difference sits inside duplicate variation. Its G/NG increase, about 23 ns per helper, is much larger. At one group the timing sign against NG is uncertain. Iteration count, one EOF per group and 10,000 reads matched. Native COUNT used length without a host Iterate. G alone entered one helper per host group. The allocation difference tracks one object of about 48 bytes per entry on this build. Other whole-tree differences partly offset it against P. Go integer boxing also differs across input shapes, so compare within a row.

## What to ask

Do **not** grant a general exception to requirement 42. The measured evidence supports asking whether a limited exception for the two sparse, reused host COUNT shapes is worth considering. On this toolchain and host only, a proposed ceiling against NG would be one allocation and at most 49 B per helper on average, at most 100 entries per measured query, with paired medians under +5% for both invocations against NG and P. This is a suggested bound with rounding room, **not approved**. It covers no native, raw, scalar, per-item, retained or hidden background costs. Enforce with the same audited BenchmarkJ and allocation checks at scan1 and scan100 plus fixed, native and dense controls. Revisit on a toolchain or architecture change, more frequent traversal, new retention, or any gate failure. Reject extrapolation to high-rate raw embeddings, many tiny groups, GC-sensitive tenants and tight memory budgets. No fixed raw exception is recommended.

The [X2i survey](https://github.com/MontFerret/ferret/blob/ae9e710fedf25bc2de03c24b7aed71760312bb61/docs/maintainers/architecture/own-x2i/survey.md) found +16.74% and 1,000 allocations at scan1000 against NG. Its B0 comparison of +3.66% on fixed session is historical only. [X2i confirmation](https://github.com/MontFerret/ferret/blob/ae9e710fedf25bc2de03c24b7aed71760312bb61/docs/maintainers/architecture/own-x2i/results.md) removed 999 allocations on lazy1000 and 255 on heldProjects with C. The protected p75 gate was split on heldShort and native1000. **INCONCLUSIVE** stands. C targets active nodes, while this campaign had no active provider duties. Revisit only with a demonstrated active-workload need and a separate mandate to resolve those disagreements. No C execution, H reconsideration or optimization search.
