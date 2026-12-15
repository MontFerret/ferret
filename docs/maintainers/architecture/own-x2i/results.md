# Confirmation results

[Protocol](confirmation.md) · [Frozen hashes and host](evidence/confirmation/freeze.txt) · [Preflight](evidence/confirmation/build.txt) · [Raw attempts](evidence/confirmation/samples.txt) · [All arms and comparisons](evidence/confirmation/summary.tsv) · [Digests](evidence/confirmation/digests.txt)

One 542.81 s campaign completed all 80 processes and 2,928 observations. No dropped pairs or failed processes. Load at round starts ranged from 1.24 to 2.89 (one minute). Arm medians and paired differences answer different questions. Each paired statistic below uses differences or ratios within the same round, then takes the median or quartile across 16 rounds. D denotes the second invocation of the same C executable (`dup=C` in the files). The summary includes all individual arm medians and quartiles, paired ns and percent quartiles, slower and faster counts, bytes and allocations.

## Repeated private acquisition

| Complete query | Allocations G → C and D | B/query G → C and D | Median time G / C / D, µs | Paired Δ C / D vs G, µs |
|---|---:|---:|---:|---:|
| App/lazy1000 | 7,780 → 6,781 (−12.84%) | 270,641 → 222,686 (−17.72%) | 669.005 / 665.337 / 661.892 | +0.079 / −6.944 |
| App/heldProjects | 5,060 → 4,805 (−5.04%) | 192,701 → 180,461 (−6.35%) | 338.123 / 336.410 / 333.771 | +0.697 / −2.741 |

The allocation counts above were constant in every round. Both queries removed a recurring allocation for **each serial activation after the first**, exactly matching the audited drops of 999 and 255 fresh nodes. One fresh node is still necessary on each account. The mixed query has many unrelated allocations. Its total reduction qualifies through the predeclared recurring-allocation criterion, while only the primary also exceeds 10%. Paired byte savings were 47,955 and 12,240 B. The small gap from 999 × 48 B on the primary is within whole-query benchmark accounting variation. The [memory diagnostics](design.md) also show reduced cumulative allocation, with a possible increase of one idle node per active account and an extra account pointer. No material post-disposal growth was observed in the bounded checks.

The short screen's primary time gain did not carry over consistently. C was faster in only 8 primary and 8 mixed pairs, D in 10 and 10. Neither complete query establishes a speed benefit. The large percentage gain on Cursor/eagerFirst (−5.78% and −6.14%) belongs to a repeated standalone fixture.

## Protected latency

All entries except the counts are paired percentage changes versus G. Positive means slower. The one-sided requirement is p75 ≤ +3% for **each invocation on every protected row**.

| Workload | C median | C p75 | D median | D p75 | Slower C / D out of 16 |
|---|---:|---:|---:|---:|---:|
| App/lazy1000 | +0.010 | +1.639 | −1.023 | +0.690 | 8 / 6 |
| App/heldProjects | +0.211 | +1.466 | −0.817 | +1.651 | 8 / 6 |
| App/heldShort | +0.794 | +2.254 | +1.785 | **+3.231** | 13 / 13 |
| App/native1000 | +1.207 | **+4.202** | +0.063 | +1.246 | 10 / 8 |
| App/fixed | −0.042 | +2.491 | −0.092 | +1.863 | 8 / 7 |
| App/scan1000 | −0.147 | +1.445 | −0.065 | +2.108 | 8 / 8 |
| Cursor/lazy8 | −2.817 | −1.276 | −3.150 | −1.245 | 3 / 3 |
| Cursor/lazy128 | −0.854 | +0.693 | −1.258 | −0.571 | 7 / 2 |

Two separate rows straddle the gate. On the shorter holdout, C and D took a paired median 1.035 and 2.367 µs longer. This is the only row with at least 12 slower pairs in both invocations. On the native row the paired differences were +0.869 and +0.044 µs. The predeclared follow-up requires exactly one decision-changing row with disagreement and no other blocker. A longer run on either would leave the other unresolved. **No follow-up ran.**

## Guardrails and attribution

Across all 20 application and 21 inherited rows, no comparison even reached a +5% median slowdown. The largest positive median was +1.380% on App/cleanup for C and +1.785% on App/heldShort for D. No paired median increase in allocation count occurred. Positive paired byte medians reached at most 1 B. Besides heldShort, the following rows were slower at least 12 times in one invocation.

| Row | C median % (slower) | D median % (slower) |
|---|---:|---:|
| App/borrow1000 | +0.99 (12) | +0.69 (11) |
| App/fresh1000 | +1.15 (12) | +0.43 (10) |
| App/measured1000 | +1.12 (12) | −0.59 (6) |
| App/project1000 | +0.68 (13) | +0.49 (10) |
| App/refusal | +1.31 (13) | +0.56 (10) |
| App/reverse1000 | +1.32 (12) | −0.05 (8) |
| Destination/success | +0.94 (12) | +0.99 (10) |
| VM/fixed1 | +1.21 (12) | +0.88 (11) |
| Reverse/native2 | +0.99 (11) | +0.82 (12) |

The NC/NG control medians range from −2.42% to +0.85%. D/C ranges from −1.91% to +0.66%. The same binary can show substantial spread. Controls do not price an isolated operation.

| Workload | G/NG median % | C/NC median % | D/NC median % | NC/NG median % | D/C median % [p25, p75] |
|---|---:|---:|---:|---:|---:|
| App/heldShort | +18.02 | +21.22 | +21.44 | −1.41 | +0.36 [−0.80, +1.27] |
| App/native1000 | −1.67 | +0.41 | −1.10 | −0.22 | −0.88 [−3.72, +0.44] |
| App/scan1000 | +15.45 | +16.32 | +15.92 | −1.11 | +0.66 [−0.89, +1.02] |
| App/fixed | +0.33 | −0.28 | −0.59 | +0.28 | −0.32 [−1.97, +0.85] |
| App/lazy1000 | — | — | — | — | −0.97 [−2.92, +0.60] |
| App/heldProjects | — | — | — | — | +0.27 [−2.68, +1.17] |

Neither disputed row activates an account. The native path bypasses helpers. The short scan still allocates 1,000 helpers in both full arms and still pays about 48 KB versus the matching control. Its negative NC/NG drift goes in the opposite direction from both full-arm differences. The consistent small heldShort loss deserves weight. The native duplicate spread and changing signs of the scope comparisons leave attribution unresolved. Executable layout, host scheduling and other compiler effects cannot be separated here. No control adjustment, pooling of invocations or deletion of rounds is justified.

These observations support **INCONCLUSIVE** under the unresolved-noise rule. The allocation saving is established, but the two latency disagreements leave practical equivalence unproven. Neither row establishes an attributable large regression. The extra reuse rule and live storage therefore lack sufficient support for adoption. G remains the reference.
