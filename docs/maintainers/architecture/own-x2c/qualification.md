# Compatibility and executable witnesses

[Recommendation](README.md) · [Protocol](contract.md) · [Replay](performance.md#replay)

The [nine inputs and tree comparisons](evidence/inputs.txt) pin the evidence. The [alpha.64 native ABI](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/runtime/function.go) is the compatibility oracle. Runtime, SDK, encoding and stdlib tree IDs and the host dispatcher and raw result blobs match the engineering baseline. [Main](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/docs/maintainers/architecture/runtime.md) already has staged declarations unavailable in alpha.64.

## Overlay on the [R3c inventory](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c/inventory.md)

| Released route | Executed observation and migration |
| --- | --- |
| [Native functions and SDK](lab/dispatch_test.go) | Unchanged Bind0–4 and Bind, Func, RegisterFunctions and overload dispatch through FQL. Ordinary producers return data. Conditional producers add the helper only in the fresh branch. |
| [Get, Lookup, At, LookupAt](lab/capabilities_test.go) | The same receiver lends and independently opens. Missing, present None and failure remain distinct. No repeat read to discover custody. A nested open at capacity never enters. |
| [Iterable and Iterator](lab/provider_test.go) | Identical cursor type can be loaned or opened privately. The [consumer](lab/capabilities_test.go) uses ForEachIter inside a scope. Fresh cursor closes once by exit, loan zero. Key and value grants survive separately. EOF joined with a fault remains a failure. Unstable buffers still need copying. |
| [Queryable](lab/provider_test.go) | Query plus nested DefaultQueryOne publishes both backing views. QueryCount fails at capacity. This producer retains even a count-only published list. Specialized private consumption is required to shorten it. Exhaustive modifier and fan-out coverage remains open. |
| [Factory, Cloneable and mutation](lab/capabilities_test.go) | Real REVERSE calls New, At and Append. A staged external destination rolls back on At failure and publishes on success. CloneOrCopy obtains independent backing. A partially successful Set publishes before writing, then fails or panics. Neither path revokes the escaped view. |
| [Observable and Stream](lab/stream_test.go) | Concurrent Subscribe calls synchronize on startup. A borrowed stream remains live. A committed prefix drains after sibling failure. A successful factory returning after cancellation rolls back. Read borrows the subscription and joins before scope exit. These are Go group controls without the WAITFOR compiler. |
| [Codec and conversion](lab/output_test.go) | An actual EncodeBytes call returns a prefix with an error. An independent encoder panic follows the first acquisition on an empty result. Both duties survive until disposal. Run and conversion contexts expire independently. |
| [Other module](external/custom_test.go) | A separate Go module defines [catalog.Resolve](external/custom_fixture_test.go), derives a child context and calls through Bind1. The loan stays free and usable at capacity. A second open is refused. Neither the VM nor the library references catalog. |

`LENGTH(@source)` is a real [VM instruction](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/vm/vm.go#L1408-L1422) that calls Length directly. [Two runs](lab/output_test.go) publish independent provider leases even though the returned roots are integers. Existing measured COUNT bypasses traversal. Scan COUNT can use an iterator view exposing only Next in [TestRealCount](lab/probe_test.go). ToList and ToMap run inside consumer scopes. All other control-flow examples here use isolated Go calls. No claim about every optimized FQL path follows.

### The alpha traversal conflict

[Iterable](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/runtime/iterator.go) exposes Iterate and Iterator exposes Next. [Observable](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/runtime/observable.go) exposes Subscribe. Stream includes Close. None declares who owns the cursor or subscription. CursorProvider, CursorForwarder, StreamProvider and managed destination declarations cannot be assumed.

`TestCompoundAndLegacy` observes one unwanted close of a loan and **two** close attempts on an explicitly registered fresh closable cursor through released COUNT. These are expected negative controls. [Released list and map conversions](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/runtime/value_helpers.go#L283-L367) do not perform that close and use a broader EOF check. A thin view can hide Close from legacy COUNT. A general migration would remove heuristic closes from managed consumers, preserve existing returnable cleanup errors, and unwind exited traversal regions on all exits. Registration alone cannot change legacy consumers. [Astra's caught LIMIT and self-iterator examples](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/traversal.md) remain requirements.

Copy, String, Hash, Message.Value and context-free marshalers must borrow, copy data or settle bounded provider work internally. A channel producer needs a defined error and lifetime protocol before opening independent message backing. Error-erasing wrappers such as SafeClone cannot transparently promise refusal. No new interface is proposed to bypass these limits.

## Twelve counterexamples

Cells give expected contracts. The last column identifies the executable observation. A and B share the engine. C uses a distinct scope in the callback identity test. Other C entries are expectations using the common primitives, without a separate strict VM. A cannot use B's private helpers. A green negative control records a demonstrated failure of an alternative.

| # and situation | A | B | C | Executed check |
| --- | --- | --- | --- | --- |
| 1 · saved A during B | Spend | Run reference spends, ended scope refuses | Refuse | [RetainedDuringNextCall](lab/authority_test.go), [ScopedIdentityAndRevocation](lab/probe_test.go). A/B exhaust the next call's slot by design. |
| 2 · after reuse | Refuse | Refuse | Refuse | [LengthAndIndependentResults](lab/output_test.go) reuses the same VM. [CrossRunIsolationAndWorkers](lab/dependency_test.go) checks error ownership. |
| 3 · derivation | Root cancellation wins | Also scope cancellation | Also callback cancellation | [Propagation](lab/authority_test.go) covers all requested standard derivations, stripped intermediate cancellation, AfterFunc and replacement. |
| 4 · nested at limit | Refuse | Refuse | Refuse | [ReadsQueriesAndClone and CompoundAndLegacy](lab/capabilities_test.go) count factory starts. |
| 5 · application loan | Leave open | Leave open | Leave open | [Custom](external/custom_test.go) checks before and after disposal. |
| 6 · cursors | No caller-private region | Fresh once, loan zero | Also needs traversal region | [Traversal](lab/capabilities_test.go) covers exhaustion, stop, fault, mixed EOF, cancellation and panic. Unscoped Private declines before entry. |
| 7 · setter failure | Preserve | Preserve | Preserve | [Setter](lab/capabilities_test.go) checks continued usability, pressure and disposal on error and panic. |
| 8 · overlapping results | Isolate | Isolate | Isolate | [LengthAndIndependentResults](lab/output_test.go) closes in both orders. Survivor still reads, one final backend close. |
| 9 · late conversion | New boundary | New boundary | New boundary | [Output tests](lab/output_test.go) check inherited charges, panic, reentry and repeated conversion. |
| 10 · pending child | Wait at exit | Wait also at scope exit | Wait also at callback exit | [PendingDependent](lab/dependency_test.go) checks busy early release and blocked rollback. The charge-only control loses its parent. |
| 11 · retained parent | Full context retains | Detached link releases | Detached link releases | [Retention](lab/heap_test.go) distinguishes caller storage from stale resource metadata. |
| 12 · unknown interface | Admit | Admit | Admit through issued context | [External fixture](external/custom_fixture_test.go) calls the same helper after third-party derivation. |

[Canonical transfer, competing claims and churn](lab/authority_test.go), [early settlement, fault order and construction detachment](lab/probe_test.go) cover additional invariants. Prior [Astra counterexamples](https://github.com/MontFerret/ferret/blob/6d933b9d9e317ec254e50341006ac656678b4f6b/docs/maintainers/architecture/own-x1/counterexamples.md) and [Fable counterexamples](https://github.com/MontFerret/ferret/blob/a2a0860cea0aec1d92f0e7b704aba87663e0bdd6/docs/maintainers/architecture/own-x1/counterexamples.md) remain in their respective trees. No historical suite was reclassified or rerun.
