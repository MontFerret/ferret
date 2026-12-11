# OWN.R1 · Clean-sheet resource management for Ferret

Ferret needs to know **which release it accepted, who can still use the resource, and where the release outcome goes**. The historical VM could observe a register write and whether a value implemented Close. Neither observation told it whether a host had granted a fresh resource or lent an existing one. Grouping could therefore lose three acquisitions while returning the right FQL value. Encoding could return the right bytes while closing a caller's loan.

Carry three candidates into OWN.R3. Execution custody with detached results (A) models conservative custody for native FQL and opaque writes. Explicit producer grants (B) model handoff at known host boundaries, with an early acceptance path needed for fresh acquisitions before a materializer can error or panic. Provider-issued leases (C) model independently disposable interests in a shared backend, with one budget slot per managed lease. Extending lease tracking to every container introduces observable copy, cycle and host-cooperation requirements without resolving producer provenance. A combination of producer grants, execution custody for opaque escape, and local private cleanup remains a comparison option.

Decide separately when acquisition authority ends, whether a retained context must report late diagnostics through its original reporter, and when the receiver must deliver each cleanup error. A managed cap bounds outstanding acquisitions by rejecting work. It leaves retained diagnostic capabilities and undelivered errors outside that bound. Prompt reclamation of discarded handles is a separate lifetime requirement.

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

The original replay reproduced **195 passes and 80 expected failures**. Some passing tests assert a defect, including closing the caller's loan after an identity callback. Independent performance observations reproduced the paired regression and the isolated callback's zero incremental allocation. The isolated CPU ratio varied from **2.17× submitted to approximately 1.09×** in the independent alternating run. A closed raw result held after 16,384 registrations retained **1,606,240 bytes** above the initial heap. [Performance and provenance](performance.md)

The OWN.R1a [focused checks](reproduction.md#ownr1a-focused-checks) distinguish staged detached admission at the integration base from late attribution and deferred delivery on the unmerged teardown branch. The latter delivered 256 cleanup error occurrences on first result close after all private release attempts had finished and the operation returned scalar `42`.

This research bundle changes maintainer documentation and opt-in local experiments. It supplies hypotheses, negative cases and evidence for synthesis. Final architecture, API migration and Beta acceptance remain maintainer decisions.
