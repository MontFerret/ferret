# OWN.X2 • Resource lifetimes for Ferret v2

**Recommendation for maintainer review.** Keep ordinary values under Go's garbage collector. Let each producer say when it creates an independent duty to release something. End private work locally. Carry only published duties in one lazy execution scope that moves to the raw result. Reconstruct those mechanisms independently on the pre-December baseline if authorized.

This is a decision gate. No API, FQL behavior, production code, research artifact or implementation authorization changes here. The [current contract](../resource-ownership.md) remains in force.

## Why this boundary

Consider a transaction begun by FQL on an application database. Closing the database would break the application’s next query. Ending the transaction inside BEGIN would prevent the next statement from using it. Walking the result of `RETURN 7` would miss the transaction entirely. A separate rollback duty survives BEGIN and ends on explicit settlement, terminal failure or raw result disposal. A second connection observed the rollback in [Astra's SQLite experiment](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/providers.md). In contrast, the same investigation observed an HTTP body closed before the next FQL callback. Carrying it to result close would only increase pressure.

| Lifetime | Custodian | End |
| --- | --- | --- |
| Value graph, captures and aliases | Go, with unused VM roots cleared | Unreachable data is collectible |
| Application input or dependent view | Lender or bounded provider | Its documented lifetime or invalidation event |
| Temporary body, fresh traversal or unpublished destination | Creating operation | Last permitted local use, including exceptional exit |
| Published grant | Execution, then its independently disposable raw result | Authorized terminal release, failed execution or raw close |
| Encoded bytes | Detached output or debug content | Existing delivery contract |

Keep alpha.64's `context.Context` and ordinary value returns. Only acquiring producers opt into a separate typed control result. Their operations reserve before opening and publish before exposing a view. This also covers a getter or conversion that never passes through a native function. No automatic registration by value shape, implicit graph traversal, per-scalar permission or new FQL cleanup syntax.

## Review order

1. [Requirements](requirements.md) reconciles **44** items. **26 RETAIN**, **8 AMEND**, **5 REJECT**, **5 UNPROVEN**. Counts cover distinct requirements, mechanisms and empirical questions, separately from test counts.
2. [Contract](contract.md) specifies authority, lifecycle transitions, author examples, producer coverage, failures and delivery.
3. [Decisions](decisions.md) isolates nine approval topics. The most consequential changes concern the producer API, pre-open refusal, released raw adoption methods, traversal defaults, cleanup order and the timing of secondary diagnostics.
4. [Reconstruction](reconstruction.md) separates baseline tracking removal from later replacement of December machinery. It links all 38 Fable failures and the seven overlapping Astra tests, records two targeted replays and sets qualification gates.

## What the measurements support

| Matched comparison | Observation | Use and limitation |
| --- | --- | --- |
| [Fable I0 and RC](https://github.com/MontFerret/ferret/blob/a2a0860cea0aec1d92f0e7b704aba87663e0bdd6/docs/maintainers/architecture/own-x1/reconstruction.md), ten interleaved rounds | Across 20 resource-free workloads the geometric mean of RC execution time fell 9.2% relative to I0. I0 versus itself differed by 0.0%. RC passed 147/149 ordinary and 82/83 debug cleanup scenarios. | Removing tracking is promising. The remaining self-iterator defect, 38 suite failures and excluded tests rule out direct adoption. |
| [Astra main and teardown](https://github.com/MontFerret/ferret/blob/6d933b9d9e317ec254e50341006ac656678b4f6b/docs/maintainers/architecture/own-x1/experiments.md), 128 fixed calls | 7,763.5 → 8,996.5 ns/op, +1,152 B and nine allocations. | Whole revisions with different diagnostic guarantees. This cannot price Go context forwarding in isolation. |
| [A.1 conditional producer](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/performance.md), 128 calls | With one open, eager permissions (B), first-use B and returned operations (C) used 803, 296 and 168 allocations. At 128 opens eager B and C both used 2,073. C's lifted ordinary fixed path cost +5.3% paired versus plain in a separate comparison. | Defer acquisition work on sparse paths. Measure a real opt-in registry before choosing an ABI. No candidate passed all selected contracts. |
| [A.1 pressure](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/performance.md) | 100,000 caught failures produced the same FQL answers with zero or 99,968 refusals depending on private versus published lifetime at limit 32. | Count starts, refusals and release timing. This does not choose a production limit. |
| [2.7i.3b](https://github.com/MontFerret/ferret/blob/7c55ff6e88a837d1c81d235ecfb587c65c23dd71/docs/maintainers/architecture/resource-ownership-2.7i.3b/README.md) and [A.1 heap](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/heap.md) | In the former, holding 32,768 consulted contexts retained 38.28 MB batched versus 2.63 MB for independent two-word views. In the latter, retaining only an expired B/C scope could pin an 8 MiB parent. | Separate experiments. Shrinking a handle does not prove bounded reachability. Test detachment while other goroutines may still be reading the parent. |

The live browser study counted independent page targets. It did not establish remote object bounds or leases on one shared page. The full mixed registry, control-flow coverage, operational limits and downstream costs remain unqualified. Do not combine timing ratios across studies.

## Evidence map

Revisions below are immutable links. The two X1 studies share a directory name in different trees. No research directory has been merged or copied.

| Source | Pinned use |
| --- | --- |
| [Released alpha.64](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/runtime/function.go) · `e4873042` | Public SDK and module-author compatibility. The SDK and runtime function declarations are unchanged through the engineering baseline. |
| [Pre-December baseline](https://github.com/MontFerret/ferret/blob/e11ab2346763e0e873b0bea35af2b45122571aee/pkg/vm/result.go) · `e11ab234` | Reconstruction start, already containing ownership machinery. Distinct from R1's historical 8a2f8ac0 and Astra's March control. |
| [Contemporary main](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/docs/maintainers/architecture/resource-ownership-qualification.md) · `6c656a22` | [Audit](../resource-ownership-review.md), December contract and staged qualification. Production VM still uses legacy tracking and reject-only managed admission. |
| [Published 2.7i](https://github.com/MontFerret/ferret/blob/8a328d479cdc6884420767fca009d9ba7d6b99c0/docs/maintainers/architecture/resource-ownership-qualification.md) · `8a328d47` | Fault isolation, later successful-callback handling and retention. Read with [2.7i.3a](https://github.com/MontFerret/ferret/blob/59d7a1d2d2cb6306e282d26314477942fdf95dbc/docs/maintainers/architecture/invocation-context-lifecycle-investigation.md) and [2.7i.3b](https://github.com/MontFerret/ferret/blob/7c55ff6e88a837d1c81d235ecfb587c65c23dd71/docs/maintainers/architecture/resource-ownership-2.7i.3b/cost-decomposition.md). These are separate branch observations. |
| [R1](https://github.com/MontFerret/ferret/blob/482ad50ece40f88bdee05464ab8c558da8d5ab34/docs/maintainers/architecture/own-r1/README.md) · [R2](https://github.com/MontFerret/ferret/blob/5a8dfc495ea74318ef91d1c010616d158b96676e/docs/maintainers/architecture/own-r2/README.md) · [R3](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3/README.md) | Historical replay, comparative evidence and D1–D10. [R3a](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3a/README.md) and [R3b.1](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3b/return-abi.md) refine the host interface. |
| [#1189 R3c](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c/README.md) · `dbd33875` | Producer coverage, bypass controls and provider confinement. |
| [#1190 Astra X1](https://github.com/MontFerret/ferret/blob/6d933b9d9e317ec254e50341006ac656678b4f6b/docs/maintainers/architecture/own-x1/README.md) · `6d933b9d` | Lifetimes, legacy behavior, permissions and cost comparisons. |
| [#1191 Astra X1-A.1](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/README.md) · `a85c9530` | Integrated candidates, real provider slices, traversal, failures and heap. |
| [#1192 Fable X1](https://github.com/MontFerret/ferret/blob/a2a0860cea0aec1d92f0e7b704aba87663e0bdd6/docs/maintainers/architecture/own-x1/README.md) · `a2a0860c` | Independent cleanup list, reconstruction, adverse results and fallback costs. |
| [Contrib SQLite](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/db/sqlite/core/transaction.go) · [CDP](https://github.com/MontFerret/contrib/blob/cc618dbf9eadf7afb92bfeee35d382f75c923342/modules/web/html/drivers/cdp/page_lifecycle.go) · `cc618dbf` | Provider contracts and deployment boundaries. |

At synthesis, GitHub main and the four research heads matched these pins. Main had ten first-parent changes since e11ab234, nine ownership changes through 7ddea064 and the unrelated [nonfinite JSON correction](https://github.com/MontFerret/ferret/pull/1187). The teardown and R3c branches diverged from main at 7ddea064. Recheck drift at every future integration. The only new executable evidence here is the [two-test replay](reconstruction.md#failure-register). No new benchmark campaign ran.
