# Confirmation protocol

This applies the [pre-trial rules](proposals.md) to trial 2. No third attempt or substitution. The [qualified trees](evidence/qualification/trees.txt), the [unchanged fixtures](evidence/survey/freeze.txt) and [fresh four-arm build](evidence/confirmation/build.txt) define the comparison. G and C timing executables are byte-identical to their screen builds. NG matches its survey build. C is invoked a second time from the same file. The [memory diagnostics](evidence/slot2/memory.txt) therefore cover the same two executables as confirmation.

## Benefit and vetoes

- **Allocation is primary.** Check removal of one recurring node allocation per serial activation after the first on both App/lazy1000 (999 of 1,000) and App/heldProjects (255 of 256). Require the independent work count and matching per-query allocation savings against G for C and its duplicate. Also require at least 10% fewer median total allocations on App/lazy1000. Report total percentage and byte changes for both queries. Only the repeat activations are eligible for reuse. No fresh-account first allocation is credited.
- **Latency is protected** on App/lazy1000, Cursor/lazy8, App/fixed, App/native1000, Cursor/lazy128, App/scan1000, App/heldShort and App/heldProjects. Both C/G and dup=C/G must have paired p75 ≤ +3% on every protected row. This is a one-sided selection heuristic. It supplies no confidence interval.
- **Every row matters.** A paired median slowdown ≥5% and at least 12 slower rounds out of 16 in each invocation on any of the 41 rows blocks C. Disclose lesser consistent losses and inspect retention, control drift and design costs separately. No averaging across shapes. A material failure of qualification or a material flaw after freeze precludes a positive recommendation.
- **One follow-up only** if exactly one row could decide the outcome, the invocations disagree on a latency gate there and there is no independent blocker. Use the same binaries at 600 ms for 16 paired rounds on that row only, cap 300 s. Keep both reports. Unresolved decisive noise or control conflict gives INCONCLUSIVE. A clear failure stands.

## Preflight

Untimed validation passed for 20 application and 21 inherited rows on each full arm, 16 application and 14 inherited rows on each control. The candidate and G fixture files matched byte for byte in each tier, as did NG and NC. Output digests, expected errors and physical counters matched on every shared row. Both audits of each application agreed. The only G-to-C changes in counted ownership work were fresh node allocations.

| Query | Roots | Helpers | VM embedded | Lookups | Root / result locks | Opens / releases | Peak live | Fresh nodes G → C |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| lazy1000 | 2 | 1,000 | 0 | 3,000 | 5,003 / 3 | 1,000 / 1,000 | 1 | 1,000 → 1 |
| heldShort | 2 | 1,000 | 0 | 1,000 | 0 / 3 | 0 / 0 | 0 | 0 → 0 |
| heldProjects | 2 | 237 | 128 | 877 | 1,283 / 3 | 256 / 256 | 1 | 256 → 1 |

The holdouts have no earlier candidate timing. The mixed output is 4,227 bytes with 109 reversed lists. Both controls omit acquiring fixtures and run acquisition-free comparisons only. The generated product trees switch just `Automatic` in each control. Linked fixture sets differ between full and control arms. G/NG and C/NC are net differences at matched work and NC/NG measures control drift. Neither these differences nor the duplicate can isolate compiler placement. The timed inherited VM constant reads Root only in its audit and takes one result lock in Close. The new raw1000 row includes the Root read in its timed path.

## Schedule

One serial campaign on the [recorded host](evidence/reference/host.txt). No review, builds or other task work on the measurement host during sampling. The [schedule](campaign.go) rotates after each forward/reverse pair. Each of 16 rounds starts five fresh processes. Target 150 ms per row, 120 s process limit, 1,200 s command limit. Expect 16 × (3 × 41 + 2 × 30) = 2,928 observations. Retain every round. [Arm definitions](matrix.go) · [application identities](internal/corpus/rows.go) · [measurement boundaries and quartiles](workloads.md).
