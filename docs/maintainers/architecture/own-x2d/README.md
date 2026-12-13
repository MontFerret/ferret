# OWN.X2d · Minimal context architecture

**REJECT the measured implementation under the current performance policy.** Keep the explicit custody protocol and exact attribution findings for maintainer review. This is a bounded experiment. It changes no production package or FQL syntax.

The [alpha.64 comparison](experiments/evidence/api.txt) preserved ordinary functions, capability signatures, runtime method sets and SDK registration. The only removals are the three authorized result ownership APIs. [Replacement and migration](contract.md#raw-result-migration) use explicit acquisition during materialization and checked transfer of a canonical claim. Refusal leaves custody unchanged. Public names and semantics still require maintainer approval.

The decisive cost recurs even when producers open nothing. In [16 shorter paired rounds](experiments/evidence/private-summary.txt) against the stripped build with execution authority but no private guards, managed COUNT scans added **54.8 ns (+73.6%)** and in-memory REVERSE added **61.7 ns (+66.8%)**. Both added **80 bytes and one allocation** and were slower in every round. In the broad campaign B4 added one fixed allocation per constant VM execution and its median time rose from 177.5 to 287.9 ns versus B0. Broad latency varied substantially, including on the duplicate baseline. No general end-to-end speedup or slowdown is established.

The correctness result is narrower. Cooperating producers passed the [focused checks](qualification.md#counterexamples), including a blocked rollback at handoff, cancellation under a nested scope, a borrowed self-iterator, independent leases, prompt destination rollback and first acquisition during conversion after VM reuse. B0 passed the selected existing suite. **B4 failed 416 leaf cases across 11 packages.** The [manifest](experiments/evidence/regressions.txt) separates unmigrated producers and obsolete tracker expectations from visible unsupported paths such as debugger entry, stream shutdown and an escaping iterator in handwritten bytecode. A green focused suite does not qualify those paths.

The outstanding choice is narrow. An operation that might acquire lazily needs an exact expiring identity even when no resource opens. The tested VM wrapper can share an allocation with its guard. Generic consumers still allocate and settle that identity on every managed operation. Accepting a recurring cost requires a new maintainer decision. The evidence gives no basis to relax concurrency, substitute a sequence window or start production reconstruction.

## Reading order

1. [Architecture](architecture.md) explains execution, admission, handoff, settlement and what tracking was removed.
2. [Contract](contract.md) gives author examples and raw result migration.
3. [Exact scopes](scopes.md) compares the three representations and their exit rules.
4. [Performance](performance.md) separates fixed costs, dispatch, traversal, legacy tracking and net cost.
5. [Qualification](qualification.md) records all builds, changed assertions, review and exclusions.
6. [Decisions](decisions.md) maps the findings to OWN.X2. [Experiments](experiments/README.md) contains replay instructions and evidence.

## Frozen inputs

[All nine pins](experiments/pins.tsv) are checked by the generator. The [released oracle](https://github.com/MontFerret/ferret/tree/e48730424a7c1466c81b4fb34c826180b9c65be3), [reconstruction baseline](https://github.com/MontFerret/ferret/tree/e11ab2346763e0e873b0bea35af2b45122571aee) and [policy main](https://github.com/MontFerret/ferret/tree/6c656a22056df37da4103596ba31510b4801c0f6) serve different roles. Start with [OWN.X2](https://github.com/MontFerret/ferret/tree/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2). [Astra](https://github.com/MontFerret/ferret/tree/28b435d20e949083ca788b8cbdfd6c7b8ae15e5c/docs/maintainers/architecture/own-x2c) and [Fable](https://github.com/MontFerret/ferret/tree/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c) remain independent. The earlier [reconstruction](https://github.com/MontFerret/ferret/tree/a2a0860cea0aec1d92f0e7b704aba87663e0bdd6/docs/maintainers/architecture/own-x1), [lifetime requirements](https://github.com/MontFerret/ferret/tree/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1) and [provider analysis](https://github.com/MontFerret/ferret/tree/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c) inform the exclusions.

No hosted qualification or OWN.X3 work is part of this record.
