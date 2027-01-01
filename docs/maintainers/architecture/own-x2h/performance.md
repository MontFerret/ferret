# Full-operation measurements

[Raw samples](evidence/samples.txt) · [Arm values, quartiles and paired comparisons](evidence/summary.tsv) · [Preflight and hashes](evidence/build.txt) · [Sampling rule](sampling.md) · [Host](evidence/host.txt)

The campaign ran serially for 270.46 seconds on one M2 Max under macOS 26.7.3, Go 1.27.4, with two Ps. The machine reported battery power at both ends. CPU affinity was unavailable. The one-minute load average ranged from 1.71 to 3.05 at round starts. No concurrent experiment work ran. All 80 processes passed and all 1,456 observations are included. There were no failed timing attempts. The [screens](evidence/screen) are excluded.

Each observation comes from the pinned [X2f fixtures](https://github.com/MontFerret/ferret/tree/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/bench). No fixture body was edited. Compilation and initial VM resolution precede the timed loop. Result disposal stays inside. Helper and cursor rows reuse a standalone root. Destination rows open and close one per operation. Sessions retain their original fresh and reused routes.

For each pair compute the time difference and 100 × (candidate / reference − 1) in each round before summarizing. Quartiles are medians of the lower and upper eight. Slower counts use strict positive differences. Repeated H uses the identical executable. This captures sampling movement within one build and leaves between-build effects open.

## Primary endpoints

[Full operation arm values, bytes and allocations](README.md). Times below are paired ns/op and percentages, with percentage quartiles in brackets. The final column compares the two H invocations.

| Row | H/G ns | H/G % [Q1, Q3] | Slower / 16 | dup=H/G % [Q1, Q3] | H/dup=H % [Q1, Q3] |
|---|---:|---:|---:|---:|---:|
| Count/scan8 | −0.210 | −0.30 [−0.61, 0.06] | 4 | −0.28 [−0.53, 0.09] | 0.06 [−0.31, 0.20] |
| Count/borrow8 | −0.940 | −1.51 [−2.11, −1.06] | 1 | −1.57 [−2.01, −1.29] | −0.02 [−0.36, 0.35] |
| Reverse/host2 | 0.035 | 0.05 [−0.37, 0.95] | 9 | 0.24 [−0.10, 0.86] | 0.19 [−0.32, 0.59] |
| VM/nested17 | −28.5 | −0.43 [−0.60, −0.32] | 3 | −0.32 [−0.72, 0.13] | 0.04 [−0.51, 0.37] |

### Automatic scopes on versus off

The two controls change only `Automatic` in their respective implementations, keeping embedded storage and the root and result lifecycle. They link only acquisition-free fixtures. On the three helper rows, enabling scopes adds 48 B and one allocation per operation in both implementations. On nested17 the storage is embedded in both configurations, so the difference is zero bytes and allocations.

| Row | G − NG ns (%) | H − NH ns (%) | NH − NG ns (%) |
|---|---:|---:|---:|
| Count/scan8 | 18.310 (35.15%) | 17.110 (32.25%) | 1.040 (2.00%) |
| Count/borrow8 | 17.960 (40.31%) | 15.900 (34.80%) | 1.135 (2.55%) |
| Reverse/host2 | 19.100 (37.86%) | 19.545 (38.93%) | −0.240 (−0.47%) |
| VM/nested17 | 102.0 (1.55%) | 57.5 (0.87%) | 11.0 (0.17%) |

Borrowed COUNT is the clearest improvement for these two executables. Its disabled control slowed in 15 rounds. That movement increases the apparent reduction in the premium even though the changed opening code never executes in the control. The screen's second H invocation and the campaign duplicate both support a small full-operation gain. Neither provides independent layout evidence. Scan8 has the same control problem with a weaker full-operation signal. The nested measurement covers 16 host traversals and a native range. Its duplicate quartiles cross zero, and the H/duplicate spread includes the measured change. None of these subtractions isolates a price per call.

## Guardrails and acquired paths

The last column gives B/op and allocs/op in both implementations. All 21 rows preserved both measures. The duplicate comparison columns are paired median percentages.

| Row | G ns | H ns | Δ ns | Δ % [Q1, Q3] | Slower / 16 | dup=H/G % | H/dup=H % | B / allocs |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Count/measured8 | 4.413 | 4.414 | 0.000 | 0.00 [-0.03, 0.10] | 7 | 0.00 | 0.00 | 0 / 0 |
| Cursor/eagerFirst | 209.550 | 208.800 | -0.650 | -0.31 [-0.76, 0.29] | 6 | -0.07 | -0.31 | 193 / 6 |
| Cursor/lazy128 | 690.300 | 826.900 | 136.300 | 19.74 [19.62, 19.98] | 16 | 19.77 | 0.03 | 193 / 6 |
| Cursor/lazy8 | 266.700 | 273.600 | 7.000 | 2.64 [2.12, 2.82] | 16 | 2.33 | 0.13 | 193 / 6 |
| Cursor/lazyFirst | 236.750 | 236.950 | 0.200 | 0.08 [-0.17, 0.47] | 12 | 0.34 | -0.23 | 193 / 6 |
| Cursor/never | 41.725 | 41.470 | -0.190 | -0.45 [-0.76, 0.12] | 4 | -0.06 | -0.16 | 80 / 2 |
| Destination/failure | 463.850 | 460.650 | -2.950 | -0.64 [-1.06, -0.36] | 0 | -0.57 | -0.25 | 474 / 13 |
| Destination/success | 488.050 | 486.850 | -1.700 | -0.35 [-0.57, -0.08] | 3 | -0.16 | -0.03 | 474 / 13 |
| Engine/fresh | 1348.000 | 1355.500 | 4.000 | 0.30 [-0.07, 0.89] | 10 | 0.48 | -0.15 | 1872 / 31 |
| Engine/reuse | 1023.500 | 1024.000 | 3.000 | 0.29 [-0.10, 0.78] | 11 | 0.69 | -0.10 | 1408 / 23 |
| Reverse/native2 | 43.235 | 43.470 | 0.195 | 0.45 [-0.02, 1.01] | 11 | 0.36 | 0.06 | 56 / 2 |
| VM/constant | 124.800 | 125.200 | 0.700 | 0.56 [0.12, 0.88] | 12 | 0.64 | 0.12 | 96 / 2 |
| VM/fixed1 | 158.050 | 158.500 | 0.450 | 0.28 [0.06, 0.73] | 13 | 0.29 | -0.03 | 120 / 3 |
| VM/fixed128 | 6788.500 | 6793.500 | -6.500 | -0.10 [-0.70, 0.72] | 7 | -0.46 | 0.14 | 4488 / 12 |
| VM/get1 | 163.050 | 162.450 | -0.400 | -0.25 [-0.52, 0.06] | 4 | 0.00 | -0.18 | 112 / 3 |
| VM/get128 | 8180.500 | 8196.500 | 12.500 | 0.15 [-0.30, 0.44] | 9 | 0.40 | -0.40 | 6512 / 139 |
| VM/native8 | 529.150 | 529.250 | -0.050 | -0.01 [-0.54, 0.67] | 8 | -0.09 | 0.35 | 496 / 8 |

Constant and one-native execution show small unfavorable medians in both H runs. The same holds for both engine routes and native reversal, with primary quartiles spanning zero on those three rows. These routes do not establish a dispatch-proportional effect. Destination completion and failure move slightly in H's favor. No acquired-path benefit justifies overlooking the cursor regressions.

### Investigation of the 5% review trigger

**Lazy128 slowed in all 16 rounds in both H invocations.** H/G was +136.30 ns (+19.74%) and dup=H/G +136.45 ns (+19.77%). The same-executable comparison was +0.03% [−0.13, 0.28]. Lazy8 was also slower in every round, by 2.64% and 2.33%. The first-read row changed only +0.20 ns in H/G.

- [G](evidence/qualification/G/probe.txt) and [H](evidence/qualification/H/probe.txt) show one scope, three lookups, five root locks, one start, one open and one release for each lazy scan. Lazy8 and lazy128 take 9 and 129 Next calls including exhaustion. Only the first read acquires.
- Subtract lazy8 from lazy128 **within each round**. The median span for the additional 120 reads is 423.8 ns in G and 553.8 ns in H. The median of the paired span differences is +130.15 ns and the duplicate gives +130.10 ns. Most of the observed gap follows the repeated reads despite the one-time entry.
- The actual [G](evidence/code/G-cursor.asm) and [H](evidence/code/H-cursor.asm) listings show the same symbolic instructions in `ForEachIter`, `(*cursor).Next` and its yield callback after stripping the PC and encoded word. The loop's two indirect calls remain. Once opened, Next skips the acquisition branch. Code moved. The loop starts at 0x1001c55b0 versus 0x1001c5550, Next at 0x100634cf0 versus 0x100634d90 and yield at 0x100636550 versus 0x1006365f0. Call displacements change. This neither proves nor excludes a placement effect.

**No follow-up was used.** Sampling ambiguity cannot reasonably explain the observed lazy128 gap. The slowest G observation was 705.1 ns and the fastest across both H invocations was 822.6 ns. A longer same-binary run cannot resolve build placement. The allowed counterfactual on borrowed COUNT and nested traversal cannot establish the cause of the acquired-path regression. Even stronger attribution for the sub-nanosecond gain would leave the workload trade without justification. The cause remains open for maintainer review. The recommendation is limited to these builds and this host.
