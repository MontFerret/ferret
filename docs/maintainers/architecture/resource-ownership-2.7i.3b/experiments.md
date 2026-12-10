# Experimental contracts and representation

All VM variants start from `8a328d479cdc6884420767fca009d9ba7d6b99c0` in
disposable archives. The committed [Go generator](../../../../scripts/invocation-research/overlay_text.go)
and [overlay assembly](../../../../scripts/invocation-research/overlays.go)
produce the actual replacements; no production implementation is changed in
the research branch. Anchors must match exactly once, or preparation fails.
All callback types remain `runtime.CallContext` and the existing arity forms.

## VM variants

| Variant | Representation and synchronization | Supported boundary | Allocation/retention behavior | Complexity and 2.7e relevance |
| --- | --- | --- | --- | --- |
| Batched single-word control | Baseline atomic descriptor pointer; shared immutable open/closed descriptors; lazy private descriptor/scope | Existing baseline production contracts, including late stable scope identity | Embedded first view, then 16-word arrays. Retaining a word retains its backing array and any consulted sibling descriptors/scopes | Existing implementation; production admission remains unavailable |
| Independent single-word control | Only spill allocation size changes from 16 to 1 | Same baseline semantics and embedded first view | One allocation per spill view; eliminates unrelated spill-scope sibling reachability while retaining the existing descriptor allocation on consultation | Minimal control; does not unify ownership and diagnostic machinery |
| Independent two-word view | Immutable host-dependency pointer and atomic private-scope pointer; a distinguished closed sentinel; all views independently allocated | Same production context, scope identity, settlement and late-deposit contracts exercised by baseline and research suites | 16-byte view on this ARM64 host; no descriptor allocation on consultation and no view backing array. First view is also independent; fixed route allocation shrinks | Removes descriptor load from ordinary context methods. It retains a stable identity; it does not enable adoption or implement 2.7e |
| VM-private reusable frame | Two-word view plus a private frame holding the active attempt, cleared by defer; an overlapping entry gets a separate frame | Same VM boundary; callback views never point to the frame | Frame is reused within the run, while durable views still allocate independently. Frame storage is detached at route take; held contexts cannot retain it through a reverse pointer | Tests the proposed separation in real dispatch. It does not demonstrate reuse of every VM argument/register structure or removal of durable identity cost |

The additional `frame-merged` control has the same frame/view layout and
allocation behavior. It clears the private frame inside the existing settlement
defer, avoiding the first version's second defer and compiler lowering change.
It receives the same complete affected-package race qualification and retention
matrix, plus a matched three-workload timing ablation. The original frame results
remain visible as a compiler-interaction control.

The two-word CAS installs either the finished sentinel or one actual Scope.
If first lookup wins before settlement, settlement seals that Scope. If
settlement wins, first late lookup publishes an already sealed Scope. Subsequent
lookups return that same Scope. A failed allocation race may allocate a losing
scope, which is private and never published. Mutable occurrence storage remains
protected by the existing Scope mutex; no reporter is invoked under that lock.

The baseline cancellation test's embedded-slot assertion is representation
specific. For the two-word/frame overlays it is replaced with an allocation
check for repeated canceled dispatch, while preserving the original zero
callback-count assertion. No behavioral test is deleted or skipped to qualify a
prototype. The baseline descriptor declaration is left inert in the generated
overlay to keep the transformation narrow; it does not participate in two-word
dispatch.

The complete affected-package race suites run three times per VM variant,
including scope lookup/settlement races, Goexit, panic paths, derived contexts,
admission preservation, execution reuse, and retained references. Research
workloads additionally verify callback and release counts. This establishes the
tested baseline contract, not acceptance of a future ownership cutover.

## Shared ownership/diagnostic lifecycle experiment

The [component fixture](fixtures/components.go.txt) implements a private
`researchLifecycle` carrying the existing context, an issued ownership permit,
and one atomic lazy diagnostic-scope pointer. Its `finish` revokes the permit
and seals the diagnostics. No new ownership ledger, accounting policy, public
capability type, or callback signature is introduced.

It compares ordinary/consulted normal completion with composition of the
existing invocation helper and an eager `cleanup.WithScope` wrapper. Both keep
the same staged owner alive and retain the delivered CallContext through a sink.
The test checks adoption, secondary-error availability, stable scope identity,
revocation, and one accepted resource's settlement.

**Missing contracts:** this is not a VM overlay and is not correctness-equivalent
to production dispatch. It does not integrate exception/result/error attribution,
custom diagnostic reporters, optional AfterFunc forwarding, cleanup during an
escaping panic or Goexit, or a joint synchronization protocol for the ownership
account and diagnostics. Concurrent first lookup/settlement/revocation of this
combined helper is not separately qualified. The normal-completion benchmark
calls finish explicitly.
Its managed-origin marker is appropriate to its issued permit; the production
VM still hides that marker. It must not be substituted into production based on
its normal-path numbers.

Allocation behavior is measured for untouched and consulted paths. Its durable
permit and parent references remain necessary; consultation adds an independent
Scope. It has no backing array that can retain sibling scopes, but a complete
retention and exceptional-lifecycle qualification of this shared representation
is **not established**. Treat its memory behavior beyond these isolated cases
as a design expectation, not a measured production guarantee. The implementation
shows that shared normal-path wrapping/settlement is feasible in Go; a 2.7e
design would still need to prove all missing contracts above.

## Experimental boundaries

- Reusable frames contain only transient private state. Reusing a callback view
  itself would lose retained/derived-context invocation identity and is excluded.
- The two-word prototype uses the baseline private Scope and cleanup routing.
  It does not optimize diagnostic occurrence representation or error aggregation.
- A single-word control still has the baseline embedded first view, while the
  two-word view has no embedded first invocation. The first/spill retention
  controls and fixed run costs expose that deliberate difference.
- Main throughput campaigns measure each VM variant on identical fixtures.
  Shared-lifecycle component rows have a different support boundary and are
  reported separately rather than inserted into the VM performance ranking.
- No classification, annotation, purity assertion, scalar callback category, or
  context-free public callback is needed for any experiment.
