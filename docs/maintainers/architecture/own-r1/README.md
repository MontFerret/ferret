# OWN.R1 · Clean-sheet resource management for Ferret

Ferret needs to know **which release it accepted, who can still use the resource, and where the release outcome goes**. The historical VM could observe a register write and whether a value implemented Close. Neither observation told it whether a host had granted a fresh resource or lent an existing one. Grouping could therefore lose three acquisitions while returning the right FQL value. Encoding could return the right bytes while closing a caller's loan.

**Recommendation for OWN.R3.** Carry forward execution custody with detached results (A) as the reference for native FQL and opaque writes. Compare explicit producer grants (B) as the interface at the host boundary. It is worth testing a combination in which a callback returns its fresh grants, the execution holds those that cross unknown FQL storage, and private cursors and factory rollbacks remain local. Keep provider-issued leases (C) available for a concrete requirement to share one physical resource across independently disposable results. Extending reference counting to every container introduces observable copy, cycle and host-cooperation requirements without resolving producer provenance.

There are two decisions with direct performance consequences. If every retained callback context must lose admission at the instant of return, an execution-wide capability is insufficient. If a scalar result must release all discarded handles promptly, handing it every outstanding acquisition is insufficient. Decide the required lifetime in each case before comparing CPU scores. A managed admission cap bounds outstanding grants by rejecting work. That is a product decision with visible query outcomes.

## Evidence and reading order

| Question | Record |
| --- | --- |
| What failed before the ownership initiative? | [Baseline, owning code, and the 15 confirmed defects](history.md) |
| Which guarantees are intrinsic, public, or design-dependent? | [Requirements, mechanisms, and lifetime analysis](requirements.md) |
| What would each implementation do with a loan, a hidden child or a cleanup fault? | [Three candidates, 15 × 3 coverage matrix, and adversarial cases](alternatives.md) |
| Which exact historical assertions should be preserved, reversed or reconsidered? | [275 named replay leaves with original outcomes and semantic oracles](evidence/replay.tsv) |
| What was measured at the historical revision? | [CPU, allocations, physical handles and retained heap](performance.md) |
| How can a reviewer reproduce or challenge these results? | [Provenance, commands, local validation and limitations](reproduction.md) |
| What can OWN.R3 decide from this evidence? | [Decision register and synthesis handoff](decisions.md) |

A fresh replay reproduced **195 passes and 80 expected failures**. Some passing tests assert a defect, such as closing a borrowed parameter while encoding. The resource-free 64-call historical benchmark measured **1,179 ns, 24 B and one allocation per sequence**. A conditional 128-call workload peaked at **0, 16 or 128 live handles** as acquisition frequency changed. An empty raw result held after closing 16,384 entries still retained about **1.53 MiB** above the initial heap. In the isolated callback model both 64-call paths allocated zero bytes, while conditional-grant dispatch took 496 ns against 228.5 ns for the scalar control. Resource safety, prompt reclamation, CPU, allocation traffic and closed-object retention need separate oracles.

This research bundle changes maintainer documentation and opt-in local experiments. It supplies hypotheses, negative cases and evidence for synthesis. Final architecture, API migration and Beta acceptance remain maintainer decisions.
