# Proposed lifecycle contract

This proposal describes a future candidate. [Today's runtime](../runtime.md#resource-ownership) still uses alpha tracking. The [requirements](requirements.md) supply the tests for each rule and the [decisions](decisions.md) identify changes requiring approval.

## One obligation, one custodian

A release obligation is the right and duty to attempt one particular external action. Go owns the value graph. A value may refer to zero, one or many resources, and may survive their release. Reading, echoing, comparing, moving, cloning a wrapper, storing, capturing and dropping a value transfer no duty. The lender must cover all promised uses. Access by a host outside that interval needs a copy or an independent provider lease.

| Event | Custody and permitted transition |
| --- | --- |
| Ordinary operation | Use normal Go cleanup for entirely local resources. An HTTP body read into bytes ends here. Do not create an execution account for this. |
| Managed acquisition | Reserve before entry. The producer owns partial construction. On valid success accept into the operation's private set. Nothing has escaped yet. |
| Private completion | Release at last proven use, at latest on operation exit. A traversal is an operation spanning multiple instructions. |
| Publication | Move the existing duty and charge into the enclosing execution or converting result before exposing any alias. Disarm private release. Publish required parents first. |
| Caught fault or retry | End exited private work. Keep earlier publications, even from a failing setter. A subsequent attempt gets fresh authority. |
| Unhandled exit | Seal and drain exited operations and the execution, including on cancellation or panic. No live result escapes. |
| Successful execution | Move root, all surviving publications, limit and outstanding charges together to the raw result before VM reuse. A scalar may carry obligations. |
| Conversion and close | Conversion borrows once, can admit against this same account and ends its private work. Raw close invalidates the root and drains the remaining publications. |

The VM coordinates execution and handoff. Runtime owns the protocol and private operations. SDK supplies constructors, wrappers and a direct-test runner over that protocol. Embeddings own when to dispose results. An operation guard holds the right to settle its entries in the same account. Only the active producer may authorize publication. A traversal consumer gets a guard for its cursor, without authority over the source. There is no second closer list. Engine services, session permits and provider internals keep their existing owners and explicitly ordered shutdown. A dependency must outlive its last use, including raw inspection after engine shutdown.

### Identity and limits

Use one non-reusable opaque record per accepted independent duty. Copies share state. Keep records in acceptance order with direct unlink on settlement, for example a doubly linked list per custodian with the grant itself as node. Order parents before children at acceptance and publication. Within a custodian release in reverse acceptance order, including concurrent commits. A private child ends before parent disposal. If a provider exposes a view before a factory returns, it must first accept and publish backing in a surrounding operation. A raw factory may never expose an uncommitted view. For dependencies that violate this order, require one provider-owned composite or refuse exposure. Never publish a child against an expiring private parent.

- A valid same-owner reoffer of an accepted grant succeeds without charge or reorder, including at capacity. A fresh factory returning an already enrolled grant violates its contract. Refund the redundant reservation and leave the live grant intact. Reject foreign, stale, zero or inconsistent grants. A typed nil cannot be a grant. No untrusted accessor under lock, no nil method calls, no deduplication by Go equality, pointer, resource ID or numeric sequence. Keep the released `runtime.Resource` shape. Respect its existing stable, unique IDs while legacy tracking runs. Under the proposal those IDs serve diagnostics only. A collision never merges two grants. Two invented records for one physical duty are a producer violation.
- Keep explicit acceptance of an already open producer grant only for authorized transfer. It checks capacity at commit. On refusal custody stays with the producer. Only the factory path promises refusal before physical entry. For SDK-wrapped fresh plain closers the factory warrants freshness. Reuse an existing canonical grant when present, even through a wider interface. An invalid accessor or malformed value leaves recovery with its creator. Never close an unknown wrapper on rejection.
- Replace Fable's ambient `Own` with scoped factory acceptance or checked transfer. Keep `Release` on authorized grants only. A private holder can finish early. A terminal operation such as transaction rollback may consume its published duty only with exclusive terminal authority, defined invalidation and dependent settlement. Otherwise keep the duty until disposal. Ordinary aliases and low-level CLOSE on a borrow have no such authority. Repeated authorized release is inert. Reject public `Forget`. It cannot prove another owner accepted. Publication and result handoff are atomic moves.
- One positive configurable limit L per execution. **Charged = reserved + live private + live published + settling**, mutually exclusive states. Transfers move the charge. Reserve separately for each independent nested opening or checkout. Loans add zero. At capacity, fail immediately and distinctly before factory entry. Result conversion inherits the account even if it creates the first record. An independent run has its own L. Local provider work, aggregate process use, failed physical releases and Go memory require separate bounds. No shipping value proposed.

### Authority and races

1. The caller resolves a typed request synchronously. Issue an operation capability only for managed work. It is bound to this owner, cancellation conditions and dynamic extent including Go defers. Nested helpers can share it explicitly. Separately dispatched producers receive fresh child authority within the same account. Reentry into a separate VM run starts independent custody. Never recover permission from a context value, current goroutine, active VM or prior result.
2. Serialize expiry, reservation, observed cancellation, commit and release claims. Reject expired authority before examining untrusted input. For active operations observe cancellation and cause before validation, then recheck at commit. Run factories, accessors, callbacks, reporters and releases outside locks. Operations must join delegated workers before returning. Check authority at reservation, factory start, acceptance and publication. A helper deadline may further restrict work, never replace the owner’s cancellation conditions. Cancellation cannot kill arbitrary Go work.
3. A failing or panicking factory rolls back partial construction, including output returned with an error. Arm rollback immediately on valid fresh success. If commitment loses, roll back only that proven fresh grant. Distinguish expired or unavailable authority, cancellation with cause, invalid input, wrong owner, settled grant and capacity refusal. If the factory itself failed, preserve that failure without manufacturing a coincident cancellation error. If publication loses, keep private settlement and never call the sink. If commit wins, recovery and subsequent cancellation cannot undo custody. Once exposed, even a setter error or panic leaves the grant published.
4. Revoke before recovery, retry, exit or reuse. Return unused reservations immediately. In-flight starts retain their original slot through rollback, including during result handoff. A contract-violating late worker has no publication rights. Isolate its rollback from the reused VM, deliver its factory error first, then observed expiry and rollback failures to the worker or its original reporter. An independent asynchronous job must obtain its own lifetime before departure.
5. Claim each release before invoking provider code. Hold capacity until it returns or unwinds. An attempted close is terminal even if physical release fails. Unlink spent nodes and erase callback, owner, cancellation and neighbor links after readers quiesce. Keep only inert state with externally retained aliases. Never reopen public scopes or rely on wrapping generation counters. Metadata scales with live charges and active guards, plus caller-held stale tokens. Pool only cleared private storage with bounded capacity.

Preserve Go context values, deadlines, cancellation cause and `AfterFunc` behavior. A caller saving that context may retain its parent. Saving an expired capability alone must not. Clear VM registers, scratch, arguments, environments and obsolete dispatch bindings at their respective last use. A reusable registry can retain intentionally captured data. Keep request payloads out of cached functions. A detached result retains only its root, duties and dependencies, policy and necessary disposition state.

## Module author experience

These are **illustrative Go signatures**. The first example uses the [alpha.64 registration pattern](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/sdk/function_def.go). Pinned main instead requires `runtime.CallContext` in these callbacks. All managed signatures below are proposals. Preserve `sdk.Bind0` through `Bind4`, variadic binding, fixed arities, atomic validation, overload resolution and plain direct calls. For example, an ordinary scalar and an identity function that may borrow a live database need no lifecycle API.

```go
func twice(_ context.Context, n runtime.Int) (runtime.Value, error) {
    return n * 2, nil
}

func echo(_ context.Context, v runtime.Value) (runtime.Value, error) {
    return v, nil
}

func register(ns runtime.Namespace) error {
    return sdk.RegisterFunctions(ns,
        sdk.Func("TWICE", sdk.Bind1(twice)),
        sdk.Func("ECHO", echo),
    )
}
```

Extend `sdk.Func` and the same registry to accept opt-in producers returning `(runtime.Outcome, error)`. An outcome is either immediate data or a synchronous function of `(context.Context, runtime.Scope)` returning `(runtime.Value, error)`. The control type cannot be a `runtime.Value`. Bind one target per normalized name and arity at warmup. Invoke ordinary targets directly. Resolve a producer’s explicit request once, before returning its data to FQL. A callback error wins before interpretation. Reject both branches, missing branches and typed-nil recipes before invocation. Preserve ordinary SDK nil normalization for data. A producer can return an immediate loan conditionally. No flags on scalar authors and no runtime execution of a recipe hidden in data.

A factory helper `sdk.Acquire(s, open)` takes a typed factory of the form `func(context.Context) (T, error)` for a fresh closable T. It returns the usable T, an opaque private grant and an error. The helper binds cleanup before returning. The scope owns private settlement on every exit. For plain Go objects use a borrowed SDK view that cannot independently release the target. In these sketches `openRows`, `openDB` and `pool.Checkout` are provider factories. The database and checkout types also implement `runtime.Value`.

```go
// The scope closes temporary rows on return, including on read error.
func count(ctx context.Context, s runtime.Scope) (runtime.Value, error) {
    rows, _, err := sdk.Acquire(s, openRows)
    if err != nil {
        return runtime.None, err
    }
    return countAndCopy(ctx, rows)
}

// Publish before returning a database to FQL.
func connect(_ context.Context) (runtime.Outcome, error) {
    return runtime.Run(func(ctx context.Context, s runtime.Scope) (runtime.Value, error) {
        db, grant, err := sdk.Acquire(s, openDB)
        if err != nil {
            return runtime.None, err
        }
        if err := s.Publish(grant); err != nil {
            return runtime.None, err
        }
        return db, nil
    }), nil
}

// Each checkout has its own release, even when the backend is shared.
func checkout(ctx context.Context, s runtime.Scope) (runtime.Value, error) {
    view, grant, err := sdk.Acquire(s, pool.Checkout)
    if err != nil {
        return runtime.None, err
    }
    if err := s.Publish(grant); err != nil {
        return runtime.None, err
    }
    return view, nil
}

// A dynamic getter requests work only for an independent checkout.
func (p *Provider) GetStep(ctx context.Context, key runtime.Value) (runtime.Outcome, error) {
    if key == runtime.String("connection") {
        return runtime.Run(checkout), nil
    }
    value, err := p.Get(ctx, key)
    return runtime.Immediate(value), err
}
```

`count` and `checkout` are operation bodies, usable through `runtime.Run`. Capture stable arguments before returning the request. Defers that must surround acquisition belong inside that body. Place partial-factory rollback inside the factory. Direct Go invocation creates an inert request. An explicit test or standalone runner must supply an owner and disposal boundary. A managed consumer lacking an owner declines before opening. Separate standalone entry points from managed helpers. No automatic standalone fallback inside a managed path. A cooperating Go module must use the scoped path for managed work. The runtime cannot intercept arbitrary direct I/O.

## Producer and consumer boundaries

This is a grouped overlay on [R3c's matrix](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c/inventory.md) and [expanded inventory](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c/evidence/inventory.tsv) of 67 interfaces and 18 callback types. Its 1,329 selected calls are a static index. Keep dynamic wrappers, build variants and external implementations in the migration audit. Every composite inherits its constituent rules. Use the following paths on both normal and exceptional exits.

- **Borrow** permits data, lender-backed views and bounded provider-internal work. No independent obligation may escape. A provider retires partial work even on error or cancellation.
- **Private** means explicit fresh opening under an operation guard when managed, or a local Go defer for independent host scratch. Unwind on every exit.
- **Publish** moves a proven fresh grant before any escape, including callback, channel or partial mutation. Roll back private work on failure. Committed views keep their backing through recovery and disposal.
- **Request** means return control through an opt-in producer method or pass the active scope explicitly within that operation. Use a typed result preserving the original data shape. A non-capable caller must decline fresh work before its factory. Never retry a side effect to determine provenance.

| Producers and consumers | Provenance, authority, earliest valid end and migration |
| --- | --- |
| Function families, libraries, namespaces, registries, params, module hooks | Borrow captures and arguments. Registrars own configured services. Use the conditional request for fresh work. Validate cached arity and receiver before invocation, discard failed warmup bindings. Keep before/after/close services in their own lifecycle. |
| Value, type, hash, comparison, arithmetic, clone and copy | Borrow for metadata, pure data, formatting, unwrap, copy and equality. Use private scratch for comparisons. Request independent clone or arithmetic backing and publish before escape. Roll back a declined operation before reflected fallback. Avoid error-erasing clone helpers. |
| Get/Lookup, At/LookupAt, MATCH, first/last/find, keys, values and views | Native reads borrow. Add typed steps only at independently acquiring implementations. Resolve once, preserving absence versus present None. Carry through SDK views, option readers, predicates, dynamic receivers, scalar length and membership paths. |
| Append, insert, set, concat, merge, remove, clear, sort, snapshots and storage | Writes lend even on partial failure. Publish dependencies before opaque writes or predicates. Removed values and shallow snapshots remain loans. Provider storage managers own stores to their declared shutdown. Independently acquired outputs need requests. |
| Factory, destination, filter, slice, reverse, shuffle, object merge | Plain in-memory destinations need no grant. Reserve for a declared external factory. Keep construction private through population unless exposure happens earlier. On failure settle the prefix, on success publish backing. Migrate wrappers that hide destination declarations. |
| Iterable, iterator, spread, FOR, COUNT, ForEach, conversions and SDK decode | Resolve one declaration. A borrowed iterator ends without close. A fresh cursor is private to traversal. Forward the wrapped grant. An already-open ForEachIter argument is borrowed. Migrate each consumer, including conversions to list, map, integer and float. |
| Next, predicates, streams and messages | Request independent key and value acquisitions separately from the cursor. Snapshot overwritten buffers before the next read. Publish escaping backing. Keep queued views provider-backed or copied until consumption. Do not execute control hidden inside message data. |
| Queryable, QueryFunc, flattening and modifiers | Use a distinct step method to avoid incompatible Query signatures. Propagate it through list iteration, length, At and default ONE/COUNT/EXISTS. Settle a count-only list locally. Publish the parent before returning a dependent selected child. |
| Observable, Subscribe, WAITFOR, grouped waits and dispatch | Borrow declared streams, reserve each fresh arm before starting. The reader shares the subscription duty. Join and retire arms at wait exit. Event payload and options are loans. Publish before retaining dispatch or acquiring access in callbacks. |
| SDK binders, helpers, proxies, Encode/Decode, ValueOf | Borrow ordinary targets. Keep normalization for data only. Forward steps through mapping, proxy and iterator wrappers. Admit fresh children before setting partially visible decode destinations. Direct callers supply scope explicitly or own standalone work. |
| JSON, MessagePack, custom codecs, hooks and raw materializers | Borrow visited values and synchronous I/O. Request private traversals and publish new backing against the detached result before exposure. Preserve configured decorators, pre/post order and failure prefixes. Context-free marshalers can only borrow or self-settle. Direct decoding needs its own named owner for independent outputs. |
| Debug descriptions, child pages and evaluation | Read only stable, supported stop data. Decline lazy or acquiring getters. No consumption, scope extension or permission issuance. Resume runs actual code. Completion uses the same result conversion route. |

### Traversals and nonlocal exits

Preserve the [grant distinction](../resource-ownership.md#producers-and-short-lived-operations) across every caller. An undeclared Iterate promises a loan. An undeclared Subscribe promises a new subscription. Audit and convert contrary legacy implementations explicitly before activation. Neither `io.Closer` nor equality with the source conveys ownership. A published self-iterator lends itself to FOR and COUNT. Ending either traversal does nothing to the source. Its actual owner releases once. An independent cursor over the same backend requires its own grant.

Install a private guard before the first read. Keep it for continue, a same-region catch and a debugger pause. Pop exited guards innermost first on all-EOF exhaustion, break, LIMIT, conversion or read failure, caught jump out, frame exit, tail replacement, cancellation, panic and termination. A mixed EOF tree is a failure. Restore only the surviving outer depth before the next instruction. Use verified control-flow targets, with compiler and loader metadata only if needed. Never search forward for a matching register at each open. Preserve original FQL results across None, Basic and Full.

For grouped waits keep concurrent startup and declaration-order semantics. On partial setup failure, match, timeout or cancellation, stop further starts, signal siblings, join every launched worker and drain successful arms including late successes. A worker returning after cancellation cannot publish. A stream reader never duplicates the subscription close.

### Provider examples

| Case | Smallest valid lifetime and evidence |
| --- | --- |
| HTTP and memory HTML | Close the response body after reading or parsing, including oversize and error paths. Bytes and copied DOM survive. Lend the host transport. The [loopback test](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/providers.md) observed the close by the next callback. |
| SQLite connection, rows and transaction | OPEN publishes the connection. Scanned rows become copied data and close locally. BEGIN on a loan publishes a separate rollback duty. Explicit commit or rollback ends the transaction. Disposal must never undo a commit. An owned connection may instead retire bounded children internally. Do not assign the same rollback twice. Verify with a second connection and a subsequent write. |
| CDP page, HTML node, DOM subscription | Publish page or dedicated driver through last raw use. A child borrows its document generation. Navigation may invalidate it earlier. Retire the subscription at wait exit. A managed page close alone left a target until driver close. Never close an application driver to retire one result. [Scripted driver](https://github.com/MontFerret/ferret/blob/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c/html.md) and [live targets](https://github.com/MontFerret/ferret/blob/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1/providers.md) establish different facts. |
| Independent modules | Each producer accepts the same scoped protocol. No VM type switch for database, HTTP or browser. Test database then page and the reverse. A fixed pair suffices for a closed deployment. Uncoordinated modules need the common disposal boundary. Providers must specify quotas, invalidation, late-work handling and parent shutdown. Without evidence, restrict the domain or require detached data or a genuine lease. |

## Results, diagnostics and shutdown

- **Raw** use is caller-serialized. Materialize is terminal even on failure. Arm disposal before any hook or conversion. Reject reentrant close during conversion and reject a second conversion. Keep accepted conversion grants until raw close even on error or panic. First close invalidates the root, then drains. Recursive close after invalidation and later closes return nil. VM reuse, shutdown or a second result cannot spend the first result's capacity.
- **Native and Universal** preserve [output timing](../runtime.md#output-lifecycle). Before entry, admission failures return directly. After entry, terminal failures go through output. After-run hooks see the primary outcome before encoding. Preserve the caller's encoding context, hook order, exact successful length and nonempty prefixes of unknown total length. Close raw before returning detached output. Collect transfers bytes, Consume lends until return. External Close cancels and waits for admitted callbacks and finalization. Keep argument and canceled-context checks in their existing order. For otherwise valid reentry return `ErrInUse` during delivery and `ErrClosed` during closure or finalization. Never wait for one's own callback. Output.Close replays only the cleanup component.
- **Debugger** holds execution across stops, including error stops. Rejected resume preserves references. Admitted resume and termination invalidate them. On completion use the active start or resume context, dispose raw before after-run hooks, and retain detached content even alongside a fault where available. Abandonment drains immediately. In either embedding, close hooks run while services are live. Attempt all cleanups, restore permits and discard unusable VMs. VM, engine, plan, native session and retained-debug Close replay their stored lifecycle outcome. Repeated pool close returns nil.
- **Failure** keeps the work error first, then independent cleanup occurrences in physical attempt order, including repeats. Return a single unchanged error when alone. Preserve `errors.Is/As`, cancellation and cause. Isolate each cleanup panic as a structured payload and stack with error unwrapping. Recover or propagate the primary panic per entry policy, rethrowing the original payload after cleanup. Never retry a release. A callback must not synchronously await its enclosing Close.
- **Routing** sends a failed attempt's combined error to its owning recovery boundary. If recovery suppresses it, report otherwise lost cleanup occurrences there. Never turn successful work into a retry because of secondary cleanup. Report otherwise unassigned private faults synchronously at operation exit, also on success, void disposal or propagating panic. Use the originating execution's reporter with guarded standard-log fallback for absent or panicking reporters. Route VM and engine configuration through sessions, debug execution and detached results. Reporters must tolerate concurrent calls. The reporter belongs to the operation or disposal that can produce the fault. Keep its route through in-flight settlement only. A standalone helper reports through its own explicit route or fallback. No late lookup from plain contexts, no deposit into a later attempt and no duplicate delivery through raw close. Keep promised returnable errors on their existing channels. For example, a ForEach close error remains a traversal error and a private codec cursor error stays with encoding. A published source’s release error belongs to result disposal. Replaying a documented Close outcome is distinct from reporting again.
- **Bound** supplemental storage by reporting at source. No cross-attempt queue, sampling or silent truncation. An individual drain still needs space for the failures it must return, including retained error payloads. Provider blocking, an unbounded external reporter, retained caller contexts and arbitrary Go side effects lie outside this guarantee. Exact delayed delivery for unlimited distinct private failures would require a changed timing, storage or workload contract.
