# OWN.X2k · Who releases a host resource?

**For maintainer decision. Keep reconstruction on hold.** A host producer registers a fresh resource with the execution before exposing it. On success the raw result inherits all outstanding duties and the remaining capacity for one optional conversion. A caller lending a value remains responsible for its release.

This research follows the [first decision in X2j](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/README.md). The [current runtime](../runtime.md#resource-ownership) and [Beta specification](../resource-ownership.md) remain unchanged. **K** is a proposal with no build.

## Decisions for maintainers

| Decision | Current rule or observation | Working proposal and consequence | Evidence and rejection test |
|---|---|---|---|
| K1 · Authoring | Alpha accepts ordinary Go functions. P requires `runtime.CallContext` and rejects production acquisition. | Restore one `context.Context` protocol for callbacks, binders and capabilities. Producers ask the SDK for admission when opening. Version the producer and result migration. | [The ordinary partner](compatibility.md#first-slice-examples) must return 42 unchanged. The migrated producer must open exactly once. |
| K2 · Authority | Beta revokes each invocation. G lets a saved root spend during the same execution. | Prefer **execution-scoped** root authority. This amends Beta and leaves callback attribution to authors. Keep strict invocation as an alternative. | [One-slot test](contract.md#authority-and-commit) must let saved A open during B, refuse B before open and refuse A after seal. |
| K3 · Lifetime | P accepts void adoption and successful conversion extras. G uses checked transfers. | Keep one finite account through handoff. Admission precedes exposure. A failed conversion consumes the attempt and leaves accepted work with the result. | [Transfer and conversion](compatibility.md#released-result-changes) must leave a refused exclusive offer with its source. [Disposal](cleanup.md#detached-result-disposal) must attempt C, B, A once with both errors intact. |
| K4 · Faults | P excludes drain errors from failed Run. Beta joins them. | **Join primary first**, then independent terminal cleanup failures in attempt order. Report unassigned cleanup promptly. Split stays available for primary-only callers. | [Four policies](cleanup.md#executable-comparison) must distinguish one successful call returning 7 from a retry returning 9. On failed Run both causes must match, with no replay. |

Decide K1 and K2 separately. A typed producer can signal intent without determining when authority expires. No cutover, resource default, performance exception or implementation is approved here.

## What the comparisons establish

* [Four-policy observations](observations.txt) cover 44 cases. Promoting private cleanup retried successful work. Exact deferral held 1,024 faults with one live duty at a time. Both prompt policies preserved success. On failed execution, join exposed cleanup through the returned error and split used the reporter.
* [Three-closer observations](disposal.txt) cover independent entries on real detached results. P preserves the panic but drains in insertion order. G reverses the order but loses panic identity and lacks the public typed error. Both finish all three actions. [Proposal mismatches and controls](cleanup.md#detached-result-disposal) are recorded separately.
* The policy host attaches an isolated owner. The disposal test registers actions after handoff. Neither proves automatic VM admission, opaque publication, integrated conversion or installed reporting. [First implementation boundary and rejection tests](contract.md#what-would-lift-the-hold).

## Evidence boundary

[Released alpha.64](https://github.com/MontFerret/ferret/tree/e48730424a7c1466c81b4fb34c826180b9c65be3) · [P at 6c656a22](https://github.com/MontFerret/ferret/commit/6c656a22056df37da4103596ba31510b4801c0f6) · [G from X2g](https://github.com/MontFerret/ferret/blob/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g/architecture.md) · [Frozen source hashes](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/baseline/sources.txt) · [Reproduction and review](verification.md)

[X2's nine decisions](https://github.com/MontFerret/ferret/blob/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2/decisions.md), [X2j's 44 requirements](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/requirements.md) and [liabilities](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/register.md) remain open where indicated. The [migration record](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/migration/join.log) retains 339 failing identities on G, 242 after full fixture migration and 225 after two further fixture patches, including parents. [X2h](https://github.com/MontFerret/ferret/blob/b7e5061206fdb59411c6bc999dab73a7ece15075/docs/maintainers/architecture/own-x2h/README.md) retained G. [X2i](https://github.com/MontFerret/ferret/blob/ae9e710fedf25bc2de03c24b7aed71760312bb61/docs/maintainers/architecture/own-x2i/README.md) remains sealed, C deferred. Only the pinned export and focused comparisons are revisited here.
