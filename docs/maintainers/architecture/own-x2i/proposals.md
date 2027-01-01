# One shortlist after the survey

[The survey](survey.md) points to two specific costs, the 48 B ordinary helper and activation of 1,000 private nodes with peak one duty. Ranking favors the recurring application cost and then the most direct measurable saving. All proposals start independently from the same G. No combination or retune is eligible. Both reserved inputs stay out of all screens, including build-time timing.

## 1. Compact direct parent — lower allocation

- **Problem and mechanism.** G stores forwarding parent, root and structural parent separately even when an exact incoming root supplies all three. Store a single immutable parent interface in the boundary. A direct root supplies its own authority. Other cases carry the original context and once-resolved structural handle in a forwarding object, co-allocated for Open. Preserve the existing lookup and admission protocol.
- **Prediction.** On App/scan1000 (primary) and App/borrow1000 (second), a 32 B scope saves 16,000 B, at least 10% of each query. Require the same 10% total-byte reduction on App/heldShort. Falsify with the layout, entry and wrapper checks, then the measured byte deltas. No reliance on a CPU gain.
- **Cost.** One parent indirection, a representation adapter for white-box assertions, larger wrapped helpers and possible extra storage for structurally nested VM entries. Check forwarding, child order and the embedded carrier. Disclose these costs even if the direct case improves.

## 2. Single spare private node — lower allocation

- **Problem and mechanism.** G links a fresh bookkeeping node per activation. Keep at most one detached internal node on its account under the existing root lock, discard it on handoff. Exposed scopes and grants are never reused. This targets the 1,000 activations on App/lazy1000 with one live duty.
- **Prediction.** Remove the recurring node allocation after the first, 999 fewer objects and about 48 KB less on App/lazy1000. Require at least 10% fewer allocations there. The second shape Cursor/lazy8 has one activation and should stay neutral, so a primary-only win can be viable. On App/heldProjects require the same elimination of repeated allocations for serial activations (one fresh node for 256 activations). Count fresh nodes independently. Falsify first with a joining-drain, sibling isolation and detached-payload witness.
- **Cost.** An account field, a branch on activation and drain, and an explicit rule for when storage may be reused. Reject if a linked node, authority, wait dependency or retained payload could cross into another lifetime.

## 3. Coalesce identical pending paths — faster queries

- **Problem and mechanism.** The lazy case takes a saved and a current authority. Keep both lookups and cancellation chains. When internal handles are equal, count that one path only once for activation, liveness and pending work. Keep distinct paths unchanged. No comparison of provider contexts.
- **Prediction.** At least 5% less elapsed time on App/lazy1000 and Cursor/lazy8. App/heldProjects must show a consistent improvement. Falsify first with a same-scope wrapped read, cancellation and terminal-join witness, then paired latency. The benefit must survive the unchanged provider calls.
- **Cost.** One equality branch and a proof obligation that no party observes multiplicity within the same admission. Fewer bookkeeping visits alone cannot justify adoption.

## Frozen rules

Each screen uses the named pair plus App/fixed, App/native1000, Cursor/lazy128 and App/lazy1000 for proposal 1 or App/scan1000 for proposals 2 and 3. Compare G, trial C and the same C executable again over 16 paired 30 ms rounds. Protected rows are these six and both holdouts at confirmation. The two holdouts exercise the direct helper and the mixed, private and embedded routes. The long lazy cursor stays protected for all three.

- For the memory route, require both invocations to meet the stated allocation benefit on the decision and reserved rows. Measure reductions against G's per-query median. For every protected row require paired latency p75 ≤ +3% for both invocations. During screening apply the tests to screened rows only. Also inspect cumulative allocation, sampled live heap, post-disposal retention and lifetime costs.
- For speed, require both invocations at least 5% faster in paired median with at least 12 of 16 faster pairs on the primary. Use the same threshold on the second shape for a decisive screen. Require negative paired medians and at least 12 faster pairs in both invocations on the designated holdout at confirmation.
- A ≥5% paired median slowdown with at least 12 slower rounds in **each** invocation on any complete application or inherited row blocks recommendation. Report lesser consistent losses and material control drift. A stress-only or microbenchmark-only win cannot qualify. Reject correctness failures, unjustified complexity, unexplained cost shifts or new policy requirements. A decisive screen requires both shapes to qualify and no evident downside. A clear qualifying benefit on one shape alone without material downside is viable. Otherwise record a miss. Stop at the first decisive screen, two consecutive misses, three spent attempts or the time cutoff.
- Remove dominated choices. Prefer the smallest justified change on the observed bottleneck, keep G on a tie. Select once, never promote a runner-up. If selected, qualify before a single 16 × 150 ms confirmation. Only if exactly one decision-changing row remains ambiguous because the invocations disagree on a latency gate, with no independent blocker, reserve a single 16 × 600 ms follow-up on that row using the same binaries. Report both sets separately. A sustained contradiction or unresolved control confound is inconclusive. No remeasurement to erase a clear failure.
