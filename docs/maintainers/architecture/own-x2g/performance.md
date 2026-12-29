# Cost of the two stages

[Arm medians, quartiles and paired comparisons](evidence/summary.tsv) · [further pairs from the same samples](evidence/replicates.tsv) · [raw campaign](evidence/samples.txt) · [preflight and executable SHA-256](evidence/build.txt) · [follow-up](evidence/followup/borrow8.tsv) · [ownership counters and sizes for X](evidence/probe-X.txt) and [G](evidence/probe-G.txt) · [workloads](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/bench/README.md)

## How to read these numbers

One Apple M2 Max laptop on AC power, macOS, Go 1.27.4, `GOMAXPROCS=2`. No CPU affinity exists on this system. The one-minute load average, recorded at the start of each round, ranged from 2.36 to 3.39. The five-minute average fell from 4.6 to 3.5 during the campaign, so the host had been busier shortly before. Every arm was built from frozen sources and measured here in one campaign: X, R (X plus Stage A), G (R plus Stage B), a second run of G's executable, the scopes-disabled controls NX and NG, and B0.

**Nothing here is comparable with X2f's published nanoseconds.** That run used a shared Linux Xeon and Go 1.27.5. This host runs the same rows in roughly 40% of the time. No number from that host is used below.

Each of 16 rounds started every arm as a fresh process, in a rotated and alternately reversed order, with a 150 ms target per row. All 112 processes and 1,840 observations are retained. No timing attempt failed. Every cell is the median of the **within-round** differences, then its percentage with first and third quartile, then how many of 16 rounds the candidate was slower.

Two kinds of noise limit what a difference can mean.

* **Run to run.** G's executable was run twice per round. The largest G-against-G median was 5.38%, on the 45 ns unopened-cursor row. The next largest were 1.78% and 1.54%. No such row has both quartiles on one side of zero. The two runs were adjacent in 14 of 16 rounds, so this control sees the least drift.
* **Build to build.** Two executables can differ by a few percent on a short row with no relevant source difference. With scopes off, where no scope is opened and neither stage changes the work done, COUNT scan 8 is 3.5% faster in G's control than in X's, in 13 of 16 rounds. A 3% difference on 128 getters between X and its own control has no ownership work behind it. Executable hashes include the build path, and code placement differs between builds.

A difference of one or two percent is therefore not a result, and a difference of three percent on a short row needs a second estimate. Where the campaign holds one, it is given.

The campaign ran on an earlier freeze than the final one. The two differ only in test files outside the benchmark package. The final trees, rebuilt at the campaign's path, produce [executables with the same SHA-256](evidence/rebuild.txt) as those timed.

[Preliminary screens](evidence/screen), run before the review fixes on different executables, chose the direction. They are not results.

## Resource-free execution

| Row | X ns | R ns | G ns | Stage A: R − X | Stage B: G − R | Both: G − X | G − X bytes / allocs |
|---|---:|---:|---:|---|---|---|---:|
| Constant VM | 145.60 | 135.30 | 127.85 | −11.00 (−7.43%; −10.10, −5.87) 1/16 | −7.30 (−5.30%; −6.93, −1.05) 2/16 | **−17.95 (−12.39%; −12.82, −10.59) 0/16** | −16 / 0 |
| One native call | 179.30 | 167.25 | 164.65 | −12.45 (−6.74%; −11.37, −4.31) 2/16 | −1.85 (−1.14%; −5.74, +3.02) 7/16 | −16.20 (−9.17%; −11.54, −7.75) 2/16 | −16 / 0 |
| One getter | 185.35 | 171.30 | 166.15 | −13.10 (−7.23%; −11.67, −2.27) 1/16 | −6.60 (−3.80%; −5.76, −1.74) 2/16 | −16.60 (−9.11%; −14.18, −7.20) 0/16 | −16 / 0 |
| Short native loop | 568.20 | 552.45 | 557.95 | −19.05 (−3.27%; −5.19, +2.15) 5/16 | −5.35 (−0.98%; −2.57, +5.22) 7/16 | −12.75 (−2.29%; −6.16, +1.37) 4/16 | −16 / 0 |
| 128 native calls | 7,073 | 7,090 | 6,894 | −37.50 (−0.53%; −3.09, +1.21) 8/16 | −228 (−3.23%; −3.73, +1.50) 6/16 | −187.50 (−2.62%; −3.89, −1.11) 3/16 | −16 / 0 |
| 128 getters | 8,566 | 8,421 | 8,369 | −22.00 (−0.22%; −7.04, +6.13) 8/16 | +13.50 (+0.16%; −5.00, +2.85) 9/16 | −107.50 (−1.29%; −7.07, +3.13) 6/16 | −16 / 0 |
| Nested 17 | 6,850 | 6,826 | 6,814 | −47.00 (−0.69%; −3.82, +3.91) 7/16 | −29.50 (−0.44%; −4.09, +1.36) 7/16 | −25.50 (−0.38%; −3.59, +1.31) 7/16 | −272 / 0 |
| Engine JSON, reused session | 1,078 | 1,050 | 1,045 | −17.00 (−1.59%; −4.79, −0.38) 3/16 | −8.00 (−0.77%; −2.22, +0.82) 6/16 | −34.50 (−3.22%; −5.67, −0.88) 2/16 | −32 / 0 |
| Engine JSON, fresh session | 1,418 | 1,390 | 1,396 | −12.00 (−0.86%; −5.57, +0.56) 4/16 | +3.00 (+0.22%; −1.19, +2.62) 9/16 | −6.00 (−0.43%; −2.73, +1.11) 6/16 | −32 / 0 |

**Stage A removes a fixed 11 to 13 ns per execution.** It shows on the three shortest rows at −6.7% to −7.4% and is the same absolute amount on each, as a fixed cost should be. A second estimate agrees: R against X's scopes-off control, which never opens a scope on these rows, is −12.55, −13.10 and −10.55 ns. The reused session shows −17.00 ns (−1.59%, quartiles below zero). The other longer rows do not resolve it. Allocation is unchanged by Stage A: 112 bytes and two objects for constant execution.

**What was removed.** A resource-free execution on X takes the root lock twice and the result lock twice. On G it takes the root lock zero times: one compare-and-swap seals the root, one ends it, and the result lock is still taken twice. One call, 128 native calls and 128 getters all show the same [counts](evidence/probe-G.txt), so nothing grew with dispatch. The locked path also carried a call into the drain and a deferred unlock, and X's `Stop` [could not be inlined](evidence/escape.txt). The saving is the whole of that path, not the two locks alone.

**Stage B adds 3 to 7 ns on the three shortest rows.** G − R is −7.30, −1.85 and −6.60 ns. The duplicate run of G against R gives −5.05, −3.75 and −2.65. G's scopes-off control against R, a second build of the same source on rows that open no scope, gives −2.75, −2.75 and −4.85. The total over both stages is stable across estimates: −17.95 for G − X, −16.40 for the duplicate and −17.45 between the two controls. The only source difference that executes on this path is the root's size, 56 bytes in the 64-byte class against 48. The cause is not isolated from code placement.

**Session rows.** The reused session is 34.5 ns faster in G (−3.22%, quartiles below zero, slower in 2 of 16). The duplicate gives −27.0 with quartiles on both sides of zero. The fresh session shows no resolvable change.

**Layout accounting.** Nested 17 loses 272 bytes: 16 host traversal carriers and one root, 16 bytes each.

## Empty host boundaries

The scope premium is each candidate against itself with automatic scopes disabled. That control bypasses only the automatic context around the measured helper and VM traversal sites. It links acquisition-free fixtures only and is not a qualified candidate.

| Row | X scopes on − off | bytes / allocs | G scopes on − off | bytes / allocs | G − X directly |
|---|---|---:|---|---:|---|
| COUNT scan 8 | +17.15 (+31.19%; +30.44, +34.54) 16/16 | +64 / +1 | +18.85 (+35.16%; +32.49, +41.83) 16/16 | +48 / +1 | +0.46 (+0.65%; −1.60, +2.82) 10/16 |
| Ordinary borrowed 8 | +17.64 (+38.64%; +36.77, +44.51) 16/16 | +64 / +1 | +19.80 (+43.56%; +40.00, +49.60) 16/16 | +48 / +1 | +1.01 (+1.62%; +0.55, +4.00) 12/16 |
| Host REVERSE 2 | +20.84 (+40.36%; +33.46, +47.21) 16/16 | +64 / +1 | +19.65 (+38.14%; +31.83, +45.15) 16/16 | +48 / +1 | −0.39 (−0.54%; −6.43, +2.09) 7/16 |

**Stage B did not reduce the recurring CPU cost.** Each empty boundary still costs 15 to 21 ns on this host across the campaign, the follow-up and the screens, and one allocation. What changed is the size of that allocation: 64 to 48 bytes, a quarter less. The allocation count is the same. No storage moved anywhere else: nothing was added to the root, the result, the VM or the caller. An acquiring scope still adds the unchanged 48-byte node and, once per root, the 88-byte account.

With scopes on, G against X on these rows is within ±1.6%.

**COUNT scan 8: the premium is nominally higher in G**, +18.85 against +17.15 ns, and +17.57 against +14.96 in the screens' separate builds. The row with a scope did not get slower: G − X is +0.46 ns. The row without one got faster by 1.9 ns in both build sets. Nothing in Stage B runs on that path, so this is the build-to-build effect described above, and it inflates G's premium on this row by one to two nanoseconds. Host REVERSE moves the other way and is unresolved.

**The borrowed row** was slower in 12 of 16 rounds at +1.62%, so it had the [one longer follow-up](evidence/followup/borrow8.tsv): 16 rounds at 600 ms with the same executables. G − X was +0.69 ns (+1.11%; −0.58, +2.10), slower in 11 of 16. The duplicate run of G against X was +0.99 ns (+1.60%; +0.68, +2.53), slower in 14 of 16. So this G executable is reproducibly 0.7 to 1.0 ns slower than this X executable on this row. Two observations argue against attributing that to Stage B. R − X was +0.66 ns in the same run, and Stage A leaves the scope path's code unchanged. And in the screens, built separately from the same Stage B implementation, G − X on this row was −0.47 ns, slower in 7 of 16. The sign follows the build. It is not a reduction, and it is not a confirmed slowdown of the change.

### Where the empty-scope premium is

[A diagnostic](evidence/decompose.txt) times pieces of one scope in isolation, in G's lifetime package. The table gives the median and range of eight runs. These clocks come from a different executable. They do not partition the campaign premium, because the scopes-disabled control still runs the deferred end of an absent scope.

| Piece, in isolation | ns | bytes / allocs |
|---|---:|---:|
| End of an absent scope, which the control also pays | 3.5 (3.4 to 3.5) | 0 / 0 |
| Heap scope: lookup, allocate, hand to an unknown callee, end | 19.6 (19.5 to 19.7) | 48 / 1 |
| The same lookup, initialization and end on storage that does not escape | 11.8 (11.8 to 11.8) | 0 / 0 |
| The context lookup alone | 2.6 (2.6 to 2.7) | 0 / 0 |
| A 48-byte pointer-bearing allocation alone | 9.8 (9.5 to 10.1) | 48 / 1 |
| A 64-byte pointer-bearing allocation alone, X2f's class | 9.8 (9.4 to 11.3) | 64 / 1 |

Three things follow, with the caution that isolation is not the campaign.

* **A 48-byte allocation costs the same as a 64-byte one.** Both go through the same specialized allocator path one class apart. That is the direct reason a smaller scope did not get faster.
* **The allocation is about half the premium, or more.** A heap scope costs about 16 ns over the absent-scope end, which is in the range of the campaign premium. Storage that does not escape costs about 8 ns over it. The campaign's own allocation-free scopes agree roughly: nested 17 embeds 16 scopes in carriers that both arms allocate, and its scopes-on difference is 71 to 125 ns across builds, or 4 to 8 ns per scope, unresolved in the campaign and resolved in the screens. That leaves roughly 7 to 17 ns of a 15 to 21 ns premium tied to the heap object. The share is not isolated.
* **The rest is small and mostly fixed by the contract.** A lookup through the context interface, initialization, and a compare-and-swap at the end.

Removing the allocation would need the scope not to be a heap object of its own. It is handed as a context to an interface method on an arbitrary host type, so [the compiler must place it on the heap](evidence/escape.txt), for X and for G alike. Shared or reused storage is excluded by the task and [changes retention](architecture.md#attempts-and-rejections). No admissible alternative was indicated, so the single permitted replacement was not used.

**One confound was introduced by Stage B and is not isolated.** In X the lookup and the initializer [were inlined](evidence/escape.txt) into their callers. In G the lookup's type switch puts it just over the inlining budget (cost 88 against 80), and `Enter` is over it as well. That is one more call per helper scope and two per VM host traversal. Its effect is bounded by what was observed: G − X on the three scope rows ranges from −1.5 to +1.0 ns across builds, and nested 17 does not resolve a difference. Restoring the inlining is a cheap follow-up for whoever takes Stage B further. It was not done here because it would have required a third freeze, a second campaign and another review for at most about a nanosecond per scope.

CPU profiles of [X](evidence/profile/X-borrow8.txt), [G](evidence/profile/G-borrow8.txt) and [NG](evidence/profile/NG-borrow8.txt), and of constant execution for [X](evidence/profile/X-constant.txt), [R](evidence/profile/R-constant.txt) and [G](evidence/profile/G-constant.txt), are retained for orientation. At about a hundred samples a second they do not resolve a 17 ns difference, and no number in this report rests on them.

## Guardrails: no dispatch-proportional cost

| Row | X scopes on − off | G scopes on − off | G − X |
|---|---|---|---|
| Measured COUNT 8 | 0.00 (−0.04%; −0.93, +2.12) 8/16 | −0.02 (−0.34%; −1.44, +0.54) 6/16 | −0.01 (−0.27%; −2.11, +0.26) 5/16 |
| Native REVERSE 2 | +0.48 (+1.07%; −3.39, +9.28) 9/16 | +0.48 (+1.09%; −2.92, +5.20) 9/16 | −0.59 (−1.26%; −3.62, −0.32) 2/16 |
| 128 native calls | +64.50 (+0.95%; −1.11, +3.32) 8/16 | +96.00 (+1.42%; −3.48, +3.45) 10/16 | −187.50 (−2.62%; −3.89, −1.11) 3/16 |
| 128 getters | +255.50 (+3.09%; −0.99, +7.11) 12/16 | +4.00 (+0.05%; −5.46, +3.92) 8/16 | −107.50 (−1.29%; −7.07, +3.13) 6/16 |
| Short native loop | +0.85 (+0.16%; −1.90, +6.57) 8/16 | −0.45 (−0.08%; −3.27, +3.76) 8/16 | −12.75 (−2.29%; −6.16, +1.37) 4/16 |
| Nested 17 | +124.50 (+1.86%; −1.46, +6.31) 9/16 | +103.00 (+1.55%; −0.31, +2.78) 11/16 | −25.50 (−0.38%; −3.59, +1.31) 7/16 |

Measured length and native reversal still bypass the scope, with zero lookups and zero scopes in the counters. The native bypass list is unchanged: neither stage touches the helper sources or the VM's type switch. The getter row's +3.09% for X is not matched in G and has quartiles on both sides of zero. The counters show no ownership work on it for either build. It is a build-to-build difference. Nested 17 allocates the same in both arms of each pair, as X2f found, and its CPU difference stays unresolved.

## Acquired paths

| Row | X ns | G ns | Stage A: R − X | Stage B: G − R | Both: G − X | bytes / allocs | G − G control |
|---|---:|---:|---|---|---|---:|---|
| Eager cursor, first row | 228.35 | 212.05 | −0.05 (−0.02%; −5.54, +2.48) 8/16 | −9.15 (−4.14%; −8.76, −2.49) 1/16 | −10.90 (−4.82%; −9.51, −2.79) 0/16 | −16 / 0 | −1.39% |
| Lazy cursor, first row | 256.65 | 241.35 | −1.00 (−0.38%; −2.60, +5.63) 7/16 | −17.90 (−7.02%; −8.73, −3.80) 1/16 | −16.70 (−6.59%; −9.80, −2.91) 2/16 | −16 / 0 | −1.03% |
| Lazy cursor, 8 rows | 289.85 | 270.50 | +2.10 (+0.74%; −3.30, +3.94) 8/16 | −20.40 (−6.99%; −9.66, −2.43) 1/16 | −15.10 (−5.31%; −9.12, −4.11) 1/16 | −16 / 0 | −1.78% |
| Lazy cursor, 128 rows | 732.20 | 703.55 | +0.80 (+0.11%; −2.41, +2.13) 9/16 | −16.15 (−2.21%; −6.08, −1.12) 1/16 | −21.35 (−2.98%; −4.91, −0.83) 3/16 | −16 / 0 | +0.47% |
| Potentially lazy, unopened | 47.39 | 42.73 | +0.20 (+0.45%; −5.95, +7.78) 9/16 | −3.94 (−7.83%; −11.74, −6.48) 1/16 | −3.21 (−6.88%; −14.84, −5.61) 2/16 | −16 / 0 | −5.38% |
| Destination success | 521.35 | 498.70 | −5.50 (−1.06%; −3.64, +3.12) 6/16 | −21.85 (−4.07%; −8.48, +0.65) 5/16 | −19.35 (−3.79%; −6.27, −2.67) 3/16 | −32 / 0 | +0.57% |
| Destination failure | 501.00 | 474.90 | −0.15 (−0.03%; −5.27, +2.86) 8/16 | −23.90 (−4.72%; −5.71, +0.04) 4/16 | −23.85 (−4.71%; −6.33, −3.06) 1/16 | −32 / 0 | +1.00% |

**No acquired path regressed**, on any estimate. Stage A does nothing to them, as intended: their roots admit work, so every terminal takes the unchanged locked path. With Stage B they are 2% to 7% faster in this pair of builds. On the two destination rows the Stage B step alone has quartiles on both sides of zero. No second build exists for these rows, because the controls do not link them. The causes were not examined. A scope now holds its root where X walked one step to it, and each scope is 16 bytes smaller, but neither obviously accounts for 9 to 24 ns. Lock counts and object counts are [unchanged](evidence/probe-G.txt): five root locks for a cursor, ten or eleven for a destination, one account, one node.

The unopened-cursor row is not a finding. Its same-executable control moved 5.38% in the same direction.

## Against B0

B0 ran constant execution and the two session rows in the same campaign. These are fresh percentages for this host. X2f's 67.21% belongs to the other host and is not reused.

| Row | B0 ns | X − B0 | bytes / allocs | G − B0 | bytes / allocs |
|---|---:|---|---:|---|---:|
| Constant VM | 95.81 | +50.22 (+53.26%; +48.73, +55.10) 16/16 | +48 / +1 | +32.43 (+34.16%; +31.53, +36.13) 16/16 | +32 / +1 |
| Engine JSON, reused session | 1,059 | +43.50 (+4.14%; +0.33, +6.09) 12/16 | −24 / −2 | −6.50 (−0.61%; −3.51, +2.60) 8/16 | −56 / −2 |
| Engine JSON, fresh session | 1,381 | +21.50 (+1.56%; +0.28, +4.44) 13/16 | −24 / −2 | +9.50 (+0.69%; −1.13, +4.84) 9/16 | −56 / −2 |

Constant execution is still a third slower than legacy and still allocates one more object: the root. The two stages removed 18 of X's 50 extra nanoseconds. The reused session's gap to B0 is no longer resolvable. Whether what remains is acceptable is a maintainer decision.

## Review triggers and limits

* **No row shows a confirmed slowdown of 5% or more** in G against X or in either stage. The largest positive medians in G against X are +1.62% and +0.65% on two scope rows, covered above.
* One host, one campaign, one toolchain. Quartiles describe these 16 rounds only.
* macOS offers no CPU pinning. Background activity was not controlled beyond checking the load.
* The cause of Stage B's gain on constant execution and on acquired paths is not isolated from code placement. The acquired rows have no second build.
* Stage B lost two inlinings on the scope path. Their cost is bounded by observation, not measured.
* The decomposition is a microbenchmark of the lifetime package, not of a query, and does not partition the campaign premium.
* Nothing was measured on Linux or on amd64. The fixed-cost reduction should hold wherever an uncontended mutex pair costs more than two atomic operations. Its size elsewhere is unknown.
