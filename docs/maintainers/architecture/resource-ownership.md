# Resource ownership for Ferret 2.0 Beta

**Task 2.7b · target contract.** Implementations of 2.7c–m must satisfy the lifetime and failure rules below. Go declarations marked *proposed* describe the source migration. They are unavailable in the audited alpha. The [Task 2.7a investigation](resource-ownership-review.md) records the observations, including the historical expectations that change. Its integration point is [PR #1145](https://github.com/MontFerret/ferret/pull/1145).

A producer can answer a question that a VM register, an encoder and a debugger cannot: **who acquired the right and obligation to release this resource?** Ferret records that answer at acquisition. For example, if a callback opens a cursor, puts it in an opaque box, then fails under a protected call, the recovering query may still read the cursor. The obligation survives the failed callback. If the entire execution fails, Ferret closes the cursor even when it cannot inspect the box.

## Authority and identity

Each accepted acquisition has one owner and one canonical cleanup action. A borrow grants use within the owner's promised lifetime. Parameters, arguments, future method receivers, return values, copies, captures, collection reads/writes, projection, encoding and inspection are borrows. A borrow of an execution-owned value preserves execution ownership. A producer must have authority from the current owner before offering an acquisition. An externally owned input may be returned directly, including inside an opaque object.

| Representation | Admission and alias rules |
| --- | --- |
| Native managed resource or SDK host resource | Every alias returns a handle referring to the same private acquisition state and release action. FQL equality, hash, wrapper address, register and debug reference are independent. Copies of the public handle must share that state or be detectably invalid. The zero value is invalid. |
| Same physical acquisition through several wrappers | Share the original handle, even if the wrappers have different value identities. Minting a second handle for the same release action violates the producer contract. Ferret cannot infer physical aliasing of arbitrary Go values. |
| Independent leases on a shared backend | Each lease has its own handle and release action. Closing one lease preserves all others. A producer returning a shared singleton lends it or obtains a genuine new lease. |
| Numeric IDs | Preserve the existing `Resource` interface. For managed values, expose the handle's stable, nonzero diagnostic ID. A zero ID or disagreement with the handle is invalid. Reuse of a historical number cannot revive a settled handle. Two distinct valid handles reporting a colliding number remain distinct obligations. No cross-process or global ID registry is required. |
| Plain `io.Closer`, ID-only resource, non-comparable or NaN-containing value | These can be borrowed. Direct managed adoption requires a valid canonical handle. A resource with a handle may have any value representation. Never compare or map the whole interface value to deduplicate. A *fresh* plain closer can enter through the SDK factory. |
| Nil interface, typed nil or invalid handle | Reject before dereferencing a nil receiver or calling any release action. A producer returning inconsistent identity information has violated the admission contract. Leave its existing authority intact. |

A handle records producer-owned, privately owned, execution-owned, result-owned or settled state. Ferret can implement handoff by moving an owner object. It must disallow use of the old owner's credentials after the move. The state persists with surviving aliases. Settlement clears the release callback, owner links and ledger entry, so a retained stale value need not retain a VM, a result or every earlier acquisition.

```mermaid
stateDiagram-v2
    [*] --> Producer: fresh acquisition
    Producer --> Private: accepted by operation
    Producer --> Execution: Adopt commits
    Private --> Execution: publish with existing charge
    Producer --> Settled: producer rollback
    Private --> Settled: local scope exits
    Execution --> Execution: same owner adopts alias
    Producer --> Result: fresh grant in open result scope
    Private --> Result: publish during materialization
    Execution --> Result: successful handoff
    Execution --> Settled: failure or authorized release
    Result --> Settled: result closes
    Settled --> [*]
```

**Adoption commits** when validation, owner transition, ledger registration and capacity charge become visible as one operation, before success is reported to the producer. Failed adoption alters none of them. No user code can run between partial commits. Check active invocation and cancellation, validate the resource, then examine ownership before checking free capacity. A repeat by the same active owner succeeds even at capacity, without changing order. Reject a foreign owner, a settled handle or an unauthorized claim. Expose distinguishable error classes for revoked/unavailable authority, invalid representation, foreign ownership, settlement and budget exhaustion. A revoked call rejects before resource inspection. An active but already cancelled call returns cancellation before validating the resource. Beta supports three transfers: an authorized fresh producer gives a grant to an execution or an open result, a private scope publishes its grant to that owner, and an execution hands off to its result. A private grant can be published only to its enclosing account. Merely holding another owner's reference grants no right to transfer or close it.

An authorized explicit close (including low-level VM close of a private cursor) consumes that owner's obligation before performing release. Closing a settled alias is a no-op. Possession of an alias in a register is insufficient authorization: an operation ending a cursor borrow cannot close the source even when the execution owns the source. An instruction presented with a borrowed live value has no close authority and must leave it usable. A low-level request explicitly demanding ownership reports an ownership error. Compiler-generated cleanup of a borrowed cursor simply ends the borrow. Hosts must use their raw closer only while they own it. Directly closing a captured file descriptor behind Ferret's back violates that contract.

## Runtime and SDK interface

Task 2.7d implements the following runtime declarations through `Function4`. The final declaration describes future member dispatch. Managed admission is active in isolated invocation scopes. Production VM dispatch and `runtime.NewDirectCallContext(parent)` return `runtime.ErrOwnershipUnavailable` from `Adopt`. See the [implementation and qualification record](resource-ownership-qualification.md#task-27d--ownership-aware-runtime-functions).

```go
type Resource interface {
    io.Closer
    ResourceID() uint64
}

type ManagedResource interface {
    Resource
    Acquisition() *Acquisition
}

type CallContext interface {
    context.Context
    Adopt(resource ManagedResource) error
}

type Function  = func(ctx CallContext, args ...Value) (Value, error)
type Function0 = func(ctx CallContext) (Value, error)
type Function1 = func(ctx CallContext, a Value) (Value, error)
type Function2 = func(ctx CallContext, a, b Value) (Value, error)
type Function3 = func(ctx CallContext, a, b, c Value) (Value, error)
type Function4 = func(ctx CallContext, a, b, c, d Value) (Value, error)

// Future member dispatch uses the same call contract.
type MemberFunction = func(receiver Value, ctx CallContext, args ...Value) (Value, error)
```

`Acquisition` is an opaque runtime handle. The low-level constructor `runtime.NewAcquisition(release func() error) *runtime.Acquisition` binds one fresh release action. A nil action yields an invalid handle. The handle implements `ManagedResource` itself. Its public `Close` settles a still producer-owned acquisition or returns an ownership error for a live Ferret owner. The owner's internal settlement path invokes the bound release action directly. Authors of reusable native types expose their canonical handle and delegate their close to this guard. The release action must perform the underlying release independently of the guard. Authority to offer a fresh producer-owned handle is a host precondition, just as for giving a file to another Go component.

**Invocation lifetime.** A callback may pass its context to any Go API expecting `context.Context`. Deadline, Done, Err, Value and cancellation cause follow the parent. Standard derived contexts can be used for I/O. Keep the original call capability for adoption. Deriving a context cannot extend its authority. A derived context still reports that it descends from managed authority, so a fresh operation taking its authority from one is refused instead of being treated as a standalone Go call. Each dispatch grants authority only until the callback returns or unwinds. Revocation precedes recovery, retry, result publication or reuse of invocation storage. A retained context can never regain authority in a later call. A private operation opened under the call ends with it: after the return it can neither commit a running factory's output nor publish, and no later call revives it. Execution resources already accepted by an earlier attempt survive a protected retry.

Production diagnostic views use one non-reusable atomic descriptor pointer per
host invocation. Untouched views share immutable run descriptors; scope lookup
installs private state lazily. Settlement seals an issued scope in place, so
repeated cleanup-scope lookup preserves identity before and after callback
completion. First lookup after completion installs a sealed scope with the
originating reporter. Scope lookup and settlement synchronize without granting
admission. Spill storage grows in fixed, bounded batches from dynamic demand,
independently of static call-site count. Retaining a view retains its backing
batch and originating context dependencies; it does not link later batches or
executions. The [2.7i.2 evidence](resource-ownership-2.7i.2-evidence/README.md)
distinguishes this bookkeeping from parent/reporter and native session retention.


A callback may delegate to workers that it joins before returning. Serialize admission, reservation, observed cancellation, revocation and settlement at their commit points. If cancellation is already observable at admission, reject with the context error and preserve its cause. If commitment wins, the execution owns cleanup even if cancellation occurs before the caller next runs. Revocation rejects retained contexts independently of parent cancellation. Resolve host-supplied accessors before locking and validate lifecycle state at commit. No factory, closer, logger, reporter or host accessor runs under an ownership or budget lock. Ferret tracks capabilities and reservations. The callback author joins goroutines. Scalar machinery must avoid per-value synchronization or walking a graph.

Runtime and SDK share the reservation/commit implementation behind the Ferret-issued capability. SDK factory helpers must use a reserved commit, even if the free count has since reached zero. Ordinary Adopt cannot spend someone else's reservation.

Direct Go invocation uses the same function type. A caller can supply a context embedding its Go context whose Adopt always rejects with an unavailable-owner error. Scalar and borrowing functions still work. SDK acquisition on a context without Ferret's reservation facility fails *before* starting a factory. Use an explicit `sdktest.ManagedScope` for deterministic producer tests. Only Ferret-issued scopes can commit a transfer to Ferret. A third-party context may reject or synchronously forward to its still-active Ferret-issued delegate. It cannot independently accept by keeping a private map. The harness invokes the callback under a Ferret-issued owner, revokes the call capability on return and presents an explicit result/cleanup boundary to the test. The harness supports managed admission in isolated tests. Production engine and VM entry points continue to issue reject-only contexts until Task 2.7e. No hidden default VM, engine owner or process-wide registry is created.

The public SDK exposes these two helpers.

```go
func Acquire[T runtime.ManagedResource](ctx runtime.CallContext, factory func() (T, error)) (T, error)
func AcquireHost[T io.Closer](ctx runtime.CallContext, factory func() (T, error)) (*HostResource[T], error)
```

`Acquire` manages one new native acquisition. `AcquireHost` wraps one fresh ordinary Go closer, composing `HostValue[T]` with a canonical acquisition. Preserve its target, type, presentation and wrapper equality across `Copy`, and override the promoted copy method to retain managed capability. The ordinary `HostValue` stays usable for externally owned closers. If a fresh factory supplies a valid managed resource to AcquireHost, wrap the host *value* while reusing and committing its existing acquisition. Preserve the original release action and consume the existing reservation once. A foreign or settled handle is rejected without closure. This also handles a factory whose static io.Closer return hides a dynamic managed resource. Both helpers require a non-nil, valid, exclusive fresh output on factory success. A typed nil supplies no usable acquisition and is rejected without method calls. ManagedResource accessors must be total, stable and free of side effects on valid non-nil values. If an accessor panics before yielding a valid handle, refund the failed reservation, apply the caller's panic policy, and leave recovery with the producer. Calling the wrapper's arbitrary Close could release a foreign resource. A malformed managed value with no valid canonical release action cannot transfer ownership. Its producer must retain independent recovery for any partial physical acquisition and report a construction failure, as it would for a failed factory. A factory that returns an error or panics owns rollback of all unpublished partial work, including a nonzero value returned with an error. The helpers return a zero value on error. They release their reservation in all cases.

On successful factory return, arm rollback immediately. If admission subsequently fails, settle only the proven fresh producer-owned acquisition, joining any rollback error. A foreign, settled, or already adopted native handle from a purportedly fresh factory is a producer error. Drop the unused reservation and leave the existing owner alone. In particular a generic “close on any Adopt error” rule would invalidate someone else's result. For an ordinary raw Go closer, freshness is established by the factory's contract, not by reflection. A helper cannot distinguish an `os.Open` result from a cached singleton supplied dishonestly. Existing resources use `ctx.Adopt` only with transfer authority. A generic `Manage(resource)` would add no safe operation. Complete Go usage and registration examples are in [Writing a resource-producing function](resource-ownership-examples.md).

## Execution and teardown

```mermaid
sequenceDiagram
    participant H as Host invocation
    participant E as Execution
    participant P as VM or pool
    participant R as Raw result
    H->>E: Adopt fresh handle
    E-->>H: Accepted
    alt Protected error or retry
        H-->>E: Return error after opaque write
        E->>E: Revoke call and continue with obligations
    else Unhandled error or panic
        E->>E: Revoke and drain before returning or rethrowing
    end
    opt Successful execution including recovery
        E->>R: Transfer obligations and budget together
        E-->>P: Return reusable state
        P->>P: Start another execution
        R->>R: Materialize once if requested
        R->>R: Close even if VM has shut down
    end
```

| Boundary | Required behavior |
| --- | --- |
| Normal call, register reuse, frame destruction, unwinding to a protected boundary | Carry obligations across moves, captures, recursion, tail replacement, container changes, SORT, COLLECT and aggregation. Local private work ends at its own boundary. A failed invocation can have published an alias before returning an error or panicking. |
| Unhandled failure or cancellation | Drain outstanding execution acquisitions and privately scoped cleanup. Join primary execution error first, followed by independent cleanup failures in attempt order. Preserve cancellation, cause and ordinary cleanup identities through `errors.Is` and `errors.As`. |
| Successful run | Atomically detach root, outstanding entries and charges before releasing VM state. A scalar result can own resources. A borrowed result's caller must keep the external owner alive for all uses. A second execution borrowing from an open result cannot extend that result's lifetime. |
| Raw result | Keep owned values usable until authorized close. First close invalidates the root and drains entries. Repeated raw result close returns nil. Public raw results are independently closeable in either order after VM reuse, pool eviction, plan, session or VM closure. |
| Materialize or encode | The caller owns raw-result close. A terminal conversion is single-use even on error. Embeddings must arm result cleanup before executing any hooks or materializer that can unwind after handoff. Borrow roots, yielded values, keys, descendants and opaque references. Register genuine result-scoped acquisitions as they are created, including on paths that later fail. Output bytes are detached. |
| Debug session | Inspection borrows within the stop, performs no acquisition, consumes no iterator and extends no resource lifetime. Rejected resume preserves references. Admitted resume or termination invalidates them. Completion drains the detached result on normal return, encoding failure or panic. |
| Session and pool | Run all independent cleanup hooks and owned services, return permits and release or discard borrowed VMs even after earlier cleanup fails. Retire an unusable VM and restore pool capacity. Engine/plan shutdown and setup rollback apply the same rule to the portions already acquired. Independently owned results survive. |

Drain each owner's outstanding acquisitions in reverse acceptance order. A child acquisition accepted after its parent releases first. Explicitly declared service dependencies keep their existing lifecycle order (for example close hooks run while services are live). Independent factory rollbacks use reverse creation order. When concurrent adoption succeeds, the commit order fixes drain order. Mark each obligation irrevocably settled before entering host code, keep its charge through the callback, and continue with the next independent obligation whether cleanup returned, failed or panicked. One attempt can fail to release a physical resource. Ferret never retries it. The host may diagnose or remediate the physical failure separately.

Seal the owner against new work before draining. A recursive settle of the same handle is harmless. A callback must not synchronously wait for the enclosing Close to finish or call a blocking public Close on that same owner. A reentrant raw result Close after invalidation returns nil. Independent owners may be closed from a callback subject to normal dependency ordering. Publish the final cleanup outcome after all attempts. Preserve public repeat semantics: VM, engine, plan and native session Close replay their stored cleanup outcome, output Close reports its cleanup component, retained-debug Close replays stored lifecycle cleanup, and repeated pool Close returns nil. Retain existing supported concurrent Close behavior. Serialization of ordinary raw result use remains the caller's responsibility.

At an error-returning boundary, recover a cleanup panic at the individual callback and return a structured error carrying the original payload and captured stack. Unwrap its payload when it is an error. Join all cleanup errors in order with the primary error. Execution/materializer panics follow the owning entry point's panic policy. Under VM PanicRecover, preserve the primary recovered runtime fault. Under PanicPropagate, finish draining and rethrow the *original payload*, including when another cleanup panics. Cleanup-only panics on error-returning paths surface as errors in either mode. Preserve ordinary native/Universal output error timing for Collect, Consume and Close.

Successful host recovery preserves the callback's returned value and production
ownership handling. Cleanup failures from that invocation follow the enclosing
execution. A later protected failure or retry handles its own attempt and leaves
the earlier failures with the execution. On successful VM completion, the result
owns the recorded failures and returns them on its first close, ahead of new
release failures and with the established precedence for stream-worker faults.
The records describe completed attempts. They confer no additional release
authority. Native and Universal output deliver the same failures through their
existing cleanup outcome, preserving available content. On terminal execution
failure, return the primary fault with the recorded cleanup occurrences.

Debugger pauses preserve pending cleanup across admitted commands. Completion
transfers it to the result. A terminal fault delivers it with the fault, and
closing an otherwise paused session delivers it through lifecycle cleanup.
Rejected commands leave the pending state intact. Replaying a stored close
outcome runs no cleanup callbacks and issues no diagnostics.

Diagnostic contexts preserve the effective parent's values, deadline,
cancellation, cause, and optional AfterFunc behavior through run hooks,
execution, and materialization. A replacement keeps its own cancellation
lifetime and routes diagnostics to the current boundary. A debugger command
uses its combined cancellation lifetime. Context wrapping grants no
acquisition authority and preserves revocation and the managed-origin marker
or the explicit standalone boundary.

For an original panic that must escape unchanged, or disposal with no error return, deliver the joined secondary error once to an execution-configured diagnostic reporter before propagating. The reporter is `WithCleanupErrorReporter(func(error))` on the raw VM (`pkg/vm`) and on the native engine (`pkg/engine`, forwarded by the root package and accepted by the Universal adapter). The engine passes it to its pooled VMs, ordinary and debug sessions, the debugger and construction rollback. Without a reporter the diagnostic goes to the standard Go logger, which engine logging configuration does not silence. The ordinary result/error path returns its errors directly. Guard reporter panics and send the original diagnostic to the fallback without changing control flow or masking the primary panic. A reporter can retain the structured error for inspection after recover. Test capture of the actual error and panic identity, including with logging otherwise disabled.

## Producers and short-lived operations

An operation owns a private acquisition only when its producer explicitly grants the private scope a new release action. Install cleanup immediately and settle on success, early break, timeout, read error, cancellation or panic. Preserve primary faults and independent cleanup errors. A producer can take the private path only while it can prove exclusive lifetime. If an operation publishes a resource, transfer its obligation and existing charge before publication, or acquire it in the execution at the outset. Never arm both local defer and execution cleanup for a published resource.

| Interface and callers | Target producer contract |
| --- | --- |
| `runtime.Iterable.Iterate`, ForEach, VM FOR/spread, SDK decode, codecs and conversions | Replace the ambiguous returned Iterator with an explicit cursor acquisition contract. The producer can yield a borrowed iterator (including self or a different wrapper) or open a fresh one through a scoped, reserved factory carrying the private release action. The consumer ends only that grant. `ForEachIter` borrows the supplied iterator. Cursor identity comparisons or closability alone cannot distinguish these cases. |
| `runtime.Observable.Subscribe`, Stream, WAITFOR and grouped subscriptions | Reserve before a fresh subscription, give its operation one release action. Wrapper and reading cursor share the grant. End all successfully opened subscriptions on match, exhaustion, timeout, cancellation, partial group setup, error and panic. Treat exhaustion as success only when every underlying read cause is EOF. |
| `runtime.Queryable`, QueryFunc and default one/count/exists, collection and iterator accessors capable of producing fresh values | Give actual producers a scoped acquisition capability, including mixed fresh/borrowed branches and nested yields. Forward it through default helpers and their callbacks. Pure accessors and returned fields borrow. A list materialized only to count can be private if no child relies on it. A selected child backed by that list keeps the required acquisition alive. |
| `runtime.Factory[T].New`, Filter/Slice/Clone, conversions, Reverse, Shuffle, Merge | The creator rolls back partial construction on error or panic. The operation reserves before an independently closable destination, arms rollback on acceptance, and preserves source and element loans. After population succeeds, move its grant to the execution before publishing the value. Ordinary in-memory destinations require no reservation. Context-free Copy can preserve an alias or copy ordinary data. Independently acquiring a managed lease requires a producer-aware operation. |
| Materializers, codec decorators and output discovery hooks | Supply a result-scoped factory/adopter for newly created, escaping materializer resources. Private encoder cursors use private grants. Replace the success-only list of arbitrary closers and traversal-based adoption hooks. Materializer failure or panic can occur after opening a temporary and before returning any payload. Direct codec callers own their own scope. Detached content must be usable after that scope closes. |
| Engine/session services, debugger providers, external host storage | Keep infrastructure on its named manager, independent of query acquisitions. Inspection borrows. A setter may retain a reference within the agreed borrow lifetime, including after a partial write. For host storage the default loan is synchronous execution use. A result reader may inspect returned storage only while the result and all external lenders it relies on are live. Persistent independent host use requires an independently held lease. Beta provides no arbitrary external transfer protocol. |

At the iterable boundary the return is a cursor grant with exactly one of (a) an already usable borrowed iterator, or (b) a factory that yields the iterator and its independent release action. Resolving a grant must do no private resource acquisition. The consumer reserves before invoking the second form and installs cleanup before the first read. The producer cleans partial factory work on error or panic. Use the same distinction for a subscription provider that can lend a stream. An unconditional fresh subscription can use the reserved factory directly. Wrapping an existing cursor cannot manufacture a new release action.

Task 2.7h implements these contracts in `pkg/runtime`. A producer declares its cursor through `CursorProvider.CursorGrant`, returning `BorrowedCursor(iter)` or `FreshCursor(factory)`; `Iterable` is unchanged and an undeclared `Iterate` result is a loan. Consumers call `OpenCursor` (or `OpenScopedCursor`, which takes admission authority from one context and resolves the grant with another) and settle the returned `Cursor` with `Close`; `Publish` moves a fresh cursor to the enclosing owner with its existing charge. The release obligation of a fresh cursor is its canonical acquisition when the iterator is a `ManagedResource`, otherwise its `Close`; an output with neither, a foreign handle or a settled handle is rejected without release and the reservation is refunded. A fresh grant resolved without issued authority is a standalone operation: the cursor is held and settled by a private owner of one and cannot publish. Consumers detect a declaration with `CursorProviderOf` and prefer it, so a type that embeds a `CursorProvider` and overrides `Iterate` must override `CursorGrant` as well; the native collections therefore stay undeclared. A wrapper that forwards another iterable's declaration, such as `sdk.IterableValue`, implements `CursorForwarder`: `CursorProviderOf` reports it as declared only when its wrapped source is, so wrapping never changes how a traversal treats the source and an undeclared source is never asked for a grant. `StreamProvider.StreamGrant`, `BorrowedStream`, `FreshStream` and `OpenStream` apply the same rules to subscriptions, with an undeclared `Subscribe` as the fresh factory and `OpenedStream.Iterator` as a reading cursor that shares the grant. `DestinationProvider.Destination` with `PlainDestination` or `ManagedDestination` and `BuildCollection` cover factory destinations. `ManagedQueryable`, `ManagedQueryFunc` and the `DefaultQuery*With` helpers forward admission authority to query producers. `IsIteratorEOF` is the single exhaustion rule. The [qualification record](resource-ownership-qualification.md#task-27h--operation-local-resource-management) lists the consumers that keep their alpha cleanup rule for undeclared producers until Task 2.7e.

**Authority of a private operation (Task 2.7h.1).** The scope that authorizes a fresh operation and the context handed to its producer are separate concerns. The private scope stays bound to the invocation that opened it and shares the enclosing account. That invocation is checked at private-scope creation, reservation, factory start, commitment and publication. A revoked invocation is unavailable at each step. An active but canceled one rejects with its own cancellation and cause, whatever the producer context reports. Revocation refunds an unused reservation at once. A running factory loses commitment and publication, keeps its slot until the rollback of its fresh output has finished, and receives the revocation as its error. A factory that itself fails after the revocation returns its failure with `ErrOwnershipUnavailable` joined after it, so each stays discoverable through `errors.Is`, and its slot is refunded. Such a factory remains responsible for any partial output it returns beside the error; the operation does not release it ([Task 2.7h.2](resource-ownership-qualification.md#task-27h2--late-factory-failure-keeps-revocation)). An acquisition the scope already accepted stays with it for one local settlement. One already published stays with the execution. The producer context may carry other values, a deadline, its own cancellation or `context.WithoutCancel`. Its cancellation also stops a fresh operation before the factory, with its own cause. It can add a restriction and never lifts one of the authorizing scope. `OpenScopedCursor(call, derived, source)` and `OpenScopedStream` are the supported form for a callback that needs a derived I/O context.

Resolving a fresh grant distinguishes three scopes. A Ferret-issued call context reserves against its enclosing account. A context with no Ferret owner is a standalone operation with a private account of one that cannot publish. A Go context derived from an issued one (`context.WithValue`, a cancellation or deadline wrapper, `context.WithoutCancel`, a wrapper that forwards `Value`) has lost the capability. The issued context answers a managed-origin marker through `Value`. The marker is no permit and cannot adopt or reserve. A fresh operation under such a context returns `ErrOwnershipUnavailable` before its factory runs, at capacity or not and after revocation, instead of opening a second budget beside the managed one. This detects derivation and is not a containment boundary. A context that does not reach the issued one through `Value` has no Ferret owner: an unrelated context used inside a managed callback, a nil scope or a wrapper that does not forward `Value` is a standalone operation. `runtime.NewDirectCallContext` hides the marker: it is the declared boundary of a standalone operation, also for contexts derived beneath it. Production VM callbacks receive a direct context until Task 2.7e, so their fresh traversals keep owning themselves even when the VM runs inside a managed invocation. `BuildCollection` classifies a `ManagedDestination` the same way and refuses it before `New` under a derived managed context. A plain destination never consults authority. Only `OpenScopedCursor`, `OpenScopedStream` and the explicit codec traversal separate the two contexts. `ForEach`, the conversions, SDK decoding and `BuildCollection` take both from their single context, so a managed callback hands them its call context for a fresh source or a `ManagedDestination`; a scoped form for them belongs to Task 2.7e. Borrowed and undeclared grants are resolved before any of this. They work at a full budget, under a derived context and after the invocation returned, with no charge and no release obligation.

A yielded row or key can be a view into a cursor buffer reused at the next read. A producer promising a storable runtime value must detach it, or back it by a durable lease before publication. Promotion of a cursor grant works only if keeping it open preserves the actual data across subsequent reads. Immediate read/encode/count operations may consume an explicitly short-lived view within its validity window. Test buffered FOR and ToList for access to the first row after the second read, after loop exit, and through raw result close.

Migrate query producers that may acquire resources to CallContext (including QueryFunc and forwarded default query modifiers). For mixed collection readers/yields, route creation through a scoped producer callback, with commit before returning the value or exposing it via host storage. Standard context-only reads remain valid for known loans. A capability that cannot communicate whether a call will open a closable destination needs the same pre-open choice as Iterate. Consumer-side inspection of the returned object is too late for budget enforcement.

The producer must choose the borrow or factory path before opening a physical resource intended for the managed operation. Thus a borrowed self-iterator and a scalar traversal still work at a full budget. Operation scopes expose reservation internally to VM/SDK/runtime/codec producers. For a standalone Go traversal, its caller owns the operation and the scope drains before return. Resource-producing callbacks that require an execution owner must reject when there is none. No fallback may claim a borrowed input.

## Budget and early release

Each execution has a finite, configurable positive limit. Its counter equals outstanding reservations plus live accepted acquisitions (private, execution or result) plus settlement attempts still running. Transfer moves the charge. A result inherits the original account for post-run materialization. A fresh run gets its own limit. An independently created host-local file under ordinary Go defer is outside the managed account. The budget bounds managed acquisitions, independent of aggregate process use, raw allocations by extensions or failed physical cleanup.

1. A managed factory reserves one slot atomically before invocation. If unavailable, return a distinguishable resource-limit error immediately and invoke no factory. A plain low-level Adopt of a previously opened producer-owned resource checks capacity at its own commit. Rejection leaves the producer responsible.
2. A factory either converts its reservation to one accepted charge, or returns it after rollback is complete. Admission of a valid same-owner alias by ordinary Adopt costs zero. When helpers delegate for the **same** acquisition they pass one reservation through internally. Opening an additional independent acquisition, including one opened inside another factory, needs another slot. Factory code runs with no budget lock held.
3. Coordinate cancellation or revocation with reservations. An unused reservation can be revoked immediately. Once a factory is running, revoke permission to publish and keep its slot charged until it acknowledges completion and rolls back its own fresh output. A returning worker cannot publish through a revoked context. An abandoned worker violates the join contract. Its isolated reservation and rollback responsibility cannot migrate to a reused VM or disappear on result handoff. A late helper returns the revocation and any rollback error to its worker, after the worker's own failure when it has one. If disposal has no caller error channel, use the secondary diagnostic reporter. Do not refund a slot early while physical rollback is still running.
4. A private resource releases promptly. For a value that may escape, the owner can release early only after proving every permitted use ended, including uses by callees, captures, host code and containers. Reuse existing alias information where it supplies that proof. Losing the last register, deleting a container member or finishing a protected invocation alone proves too little. At capacity, fail deterministically rather than closing a possibly live resource.
5. Remove settled entries, order nodes, strong references and completed reservations. Bound retained capacity by the account's live/high-water bound and release oversized scratch at account disposal. Stale detection lives in the handle held by its aliases. Require bookkeeping to plateau over repeated acquire/early-release cycles with bounded peak. No lifetime-long list of closed IDs or process-wide ownership table.

The audit's discard loop kept 16, 64 and 256 handles open for the corresponding input sizes. Finite admission bounds that risk even when safe early release cannot be proved. The default limit awaits workload measurements in 2.7k. The [migration and qualification requirements](resource-ownership-qualification.md) specify the measurements and Beta gate.

## Disposition of audit decisions

| Audit decision | Beta disposition |
| --- | --- |
| D1 · Host returns | A return conveys a value. Explicitly acquire at the producer, including before protected failure, partial publication or panic. Migrate fresh legacy factories and allow ordinary identity functions to borrow. |
| D2 · Identity and explicit close | One canonical state and authorized close per acquisition. Numeric IDs remain diagnostic. Same live owner is idempotent. Conflicts and stale claims reject. Unsupported representations can be borrowed. |
| D3 · Opaque retention | Storage receives a loan within the applicable lifetime. It acquires no authority from a successful or partially failed setter. A host needing independent retention obtains a distinct lease. |
| D4 · Discard and peak | Failure drain or result close supplies the latest boundary. Release provably private work early, bound outstanding acquisitions and reservations, and measure the default. |
| D5 · Faults and replay | Settle before callback, isolate cleanup panics, continue draining, preserve primary causes and repeated Close behavior. Report secondary errors separately on original-panic propagation. |
| D6 · Encoders | Borrow observed values. Register fresh materializer acquisitions at creation. Scope private temporaries and always clean up detached raw results. |

No ownership-policy decision remains open from D1–D6. Public names, including the diagnostic option and the capability signatures in the migration matrix, are proposals for API review against this contract. The default resource limit requires measured maintainer approval before Beta. Changes to the contract discovered during implementation require a documented counterexample and maintainer review.
