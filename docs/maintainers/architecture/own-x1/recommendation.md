# Proposed architecture · own the operation that can end the resource

**Default to local release and borrowed values. Offer one opt-in execution owner for native acquisitions that outlive their creating operation. Require a provider lease for independent use.** There is no general Ferret heap ownership problem to solve. There is a control-flow problem for traversals and a handoff problem for external obligations. These recommendations require [maintainer decisions](decisions.md). Nothing here enables a mode or changes an API.

The [independent assessment](initial/assessment.md) preferred M alone for most work. [Contemporary evidence](comparison.md) shows that a native result may have to stay alive through a completely different subsystem, after the creator has returned. Closing in that creator breaks encoding. Moving all release decisions to the application would require visibility into factories invoked inside modules. **Add R only for that gap.** P supplies separate provider lifetimes where supported. The comparison justifies keeping much of Ferret's existing machinery. A faster implementation of the proposed composition remains to be demonstrated.

## Who can end what?

| Thing | Authority and deadline | Mechanism and limit |
| --- | --- | --- |
| Ordinary value, alias, object edge, closure, byte buffer | Go retains reachable data | Clear private roots once inspection, pause and delivery no longer need them. Never clear shared backing storage through a caller's view. No promise about GC timing. |
| Input, module singleton, ordinary native return | Original lender through last permitted use, including raw inspection and conversion | Borrow by default. Copy data or extend the loan before returning it. Ferret cannot detect a lender closing early. |
| Private file, response body, temporary builder | Creating operation through its last use, including failure | Install local rollback at success. Return detached data or explicitly publish a supported acquisition before exposing a live view. |
| Cursor or subscription | Opening traversal through exit, including failed setup after opening | One private guard per fresh acquisition. A declared loan leaves release with its lender. Stable yielded data is a separate producer duty. |
| Published live resource | Execution, then raw result through close | One canonical release per accepted acquisition. Aliases, UDFs and nested containers change nothing. Outstanding resources may survive unrelated work. |
| Long-lived worker, browser pool or independent borrower | Provider or embedding application | Join before scope exit, detach data or obtain an independently releasable lease. Provider determines shutdown and availability. |

A file descriptor can have two Go wrappers with one duty. A browser connection can support two checked-out pages with two duties. A page view may also depend on a browser lease. The provider must issue a canonical acquisition per duty and either hold the dependency itself or arrange parent acceptance before child acceptance. Release in reverse order then works. Cross-owner or cyclic dependencies require provider coordination. Pointer equality cannot establish any of this.

## Smallest proposed interface change

Reuse the [existing runtime, SDK and internal types](compare/trace.md#explicit-ownership-and-the-feature-delta). Keep the public FQL grammar, value interfaces, register representation and callback signatures. Select an explicit contract when configuring a plan or equivalent raw VM entry point. Require an embedding to declare a finite positive maximum for that mode initially. Give the binding layer a declaration for callbacks that need admission. Bind it to the actual registry and reject known incompatible combinations before execution. Treat an unknown dynamic target as unavailable for managed creation, with a clear error. This declaration is an optimization and a check on the module contract. It cannot police arbitrary Go code.

```go
// Design sketch only. Names for the mode and registration are illustrative.
type ExplicitLifetimes struct {
    MaxOutstanding int
}
type HostUse uint8
const (
    BorrowOnly HostUse = iota
    PrivateOnly
    MayAcquire
)

// The existing runtime.CallContext already embeds context.Context and has
// Adopt(resource runtime.ManagedResource) error.
// In a MayAcquire callback, publish a fresh view intentionally.
file, err := sdk.AcquireHost(call, func() (*os.File, error) {
    return os.Open(name)
})
if err != nil {
    return runtime.None, err
}
return file, nil
```

The sketch assumes a host resource usable as the callback result. A module still supplies whatever FQL operations and encoding its view needs. A callback reading a private file into bytes should open and close locally. Calling `AcquireHost` commits a **published** duty immediately. It is too early if there is fallible private work to finish first. In that case, prepare under a private owner and publish on success. Expose a scoped SDK helper over private admission and publication only if modules need charged provisional work. A local defer alone does not participate in the execution limit.

**Account for indirect operations.** Classify a callback by everything it can invoke, including helpers. BorrowOnly has no charged opens. PrivateOnly can reserve and settle temporary work on this account but cannot publish or adopt. MayAcquire can publish. The middle permission is proposed, and needs enforcement in the runtime and SDK. For example, a helper running ForEach over a dynamic source needs private authority if the cursor may be fresh. REVERSE over a custom list may publish a new destination, so it requires MayAcquire. Require a declared managed destination or a known plain in-memory factory. Reject ambiguous destinations before New. The [full-account experiment](experiments.md#indirect-factories) shows why simply issuing a permit is insufficient.

1. Cover VM and conversion operations even in a plan with no host calls. Parameters, host constants, cursors, subscriptions, builders, nested helpers and codecs can independently require the account. Skip storage only when all paths are known to need none, or create it lazily before the first reservation and preserve it through handoff. A result with no prior acquisitions must still be able to charge conversion. In the explicit mode keep a managed origin even for a borrowing call so helpers reject unauthorized fresh work. The current direct wrapper deliberately hides this origin and starts standalone operations. Reserve that behavior for an actual standalone boundary. Separate the original admission scope from derived I/O contexts.
2. Each issued callback attempt has its own revocable authority. Bind after context-replacing hooks. Propagate cancellation and diagnostic attribution separately. Direct calls and borrowed contexts cannot mint authority. Joined workers can share an issued permit under its contract. Join before returning. Never recycle a view that a Go callback can retain.
3. Reserve before starting a charged factory. On refusal, do not start it. The factory undoes partial work on error or panic. On success, commit the fresh canonical acquisition before exposing any alias. If commit fails, roll back only a fresh duty the ticket can prove it owns. Reject foreign, spent or duplicate factory claims. An explicit repeat adoption of the same live token by the same authorized owner may succeed without another charge. For an ordinary closer, freshness and exclusivity are contractual.
4. Private scopes share the enclosing account. Drain private work on exit, even after cancellation or revocation. Publishing moves a duty without another charge. Revoke callback authority on every return, panic and retry. A subsequent error cannot retract a published view that might already be in a shared map. Do not turn a value returned with an error into an implicit claim.
5. At a stable boundary check the [conservation rule](invariants.md#what-to-count). Count in-flight reservations separately. Retire an entry before calling out, restore capacity after its release attempt and drop captured references. A failed physical release still belongs in provider telemetry. A limit on charged obligations cannot bound arbitrary local Go allocations, outstanding results across runs or physical handles after failed closes.

## VM and traversal integration

Do no ownership work on ordinary loads, moves, stores, UDF parameter binding, tail argument reuse or object mutations in the explicit mode. The execution owner spans those frames. This requires disabling the legacy produced-value classification, alias queues, direct closer fallback and encoding discovery **together** on that path. Explicit close of a traversal acts on its guard. A FQL value merely implementing `Close` confers no authority.

Query providers bypass the function registry. Keep ordinary `Queryable` for declared borrowing providers. In the explicit path dispatch acquiring providers via `ManagedQueryable` with an issued context for direct, list and modifier calls. The two interfaces use the same method names with different context parameter types, so existing Go implementations need a separate adapter or version. Publish support for the backing list before a selected child or flattened element escapes. A scalar count can use local work if no view escapes. A published list remains charged even for a scalar answer. See the [helper tests](experiments.md#indirect-factories).

Use the existing fresh and borrowed cursor declarations and stream grants at **every** opener, including stdlib helpers, SDK decode, WAITFOR, codecs and debug execution. A borrowed self-iterator has no new duty. A fresh cursor that refers to its source needs an independent release or a shared token. Require an adapter for ambiguous legacy producers before enabling the explicit contract. Never send a borrowed cursor to a fallback that closes arbitrary closers.

```text
open declared traversal → install guard before advancing
    next / continue / catch inside region → retain guard
    normal exit / jump out / frame loss → consume exited guards inside out
    pause → retain until resume, termination or debug close
    terminal error / cancellation / panic → unwind remaining guards
```

First make compiler catch targets pass through the correct cleanup when possible. At nonlocal exits use frame-local guard depth and the surviving region at the target. A jump that crosses an inner loop must preserve a live outer loop. If that cannot be reconstructed from existing targets, encode the destination depth in compiler metadata, verify it at load and preserve it through optimization. Do not charge each ordinary instruction for a scan. Check cancellation at backedges, blocking reads and waits. Retain grouped wait concurrency. On partial setup failure cancel siblings, join all starts and settle every successful arm, including late completions. Sequential startup can deadlock mutually dependent arms.

## Handoff and failure

```text
before hooks → VM admission → run with private guards and optional owner
    failed run → unwind, drain execution, preserve primary failure
    success → unwind completed traversals, move ledger and account once
        raw caller → inspect → optional single materialization → Close
        native session → after hooks → encode → Close → detached output
        debug completion → encode → Close → completion hooks
```

Keep rollback installed until the next owner is responsible, including during handoff failure, hooks and panics. When an outer helper owns the raw result it must close it even if no output reaches the caller. Keep raw `Root` valid only while open and lenders are live. Use a shared terminal state for aliases of the result. Invalidate before draining. Return NONE after close and nil on repeat close. Serialize result operations. An independently retained result cannot borrow registers reused by a later run. Do not extend a loan from a temporary session unless its provider supports the longer lifetime.

Use `Owner.Handoff` and the detached materialization path as the starting point. The converter can open private cursors and explicitly accept further acquisitions against the **same** remaining capacity. A failed conversion consumes the one attempt. Its owner still closes. Give explicit-mode custom materializers a capability-aware entry point with errors on rejected adoption. Require adapters for the existing `Materialized.Closers`, `AdoptValue` and `AdoptCloser` interfaces, which cannot express all refusals and authority checks. Preserve them on the legacy API. Do not rediscover borrowed descendants by scanning mutable roots, even on cancellation.

Preserve [native and debugger ordering](compare/trace.md#how-encoding-changes-raw-result-ownership). A pre-admission rejection returns directly. After VM entry, an admitted native output can carry content and errors together. Still encode a successful VM result after a returned after-hook error, using the original invocation lifetime. Close raw resources before delivering the detached bytes. Keep one-shot Collect or Consume, the existing concurrent output close protocol and replay of the cleanup outcome on Close. A paused debugger must retain the inspected run, including error stops, until it resumes or closes. No public lazy rows API is needed.

**Failure policy.** Isolate each release outside owner locks. Consume first, attempt once, recover reportable closer panics and keep draining. Keep the primary error discoverable, join secondary failures where the API permits and preserve execution panic policy. Never convert cancellation into a caught success. Route secondary failures during panic to the original diagnostic sink. Keep retry-local causes scoped to that attempt. For suppressed cleanup errors propose bounded reporting with an overflow count, owner and attempt identifiers, no retained value graph and an explicit policy for late deposits. Preserve publicly promised errors independently of diagnostic sampling. Changing which suppressed failures reach observers needs review. A blocking callback, reporter or provider can still stop progress.

## Walkthrough

For `LET h = OPENX() RETURN {one: h, many: [h,h]}`, a participating module obtains one page lease. The callback loses admission authority on return. Three references survive with one charge. A raw caller may inspect them until close. The native JSON encoder may read the page three times, and may need another acquisition to open a cursor. If the account is full, that factory is refused. Close the page once even if conversion fails. For a borrowed parameter the original lender instead closes the page. A worker needing the page next week must export a separate provider lease while it can, or copy the required data.

For a protected call that fails 100,000 times, keep scratch handles private and release them inside each attempt. If the callback publishes one on every iteration, the cap can be exhausted even when FQL catches every error. No release at result close can recover those missed operations.

## Performance prediction and exclusions

With A admitted acquisitions, L peak outstanding and H issued attempts, target O(A) registration and drain work, O(L) live entries, O(H) issuance and diagnostic routing work, plus active traversal depth and bounded pending diagnostics. No ownership walk over V ordinary graph nodes or W ordinary writes. H can dwarf A. Count failed reservation attempts separately. These targets assume serial admission. On both heads, permit revocation and owner sealing can scan outstanding tickets (`pkg/internal/ownership/reservation.go:196–216`). With concurrent factories measure pending-list visits and lock contention separately. The measured [empty adapter, SDK and host costs](experiments.md) make zero overhead an unproven goal. Measure ordinary FQL and diagnostics separately. Clearing stale VM roots also has a cost.

Do not implement a second garbage collector, finalizer-driven correctness, universal reference counts, implicit transfer by return shape, graph tracing through user code, per-value lifetime annotations, automatic retry of failed closes or mandatory provider registries for pure data. Do not promise transparent safety for arbitrary Go retention, forceful cancellation or prompt last-use release. The [counterexamples](counterexamples.md) bound each claim.
