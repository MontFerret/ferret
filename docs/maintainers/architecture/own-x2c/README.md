# OWN.X2c · Can ordinary Go contexts carry Ferret resource authority?

**REJECT the measured designs as complete replacements under the stated cost targets.** Keep the execution context and producer-side reservation as the strongest simplification to [OWN.X2](https://github.com/MontFerret/ferret/tree/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2). The API experiment works. The general traversal and construction experiment still imposes ownership work on calls that acquire nothing. No production contract, FQL behavior or acceptance decision changes here.

A database getter and a third-party catalog can both open a live resource using their existing methods. A single context carries admission through their callers. [The external module](external/custom_fixture_test.go) also returns a borrowed application closer without registering it. It needs no Ferret counterpart, classification or VM dispatch change.

Now consider `COUNT(x)`. Only `x.Iterate` knows whether this particular traversal will open a cursor. Only the consumer knows when iteration stops early. A fresh cursor needs both facts. The execution alone ends too late. A scope around traversal supplies the missing end, but creating it before calling an unknown implementation costs **168 B and three allocations even on an ordinary scan**. A success-only destination boundary adds **232 B and five allocations** on an in-memory reversal. Both costs repeat. This is the deciding conflict in these prototypes. It is not an impossibility proof for every Go representation.

## Decision by candidate

| Candidate | What works | Limit |
| --- | --- | --- |
| A · execution | Ordinary signatures, explicit publication, finite admission, fresh result authority. No marginal ownership bookkeeping in direct scalar or getter dispatch. | A saved reference can spend during another callback in the same active execution. A producer alone cannot delimit a caller's later traversal or population. |
| B · execution plus explicit operations | Preferred lifetime model. Coarse operations protect cursors, subscription groups, destinations and rollback without wrapping every method or row. | A generic consumer cannot wait until after a hidden open to install a private boundary. Guarding all ambiguous calls fails the zero-acquisition target. |
| C · strict callback | The [distinct child control](lab/authority_test.go) rejects the old callback context. | Even a lazy lookup against a shared reference has no evidence of which invocation supplied it. A fresh child on each call restores per-call work. No new viable strict representation emerged. |

**Strict callback expiry is unnecessary for a cooperative execution budget.** It is necessary for a promise that one callback can never spend a later callback's capacity in the same execution. Those are different product contracts. Keep strict expiry at operation exit, execution sealing and conversion exit. Choosing the broader execution lifetime requires approval, even if its measured cost improves.

[Measurements](performance.md) also require review of short runs. One fixed host call rose from 195.05 to 448.40 ns with the experimental wrapper. Costs included a separate result object. The extra bytes and allocations stayed constant. The total latency gap did not. No fixed-cost exception is assumed. The rejection above rests on repeated ordinary-path costs independently of that question.

## Proposed changes to X2 for review

| Decision and requirement rows | Proposed disposition |
| --- | --- |
| X2.2, rows 12–16 | Retain alpha.64 native functions, capabilities and SDK bindings as the compatibility target. Prefer one cooperating acquisition helper over typed producer families where execution publication suffices. Decide whether a saved execution reference may spend until sealing. |
| X2.3–4, rows 07–09 and 17–22 | Keep pre-open refusal, explicit release rights and independent leases. Add quiescence through dependent rollback before disposing parents or handing off custody. Retain charges until release finishes. Do not select a production cap here. |
| X2.5, rows 23–28 | Evaluate explicit producer registration in a consumer scope in place of cursor, subscription and destination declarations. Require an answer to the empty-scope cost and migrate legacy close sites before adopting it. No implicit fresh subscription based on method name. |
| X2.6–8, rows 29–38 | Preserve one-shot conversion, error channels, primary outcomes and originating diagnostics. A captured conversion context works with the released materializer. Void adoption and arbitrary closer lists still cannot report checked refusal. Decide their migration separately. |
| X2.9, rows 39–43 | Keep the 5% ordinary workload review trigger. Require explicit approval for any fixed-cost exception. Leave integrated performance, control-flow coverage and provider limits open. |

X2's typed requests convey the decision to acquire before a consumer starts managed work. They can avoid an empty guard but require every relevant caller and producer to agree on a second route. Context removes that obligation for unknown interfaces and supports publication before a setter fails. It cannot tell a consumer ahead of time which opaque method will need private cleanup. X2 is a design control with no matched implementation in this study. There is no cross-study speed ranking.

Read the [contract](contract.md), [capability and counterexample matrix](qualification.md), and [evidence and replay](performance.md). The frozen [Beta specification](../resource-ownership.md) and current runtime remain untouched. No reconstruction or cutover is authorized.
