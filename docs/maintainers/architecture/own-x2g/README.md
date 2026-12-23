# OWN.X2g — Reduce fixed execution and empty-scope costs

**Recommend retaining both stages in the research candidate.** The fixed path
is faster and the general child takes less space. Automatic scopes still
cost one allocation each, with a material residual premium. Production
integration and policy and cost acceptance remain open.

This isolated module derives disposable exports from
[OWN.X2f at bf7fc3f](https://github.com/MontFerret/ferret/tree/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f).
X is that corrected reference, R adds the admission change and G adds the
layout change. All comparisons below use fresh paired measurements on one
Apple M2 Max with Go 1.27.4.

| Question | Result |
| --- | --- |
| How does empty handoff stay safe? | First admission and empty sealing compete on one state word. Resumed roots start active. The locked path still joins pending work. Results keep their policy and custody. Expired authorities are never recycled. [Transitions and stage record](architecture.md) |
| Fixed cost | Constant VM execution including disposal fell by 10.50 ns (6.77%) with 112 B and two allocations unchanged. R alone removed 10 ns. [Paired results](performance.md) |
| Recurring cost | Scan, borrowed COUNT and host REVERSE each saved 16 B. Whole-operation medians improved by 0.61, 1.10 and 2.94 ns respectively. Smaller apparent scope premiums include a reproducible 7.60% slowdown in the borrowed control. CPU attribution is limited. [Investigation](performance.md#control-investigation) |
| Other paths | Nested traversal saved 256 B. Acquired cursors and destinations saved 16 B each. Lazy 128 slowed 3.77% in the paired median. Reused and fresh JSON sessions improved by 0.88% and 0.53%. [Guardrails](performance.md#guardrails-and-acquired-paths) |
| Remaining limits | 49 focused tests passed on G. Compiled exports matched X. The broader run retained 87 failing top-level tests and 293 failed leaves with matching diagnostics. The separate migrated selection passed 19 tests with one inherited skipped leaf. [Qualification](qualification.md) |

The [X2f contract](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/architecture.md)
and its declared routes remain the boundary of these claims. No SDK or FQL
change, production approval, budget exception, broader migration, merge or
OWN.X3 follows from these measurements.

[Replay](replay.md) · [Review](review.md) · [Source hashes](evidence/sources.txt) · [Raw samples](evidence/samples.txt) · [Paired tables](evidence/summary.tsv)
