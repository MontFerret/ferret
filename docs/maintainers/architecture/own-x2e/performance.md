# Cost of the amended contract

The [unchanged cases](qualification.md#feasibility-gate) already establish an incompatibility. These measurements price cooperation. They cannot establish transparent replacement.

One [host and toolchain](experiments/evidence/environment.txt), Apple M2 Max, Darwin arm64, Go 1.27.4, GOMAXPROCS 2 and GOGC 100. No other study jobs ran during timing. Six fresh processes per round, rotating the order and reversing it on alternate rounds. Five [timed binary identities](experiments/evidence/preflight-first.txt) with X2e run twice, 16 rounds, 100 ms targets and 1,664 observations in 211.79 seconds. The machine was shared and cores were unpinned.

[Raw samples](experiments/evidence/samples.txt) and [full statistics](experiments/evidence/summary.txt) include the duplicate, A-B1s on ordinary paths, A-B4, F-S3 and a limited B0 reference. Below, times and memory are medians per operation. Deltas are medians of X2e minus F-S3 within each round. Percentages use that round's F-S3 denominator and brackets give the middle half of paired percentages. The largest absolute same-binary median difference was 4.27% on lazy exit. Small or variable differences remain inconclusive. A repeatable slowdown of at least 5% requires investigation and review.

## Ordinary operations and execution

| Workload | F-S3 ns | X2e ns | X2e B / allocs | Δ ns | Δ B / allocs | Δ % [Q1, Q3] |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Host COUNT, 8 rows | 75.40 | 52.06 | 8 / 1 | −23.01 | −48 / −1 | −30.28 [−31.72, −29.65] |
| Borrowed host cursor | 65.43 | 45.38 | 0 / 0 | −20.57 | −48 / −1 | −31.11 [−32.06, −29.99] |
| Measured bypass | 4.56 | 4.51 | 0 / 0 | −0.03 | 0 / 0 | −0.59 [−2.17, +0.49] |
| Host REVERSE, 2 items | 94.64 | 71.34 | 80 / 4 | −22.39 | −48 / −1 | −23.76 [−24.89, −20.76] |
| Native REVERSE, 2 items | 45.10 | 70.57 | 56 / 2 | +25.22 | 0 / 0 | +53.61 [+49.84, +60.54] |
| Nested, 17 traversals | 6744 | 6396.5 | 5440 / 43 | −395.5 | −720 / 0 | −5.82 [−7.01, −5.12] |
| Native loop, 8 rows | 549.9 | 633.75 | 576 / 8 | +76.65 | +48 / 0 | +13.75 [+10.76, +20.57] |
| Constant run | 135.2 | 180.95 | 176 / 2 | +47.65 | +48 / 0 | +34.90 [+32.89, +41.71] |
| Fixed call, 1 | 165.25 | 219.10 | 200 / 3 | +52.25 | +48 / 0 | +30.33 [+27.72, +35.84] |
| Fixed call, 128 | 6926 | 7102.5 | 4568 / 12 | +191 | +48 / 0 | +2.68 [+1.76, +3.89] |
| Getter, 1 | 166.1 | 232.25 | 192 / 3 | +63.75 | +48 / 0 | +37.22 [+35.25, +43.94] |
| Getter, 128 | 8053 | 8684.5 | 6592 / 139 | +622.5 | +48 / 0 | +7.50 [+4.85, +12.79] |

[Ordinary workloads](experiments/testdata/bench/common_test.go) reuse Astra's VM runner. Helper calls use a live standalone root outside the timer, except B0 which has no account. A fresh third-party list implements its own independent New. The host loan reuses one cursor. VM runs include execution and result close.

**Recurring recognition.** The [untimed probe](experiments/evidence/probe.txt) counts roots, authority lookups, ledger locks, children and recognition checks, in that order. Across 128 calls each, scanning and both list paths had exactly 128 checks and zero of the first four, the bypass had zero of all five. A failed optional interface assertion is still work. Against stripped A-B1s the scan added 1.43 ns (+2.84%) and borrowing 1.48 ns (+3.37%). List deltas were +2.16% host and +2.24% native with quartiles spanning zero. All five matched A-B1s memory. Compared with A-B4 each of the four guarded paths saved 80 B and one allocation, with time down 46.5–51.6%.

**Fixed bytes and wrapper storage.** The root carries the extra tree links and ticket state even when unused. X2e's boundary is 112 B. The constant run is +32 B and +10.85% against A-B1s, +48 B against F-S3, with equal allocation counts. The common VM iterator is 48 B on all arms. X2e keeps no child in it and pushes no ordinary guard. In the nested loop, eliminating extra storage in 16 host traversals accounts for 16 × 48 B less the 48 B fixed increase against F-S3. Against A-B4 it is 17 × 80 B less 32 B, saving 1,328 B and 14.26%. Both comparisons have the same allocation count. No tracker-removal credit from B0 is applied.

**Dispatch.** Each run showed one root, two ledger lock entries, zero lookups and zero children. Only the repeated forms added a single loop recognition. Neither dispatch site introduced an ownership lookup, lock or allocation per call. The native loop and single calls show a fixed penalty. Getter 128 was slower than F-S3 in all 16 rounds. The repeated forms also build a collection and execute a loop, so subtracting the single-call time cannot identify an exact dispatch cost. Relative to A-B1s the 128-call and 128-getter medians differ by +0.01% and +0.18%. The residual against F-S3 remains open for review.

## Declared operations

| Workload | F-S3 ns | X2e ns | X2e B / allocs | Δ ns | Δ B / allocs | Δ % [Q1, Q3] |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Eager, stop at 2 | 244.90 | 504.35 | 360 / 11 | +259.15 | +104 / +5 | +105.94 [100.19, 109.28] |
| Declared, no open | 49.21 | 304.80 | 264 / 8 | +254.51 | +168 / +6 | +509.38 [492.96, 523.89] |
| First read, stop at 2 | 245.55 | 599.60 | 424 / 13 | +346.90 | +168 / +7 | +145.01 [136.04, 148.54] |
| First read, 8 rows | 272.50 | 619 | 424 / 13 | +352.50 | +168 / +7 | +130.55 [125.65, 137.58] |
| First read, 128 rows | 816.65 | 1207 | 424 / 13 | +386.55 | +168 / +7 | +46.96 [44.50, 49.85] |
| Forward eager | 281.70 | 831.70 | 520 / 18 | +550.70 | +248 / +11 | +190.44 [184.94, 202.91] |
| Commit destination | 508.90 | 866.80 | 664 / 19 | +346.20 | +72 / +4 | +67.80 [63.62, 72.24] |
| Failed population | 482.45 | 793.30 | 664 / 19 | +290.70 | +72 / +4 | +59.98 [56.84, 64.93] |

[Shared fixtures](experiments/testdata/bench/private_test.go) include physical counters in all arms. Separate preflight tests checked zero or one open, matching releases by traversal exit, no duplicate at root disposal, matching reads and a peak of two for construction. Each construction includes root start and end, two opens, two writes and two physical releases. Only backing survives success until disposal. [F-S3](experiments/testdata/bench/F-S3.go) explicitly releases scratch on the last successful append, which requires knowing the length. Its bulk commit would otherwise retain scratch. [A-B4](experiments/testdata/bench/B4.go) and [X2e](experiments/testdata/bench/X2e.go) designate backing. Their adapters, including wrapper storage and the X2e request projection, are timed. On lazy open, A-B4 uses the incoming Next context and F-S3 uses the saved operation context. No cancellation varies in timing.

X2e pays for child registration, an active producer, ticket, view, receipt and settlement even on the empty declaration. Forwarding repeats receipt and offering. The A-B4 comparison also shows penalties, from +36.94% on rollback to +264.91% unopened. The lazy path projects context on physical open. From 8 to 128 reads the additional row costs 4.770 ns [4.707, 4.940] versus F-S3 4.554, A-B4 4.564 and the duplicate 4.812. No additional read allocations were observed. This does not resolve a small per-row CPU difference.

## Investigation and limits

These are whole-design comparisons. X2e retained Astra's embedded context and changed lifetime bookkeeping. F-S3 explicitly forwards context methods and skips known native cases. Native array construction checks `ctx.Err()`. In an [eight-sample diagnostic](experiments/evidence/diagnose.txt) in the X2e build, two unmanaged wrappers around the same parent differed only in Err forwarding. Embedded versus explicit medians were 10.77 versus 1.95 ns for Err and 65.48 versus 42.34 ns for native reversal with identical 56 B and two allocations. This supports a forwarding cost. The separate managed reversal diagnostic varied by ±73% and cannot apportion the paired regression.

In the same binary an extra opt-in `sdk.Scope` around the host scan changed 8 B / 1 allocation to 160 B / 4 allocations (53.62 to 175 ns, latter ±38%). This isolates adding a full X2e provider scope, a different operation from either X2d consumer guard. It cannot price a corrected S3. [Replay instructions](experiments/README.md#timing) keep diagnostics separate from the primary campaign. No timing is a waiver for the observed regressions.
