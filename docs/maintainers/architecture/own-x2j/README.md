# OWN.X2j — HOLD

**Keep G as a research reference. Hold reconstruction on P until maintainers choose how existing authors and callers cross the ownership boundary.** Even a raw host-call slice would have to decide who owns returned closers, which callback can spend authority and where cleanup failures go.

The strongest counterexample is [cancellation of a compiled grouped wait](evidence/routes/stream-g.log). Two fresh subscriptions opened. After the read was canceled, G made **zero release attempts**, even after VM disposal. [P closed both once](evidence/routes/stream-p.log). A managed helper tested in isolation never ran on that dispatch path.

The largest [G/P time increase](cost.md) was **35.90%** on fixed raw execution, +45.15 ns and one allocation per query. The complete fixed session added 2.09%. Scanning 1,000 host groups added **47,580 B and 994 allocations** versus P. Against the scope-disabled control, the same scan took 17.48% longer. These are measurements of the generated trees on one host.

## First decision

Decide whether to add an ownership-aware entry point alongside P or require a versioned migration. Start with one host producer through raw result disposal. [P → G](api.md) removes 106 entries and changes 13 signatures across eight packages. Alpha.64 loses three result APIs. G also returns a cleanup fault alongside a failed callee where an existing public assertion excludes it. A private-only sketch could defer this choice but would not establish an end-to-end supported embedding. The first gate is an approved compatibility matrix and a testable outcome for each of the released, P-authored and G examples, including refusal, nested loans, successful handoff and failed conversion. Require the proposed slice to pass those physical checks without unapproved breaks before lifting this hold.

Also decide the loan and lease rules for providers, invocation versus operation lifetime, shutdown and reporting behavior, supported artifact forms, numeric headroom and whether any narrowly measured overhead is acceptable. No exception or breaking change is approved. The [register](register.md) separates those choices from implementation defects. The observed failures have possible local remedies or versioned migrations. No evidence forces incompatible required guarantees. The public counterexamples suffice for this decision despite the named gaps. A production change, provider release and OWN.X3 remain out of scope.

## Evidence

* [Full comparison](baseline.md) and [fixture migration](migration.md) · [341 original identities](evidence/migration/join/cases.tsv) · [full universe](evidence/migration/join/universe.tsv.gz) · [transitions](evidence/migration/join/changes.tsv). Full MG recovered 111, introduced 14 and still failed 242. Two J fixture patches recovered 17 more. The merge postcondition still fails after passing children.
* [Routes](routes.md) · [limits](limits.md) · [authors](api.md) · [provider source traces](providers.md) · [costs](cost.md) · [X2 decisions and 44 requirements](requirements.md).
* [Replay](replay.md) · [source hashes](evidence/baseline/sources.txt) · [time and stopping record](progress.md) · [review and verification](review.md).

P is [6c656a22](https://github.com/MontFerret/ferret/commit/6c656a22056df37da4103596ba31510b4801c0f6), matching the brief, including #1187. G, MG and NG are separate generated references from [X2g](https://github.com/MontFerret/ferret/tree/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g). J is a fixture-only copy of MG. [X2i](https://github.com/MontFerret/ferret/tree/ae9e710fedf25bc2de03c24b7aed71760312bb61/docs/maintainers/architecture/own-x2i) stays sealed and C deferred. This PR changes research material only.
