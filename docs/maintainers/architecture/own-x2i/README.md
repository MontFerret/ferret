# OWN.X2i · Ownership costs in complete queries

**INCONCLUSIVE.** G remains the reference. The finalist reduced allocation in real FQL executions, but the campaign could not establish the required latency equivalence on two protected queries.

## What matters

The [baseline survey](survey.md) found little difference at one large scan. At 1,000 short scans over the same 10,000 useful items, G took 23.15 µs more per query (+16.74%) and allocated 1,000 more objects than its scopes-disabled control. This comparison includes the whole effect of the switch. It cannot isolate fixed root cost.

The [first trial](design.md) shrank a direct scope but increased a wrapped helper from 48 to 64 B. It failed the layout check. The [sole finalist C](trials/2/trial.patch) keeps one empty internal node on the account between serial acquisitions. It leaves ordinary helper costs intact, adds an 8 B pointer and can retain one idle 48 B node until handoff.

| Complete query | Allocations G → C | Bytes saved per query | Paired median time change, C and duplicate |
|---|---:|---:|---:|
| 1,000 lazy cursors | 7,780 → 6,781 (−12.84%) | 47,955 | +0.01% and −1.02% |
| Reserved mixed query | 5,060 → 4,805 (−5.04%) | 12,240 | +0.21% and −0.82% |

The [single confirmation](results.md) matched both predicted savings. On the native query, C's paired latency p75 was +4.20%. On the reserved short scan, the duplicate's was +3.23%. Each exceeded the +3% ceiling in one invocation. Both invocations were slower on the short scan in 13 of 16 pairs. Neither row activates an account. The cause remains unresolved, and a one-row follow-up could not settle both disagreements.

[Qualification](qualification.md) found no new failures against G. The existing 293 failing broader leaves and 190 generated vet diagnostics remain. No production code, FQL, author obligations or public APIs changed.

## Suggested next action

Keep G as the ownership reference under the current contract.

[Workloads](workloads.md) · [Proposals](proposals.md) · [Attempt ledger](progress.md) · [Frozen criteria](confirmation.md) · [Reviews](review.md) · [Replay](replay.md) · [Raw confirmation](evidence/confirmation/samples.txt) · [Full results](evidence/confirmation/summary.tsv)
