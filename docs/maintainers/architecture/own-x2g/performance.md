# Paired cost results

[Host](evidence/host.txt) · [source freeze](evidence/sources.txt) · [build and preflight](evidence/build.txt) · [raw rounds](evidence/samples.txt) · [all arm medians, quartiles and paired comparisons](evidence/summary.tsv) · [measurement method](bench/README.md)

One Apple M2 Max, macOS arm64, Go 1.27.4, GOMAXPROCS 2, GOGC 100.
All 96 serial processes and 1,264 observations completed in 16 rotating,
alternately reversed rounds at 150 ms per row. G and its duplicate ran the
same executable. Each difference below is the median of the within-round
differences. Subtracting the displayed arm medians can give a different number.
The largest absolute median duplicate difference was 0.62%. Duplicate
variation describes these runs only. No timing attempt failed.

## Fixed and amortized costs

| Route | X ns | R ns | G ns | R/X | G/R | G/X paired ns | G/X | G/dup | G bytes / allocs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| VM constant | 153.10 | 142.65 | 142.60 | −6.56% | −0.10% | −10.50 | −6.77% | −0.07% | 112 / 2 |
| Reused session JSON | 1,143 | 1,127.5 | 1,133.5 | −1.36% | +0.39% | −10 | −0.88% | +0.09% | 1,440 / 23 |
| Fresh session JSON | 1,503 | 1,491 | 1,493 | −0.90% | +0.38% | −8 | −0.53% | −0.07% | 1,904 / 31 |

The VM result includes Close. Both R and G beat X in every constant round.
G/X's middle half was −7.56% to −6.35%. R removed 10 ns in the paired
median. G/R added no clear fixed improvement. The audit observes a Stop
CAS and a Detach CAS in place of two root lock acquisitions. It cannot price
any single instruction. Memory was unchanged on all three routes. Both
engine rows include JSON collection and output Close. The small movements
are directionally favorable, with much less separation from duplicate
variation than the raw VM result.

## Empty host boundaries

| Operation | X → G ns | Paired G/X ns (%) | G/R ns | X over N-X ns (%) | G over N-G ns (%) | Paired change in premium ns | G/dup |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| COUNT scan 8 | 77.30 → 76.74 | −0.61 (−0.79%) | −0.97 | 19.37 (33.47%) | 16.905 (28.19%) | −2.850 | +0.19% |
| Borrowed 8 | 68.115 → 67.09 | −1.10 (−1.62%) | −0.445 | 20.07 (41.83%) | 15.375 (29.73%) | −4.835 | +0.39% |
| Host REVERSE 2 | 81.465 → 78.595 | −2.94 (−3.62%) | −1.44 | 26.35 (47.30%) | 22.975 (41.36%) | −3.470 | +0.62% |

Each operation still allocates one boundary. The incremental cost falls
from 64 to 48 bytes. Whole operation memory goes from 72 to 56 B (two
allocations), 64 to 48 B (one), and 128 to 112 B (four), respectively.
G and X both perform one lookup, one initialization and one private empty-end
CAS per invocation, without touching an account or locking a ledger.
All three measured premiums fell in every round. The control binaries
complicate CPU attribution.

### Control investigation

The borrowed control moved by +3.735 ns (+7.73%, slower in all 16 rounds).
The scan control moved by +2.185 ns (+3.78%). The reversal control moved by
+0.09 ns (+0.16%). The full builds each improved in 15 of 16 rounds, but
the two COUNT rows' small direct differences cannot explain the entire
premium change. R/X alone moves borrowed COUNT by −0.65 ns and host REVERSE
by −1.295 ns even with the old child layout. Use the paired full-build
deltas as the observed whole-operation changes. Treat the byte reduction
as the strongest evidence for the layout.

The [predeclared follow-up](evidence/focus-reason.txt) used the same binaries
for one 500 ms borrowed-row repeat, 16 rounds and 96 samples
([raw](evidence/focus.txt), [paired](evidence/focus.tsv)). It confirmed the
control discrepancy in all 16 rounds (+3.735 ns, +7.60%). Full G/X was
−1.235 ns (−1.88%, faster in all 16), G/R −1.00 ns and G/dup −0.35%.
The within-round premium change was −4.82 ns. This supports a small
whole-call improvement on this host. It does not establish 4.82 ns
of causal savings in the boundary itself.

[Source hashes and compiled calls](evidence/control.txt) show the same COUNT,
ForEach and fixture sources. Both disabled paths omit Open, retain indirect
Iterate and Next and have no borrowed allocation. The selected
[instruction comparison](evidence/control-ops.diff.gz) keeps source lines,
opcodes and call targets. Its differences are in standalone root setup
before the timed loop and trailing padding. It discards addresses and other
operands. The root setup is intentionally outside the loop in every
standalone COUNT arm. This investigation leaves the cause of the control
slowdown open. It crosses the maintainer-review trigger even though neither
control is a deployable configuration.

## Guardrails and acquired paths

| Workload | X → G ns | Paired change ns | G/X % (Q1, Q3) | G/dup % | G bytes / allocs |
| --- | ---: | ---: | ---: | ---: | ---: |
| Measured COUNT | 4.740 → 4.739 | −0.001 | −0.02 (−0.64, +0.18) | −0.04 | 0 / 0 |
| Native REVERSE | 48.73 → 49.015 | +0.50 | +1.03 (+0.39, +1.89) | −0.11 | 56 / 2 |
| Native 1 | 188.95 → 178.50 | −9.75 | −5.18 (−5.98, −4.70) | −0.34 | 136 / 3 |
| Native 128 | 7,377 → 7,368.5 | −22 | −0.30 (−1.38, +0.60) | +0.23 | 4,504 / 12 |
| Getter 1 | 195.25 → 185.15 | −10.40 | −5.35 (−6.35, −4.45) | −0.09 | 128 / 3 |
| Getter 128 | 9,016.5 → 8,983.5 | −42 | −0.47 (−1.14, +0.89) | −0.26 | 6,528 / 139 |
| Native loop 8 | 608.65 → 599 | −10.50 | −1.72 (−2.72, −1.00) | +0.13 | 512 / 8 |
| Nested 17 | 7,318.5 → 7,261 | −67.5 | −0.93 (−2.11, +0.89) | +0.44 | 6,144 / 43 |
| Eager first | 236.65 → 233.45 | −2.90 | −1.23 (−1.85, +0.06) | +0.02 | 193 / 6 |
| Unopened lazy | 51.265 → 46.680 | −4.64 | −9.09 (−9.98, −8.38) | +0.32 | 80 / 2 |
| Lazy first | 272.40 → 269.85 | −4.05 | −1.49 (−2.22, −0.44) | +0.17 | 193 / 6 |
| Lazy 8 | 303.35 → 303.05 | −0.95 | −0.31 (−1.47, +0.28) | +0.18 | 193 / 6 |
| Lazy 128 | 756.25 → 786.65 | +28.45 | +3.77 (+3.08, +4.08) | −0.05 | 193 / 6 |
| Destination success | 547.25 → 551.35 | +4.40 | +0.81 (+0.46, +1.70) | +0.36 | 490 / 13 |
| Destination failure | 523.45 → 524.65 | +0.25 | +0.05 (−0.57, +1.19) | +0.01 | 490 / 13 |

No G/X allocation count changed. Ordinary native and getter work has zero
ownership lookups, scope starts, accounts, nodes or claims at both call
counts. The measured and native helpers bypass the scope. Each nested
operation has one native traversal and 16 host traversals. The 16-byte
carrier reduction saves 256 B in both G and N-G. N-X retains all 112 carrier
bytes including 56 embedded boundary bytes. N-G retains 96 including 48.
The nested automatic CPU premium changes by +51.5 ns (middle half −50.5 to
+133 ns), which remains inconclusive.

All cursor and destination rows save 16 B. Lazy 128 is slower in all 16
rounds despite that saving. Lazy first, eight and 128 each have one open
and release, three authority lookups, five root lock acquisitions and
one private node. The measured long-read difference is unresolved. There
is no evidence of extra per-read ownership bookkeeping. Destination
success and failure still perform two opens, peak two, two reads, two
mutations and two releases. Failure includes rollback. Neither the longer
cursor slowdown nor the small native and destination increases are offset
by averaging across other workloads.

The 5% investigation trigger applies per workload. No complete G/X row
crossed it in the slower direction. The control discrepancy and substantial
residual host premiums remain for maintainer review. No B0 timing was
performed. Historical [X2f and F-S3 observations](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/performance.md)
come from a different platform and do not enter these differences.
