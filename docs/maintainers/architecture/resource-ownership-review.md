# Resource ownership review for Ferret 2.0 Beta

## 1. Executive summary

**Task 2.7a, proposal for maintainer review.** The audited and review-policy revision is [8a2f8ac0][base]. The [runtime guide](runtime.md) remains the current architecture reference. The two approved directions for this investigation are that storage in an opaque host container does not itself accept ownership, and that VM-owned resources in supported native results must remain usable until the raw result closes and close automatically. The choices in §§9–13 require review before implementation.

Three factory calls in the discarded COLLECT reproduction returned three distinct open resources. All three were still open after the raw result and VM closed, at every optimization level. A scalar COUNT that stores only an integer lost its three input resources the same way. Conversely, returning a caller-owned parameter through native or Universal output caused encoding to close it before the caller collected the output. A successful singular WAITFOR called Close twice on one subscription. These failures require changes at acquisition and cleanup boundaries as well as at storage instructions. [COLLECT][i1124] · [COUNT][i1139] · [output][i1133] · [subscription][i1136]

**Recommendation.** Register each acquired obligation once at its producer. Keep authority with the execution across registers, calls, and storage. Move the remaining obligations to a successful raw result. Close them on failed execution. Distinct, operation-local temporaries such as cursors can release earlier when their acquiring operation knows they cannot escape. This gives the result its own lifetime without inspecting an opaque graph. It also has a measurable cost. A scalar-result loop kept 16, 64 and 256 distinct handles open for the corresponding input sizes until result closure. Approval of a boundedness policy is a separate Beta decision.

## 2. Existing ownership architecture

| Term | Meaning in this review |
| --- | --- |
| Resource identity | One underlying obligation to release a live acquisition. Multiple Go values can represent that obligation. |
| Value identity | The particular runtime value a caller observes. FQL equality, hashing and shallow copying have their own contracts. |
| Reference identity | The particular pointer, wrapper, register slot, cell handle, container entry or debug reference used to reach a value. |
| Reachability | A path allows code to access a value. Removing the path can leave a live obligation. |
| Mutability | A capability permits changes to stored values. A successful mutation establishes what the receiver stored or computed. |
| Ownership | Authority and duty to settle one acquisition. The owner must be identifiable even when the value is unreachable from the result. |
| Borrowing | Permission to use a resource while its owner's lifetime permits. |
| Ownership transfer | A current owner authorizes an identified receiver, which accepts responsibility at a specified commit point. |
| Lifetime | Interval during which a value, handle or resource may be used. A debugger reference, VM, execution, result and underlying resource can all have different lifetimes. |
| Cleanup responsibility | Who calls Close, at which boundary, what happens on failure, and who reports the outcome. Exactly once here means one authorized attempt per acquisition, including a failed attempt. |

The [memory package][memdoc] describes a deliberately frame-local policy. `OwnedResources` maps keys to closers. `AliasTracker` counts known direct aliases in the active frame. A saved call frame holds both tables. `DeferredClosers` accumulates pending cleanup for a run. `CloserSet` supplies ordered insertion, deduplication and joined errors for deferred cleanup and results. None of these tables is an inventory of all objects reachable from a value. The engine has an independent named manager for infrastructure. The encoder can add closers to the result. Iterators, stream wrappers, factories and debug services can also call Close directly. These authorities control different lifetimes, with several overlaps documented below. [Frame][frame] · [track][owned] · [aliases][aliases] · [defer][deferred] · [close set][clset] · [engine manager][manager]

## 3. Ownership-transition inventory

Rows group equivalent instruction variants. The first column links to the audited implementation. “Deferred” means that the closer may remain live until a successful result closes or a failed execution drains it.

| Origin or instruction family | Current owner → receiving owner and surviving references | Boundary, cleanup and failure behavior |
| --- | --- | --- |
| [Host registration][registry], [SDK binding][sdkreg], [parameter load][params], [host calls][hcall] | Host → host for a loaded parameter. Successful ordinary/protected host-call outputs enter the active frame as produced values. Arguments may alias the result. An output paired with an error never reaches the produced write. An SDK HostValue has its own wrapper hash and does not forward the target’s Close or ResourceID. | The callable signatures carry value and error only. A fresh nested child of a host-created value is also invisible to direct tracking. Host rollback on acquisition failure and disposition of echo/opaque results need an explicit contract. |
| [Query, query-one, count and exists][query], [query defaults][querydef], [copy and clone][clone] | Query and query-one mark a successful output produced. Exists/count feed borrowed scalar writes. The default one/count/exists helpers can select a child or measure a list supplied by the query producer. Clone and Copy can create values or preserve references according to the implementation. | Inspect the producer contract for a returned list, selected element or copy. Default projection helpers do not establish cleanup of a closable temporary result. Host query/copy provenance remains unresolved. |
| [Constructors and VM values][datasetop], [registers][writes], [member reads][reads] | Constants, parameter loads, iterator yields, and ordinary member reads introduce references. Native arrays and objects and internal DataSet/FastObject skip direct tracking. Closable VM-created cursors, streams, collectors and sorters enter as produced. Moves can add a known alias. | Replacing/clearing a tracked slot can move its last counted closer to deferred. Scalar fast paths, including direct register stores, do not constitute an ownership protocol. There is no global closed-key tombstone. A discarded deferred closer normally follows the result even for a scalar root. |
| [Mutable capture and cell operations][cells], [frame destruction][unwind] | Active-frame-owned value → same owner while a cell holds it. The cell store contains values and token-checked handles. A callee can borrow an outer handle. Cell creation/load/store adjust counts only for keys owned in the active frame. | Frame teardown deletes its created handles and adjusts aliases. An invalid handle faults. Reinstating the caller restores its tables. Capture and register identity are distinct from resource identity. |
| [Call, recursion, tail call][call], [return and unwind][unwind] | Ordinary calls save the caller's registers, cells and ownership tables, borrow argument references, and start fresh callee tables. Return extracts a direct owned return key into the caller and drains other callee entries. Tail replacement extracts surviving direct argument keys, drains the rest and rebuilds aliases, for reused and newly acquired windows. | Protected unwind drains frames up to the recovery boundary and restores the caller. Unprotected errors drain the active and saved frames. Windows and scratch scrub references. Native collection contents receive no special return transfer. Invalid arity/window fails before normal frame entry. |
| [Compiler projections][proj], [SORT snapshots][sortlower], [loop cleanup][loop], [optimizer liveness][live], [tail eligibility][tailopt] | The compiler emits moves, temporaries, cells, pushes, aggregate updates and cursor closes. SORT can box hidden mutable bindings. UDF tail eligibility excludes unsafe local-cell forwarding. Full may coalesce register slots. | Operand lifetime must preserve language-visible arguments. A last register reference or lexical scope exit is insufficient evidence for release across container or host aliases. Emitted opcode traces in §6 distinguish generic and fused lowering. |
| [Push, keyed push, native append, reducers][sinks], [collector][collector], [aggregate][aggregate], [sorter][sorter], [buffered result list][dataset] | Successful `OpPush` / `OpPushKV` retire direct value or key/value. `OpArrayPush` retires its element. Group projections and sorters store references. DataSet may suppress a duplicate. Key-only, counting and no-op collectors can ignore inputs. Fused updates retire operands even when COUNT stores only an integer. | Native arrays and entries have no element-close authority. Collector and sorter close methods clear state and may close their backing collection when closable. They do not settle arbitrary members. Failure before retirement leaves the frame owner, subject to earlier successful writes. |
| [Object construction, setters and deletes][set], [array][array], [object][object], [spread][spread] | ObjectSet/Const stringify a key and retire the stored value. SetIndex/Key/Property and constant variants retire successful value writes on native and capable host destinations. Overwrite/delete can remove the last reference. Spreads copy/merge entries through native, snapshot or host traversal and contain no general adoption step. | Mutable arrays, shaped/dictionary objects, multiple containers and cycles hold aliases. Deletion, replacement, Clear, and deduplicated insertion have no general element finalizer. A host write can retain a reference before returning an error. |
| [Iteration and loop close][iterop], [iterator wrapper][wrapiter], [conversion][conv], [ForEach][foreach], [SDK decode][decode], [codec iterator][codeciter] | Iterate returns a cursor, which may be the source, a wrapper around it, or an independent acquisition. VM wraps closable cursors and later explicitly closes the wrapper. Yields are borrowed by the loop. ForEach and SDK own traversal cleanup where they recognize a cursor. Codecs distinguish shared source identity from a distinct cursor. | Early exit, EOF, read error and host panic have different cleanup paths. Conversions, self-iterators and panic during traversal have reproducible gaps in §5. ForEachIter borrows an already acquired cursor. |
| [Singular wait][wait], [stream and iterator][stream], [group setup][group], [group arms][arms] | Subscribe → produced stream wrapper → produced iterator. Both singular wrappers can reach the same subscription. Group setup owns each successful arm until a group value accepts it. Group iterator and arm controller share group state. | Group setup cancels peers, waits, attempts partial closures and retains panic/error precedence. Group arm close uses sync.Once per arm. Singular matching, exhaustion, and early exit can differ. Distinct vs shared host-returned subscriptions across arms is an open provider contract. |
| [Explicit close][explicit], [run success and failure][finish], [result][result] | Explicit close extracts from the active table, falls back to a direct io.Closer, clears the slot and calls Close. On success the VM moves a directly owned root and all remaining/deferred closers to the result. On failure it drains frames and deferred closers. | Re-encounter through an alias or a second producer is possible. Explicit close cannot remove a callback from a separate wrapper or independent result. Result.Close marks closed and clears Root first, then attempts registered actions. Subsequent calls return nil. |
| [Materialize and adoption][result], [native materializer][materialize], [discovery][discovery] | Result owns successful Materialized.Closers and explicit AdoptValue/AdoptCloser. The encoder pre-hook or built-in discovery can add observed values. Built-ins also scan stored concrete arrays/objects with cycle protection and discover yielded values during normal traversal. | Materialization is one-shot including failure. Returned closers accompanying a materializer error are ignored. Already explicitly adopted closers remain with the result. Missing codec can fail before discovery. Encoding and close failures travel separately. |
| [Factory][factory], [stdlib destination rollback][reverse], [map construction and mutation][merge] | A successful Factory.New transfers the new outer collection to its caller. On construction error the factory owns rollback. Copying/retaining an element is a separate act. Reverse, shuffle and immutable merge release incomplete closable destinations on returned population errors. Mutable variants can return the original target. | Successful population returns the outer value to the caller. Borrowed source elements retain their original owner. A mutable host function returning its input has the same provenance problem as an echo function. |
| [Engine bootstrap][bootstrap], [manager][manager], [session admission][acq], [pool][pool], [execution][execution] | Configuration → bootstrap → engine for owned infrastructure. Host-supplied network is borrowed. Session obtains a permit and VM, borrows engine services and owns a replacement filesystem. A plan owns idle VMs. Session.Run materializes and closes the raw result before publishing detached bytes. | Rollback releases acquired infrastructure, VM and permit as applicable. Plan close drains idle VMs. Checked-out VMs return on session release. Pool.Release discards an eviction/closed-pool VM.Close error. Caller-created children require caller-ordered shutdown. See §8 for hook panics. |
| [Debugger execution][debugvm], [inspection and termination][debuglife], [Universal adapter](universal-api.md) | Stopped debug registers and handles borrow live values. Resume/termination invalidates inspection references. Terminal debug execution passes a VM result to materialization, then closes it. UAPI delegates native execution and output. Wrap borrows its engine, New owns its engine. | Raw native results and detached outputs therefore have different close boundaries. Debug sessions own their retained execution and services until teardown. Offset references, remote page tokens and output buffers have no authority to close a query resource. |

## 4. Resource identity

`runtime.Resource.ResourceID` identifies a live resource across wrappers. The public contract requires a stable ID unique among concurrently tracked resources. The key contains only the unsigned integer, across concrete types. Separate `sdk.IDGenerator` instances can each return 1. Hosts sharing an execution or result must coordinate ID allocation. A result remains a live authority across VM reuse. [Public resource contract][audit-resource] · [Key resolution][audit-key] · [SDK generator][audit-gen]

| Representation or event | Audited behavior | Guarantee or host responsibility |
| --- | --- | --- |
| Resource behind different interfaces, pointers, or non-comparable wrappers | Equal IDs yield one key. Wrappers that omit the underlying ID can create independent keys. | Forward the stable ID for aliases of the same obligation. Define the relationship to the underlying owner when a wrapper owns a separate lease. |
| Collision, zero and reuse | The public contract does not reserve zero. Two live physical resources reporting zero collided. `Result` adopted only the first. Tracking the second in a frame replaces the earlier entry. Another result accepted the same ID after the first closed. | Concurrent collisions violate host uniqueness. Recycle only after the former obligation and retained results are settled. The internal nonzero comment differs from the implementation. [Frame table][owned] · [Result set][clset] |
| Plain comparable `io.Closer` | Go interface equality includes dynamic fields. Pointer aliases generally match. Distinct by-value instances can compare equal. Adopting one comparable struct twice with tag `0` closed once. With a NaN tag it closed twice, since the key failed to equal itself. | Deduplication requires stable, reflexive equality identifying one obligation. Comparability alone is insufficient. Use `runtime.Resource` where value equality differs from resource identity. [Key resolution][audit-key] · [Identity replay][vmprobe] |
| Plain non-comparable closer | The frame declines acquisition. Explicit adoption appends an unkeyed closer on each call. Adopting the same slice-backed closer twice made two close calls. | This representation cannot promise automatic VM ownership. Hosts can expose a keyed wrapper or explicitly adopt a known obligation once. [Key resolution][audit-key] · [Adoption][clset] |
| Nil, typed nil and closed values | A nil interface is skipped. A typed-nil pointer reached its host `ResourceID` implementation and dereferencing it panicked. No general closed-state check occurs. Two explicit `OpClose` instructions on aliases called the physical closer twice. | Require live usable values at acquisition. Decide invalid-value reporting, terminal re-acquisition and repeated explicit-close semantics. The alias reproduction is hand-authored bytecode. [Key resolution][audit-key] · [Close instruction][explicit] |
| Overlapping results | Distinct direct handles survived VM or pool shutdown and closed once per result. Returning one physical handle as newly acquired in two runs registered it twice. Closing one result invalidated access through the other. | Keys support local deduplication. Independent owners require distinct leases or an agreed borrowed-return protocol. [Result][result] · [Replay][vmprobe] |

## 5. Findings and issue ownership

**High** severity identifies silently repeatable leaks or premature release on public paths. **Medium** identifies failures requiring a specialized joined error or a panicking host. The [runtime contract](runtime.md#resource-ownership) preserves borrowed values and calls for exactly-once cleanup of discarded owned resources. The [memory package][memdoc] describes the historical rule that storage forfeits frame ownership. OW-01 through OW-12 and OW-15 are confirmed production defects. Section 6 distinguishes tests of proposed contracts from observations of the audited implementation.

| Finding, severity and owner | Existing rule and minimal observation | Intended outcome, repair and compatibility |
| --- | --- | --- |
| OW-01 · High · [Discarded COLLECT][i1124] | `PUSHKV` retires its two inputs. The group collector stores projections in native arrays and can close only group backing storage. Three resources projected under key 7 received zero closes when only `[7]` escaped. [Insertion][audit-collect] · [Collector close][audit-groupclose] | Retain the execution obligation across grouping. Qualify discarded, escaping and shared projections together. Migrate hosts that currently clean escaping members manually. |
| OW-02 · High · [Native members][i1131] | `RETURN {x:RESOURCE(1)}` exposed the original open handle. Raw result close, repeated close and VM shutdown left it open. Nested/spread/cyclic arrays, UDF lists and sorted results reproduced this. Replacing then deleting two handles lost both. Failure or cancellation after insertion also lost ownership. [Array write][audit-array] · [Result handoff][finish] | Retain VM acquisitions across native writes and settle them on failure or result close. Raw callers need no recursive scan. Qualify old manual adoption, close order and tests pinning zero closes after storage. |
| OW-03 · High · [Opaque host writes][i1132] | A host setter accepted `dest.x=OPEN()` without accepting cleanup. The VM retired its obligation and the handle never closed. A separate opaque SetAt accepted index 3 and also left the same handle open after shutdown. A rejection retained VM ownership. A setter storing the value before returning an error retained an alias closed by run cleanup. [Setter dispatch][audit-set] · [Retirement][audit-retire] | Keep the VM responsible after writes. Hosts can use borrowed references through the applicable lifetime. Migrate hosts depending on implicit transfer to an explicitly authorized and accepted transfer. |
| OW-04 · High · [Encoded borrowed values][i1133] | Raw `RETURN @p` closed a caller-owned parameter zero times. Native and Universal JSON, MsgPack and decorated JSON produced correct bytes and closed the parameter during `Run`. Nested duplicates closed once. Marshaler failure also closed it. Discovery registered observed values with the result. [Discovery][discovery] · [Materializer][materialize] | Accept owned acquisitions and codec-created temporaries by provenance. Preserve codec temporary rollback. Review custom pre-hooks relying on automatic discovery. |
| OW-05 · High · [Source/cursor aliases][i1134] | A FOR wrapped a self-iterator as independently closeable. A borrowed source closed once. A produced source closed twice, and an access after the loop failed. A distinct cursor closed once. ForEach and SDK decode also closed a self-returning input. Existing SDK tests require that close and its error. The VM double-close violates its lifecycle promise; unifying SDK/ForEach and codec semantics needs compatibility approval. [VM wrapper][audit-wrap] · [ForEach][audit-foreach] · [SDK][audit-sdkiter] · [Codec][audit-codeciter] | Define when `Iterate` borrows a source or acquires a distinct cursor. Use that rule across consumers and retain early release for independent cursors, including host implementations. |
| OW-06 · High · [Runtime conversions][i1135] | `ToList`, `ToMap`, `ToInt` and `ToFloat` opened a distinct cursor, read twice and closed zero times. The collection conversions also leaked it on a read error. Their loops have no cleanup step. [List/map][audit-conv] · [Integer][audit-int] · [Float][audit-float] | Release acquired cursors on all exits and preserve primary conversion failures. Decide how a new close error affects callers. |
| OW-07 · High · [Singular WAITFOR subscription][i1136] | A matched event caused one subscription and one read. The cursor and stream wrapper both closed the same stream. A rejecting second close made result closure fail after a correct match. The exhausted control closed once. [Stream][audit-stream] · [Cursor][audit-streamiter] | Give the subscription one authority and define cursor borrowing. Preserve successful results and qualify match, exhaustion, error and cancellation. |
| OW-08 · Medium · [Panicking cleanup][i1137] | The first of two result closers panicked. The second never ran and retry returned nil. During failed execution a panicking closer displaced the execution fault, then VM shutdown invoked it again. Ordinary returned close errors allow remaining entries to run. [Close set][clset] · [Run cleanup][audit-end] · [Result][result] | Consume the obligation before invoking host code, continue draining, and preserve both the primary and cleanup outcomes. Agree the outward panic policy and qualify existing returned-error precedence. |
| OW-09 · Medium · [Mixed EOF][i1138] | A VM cursor returned `errors.Join(io.EOF,fault)`. `FOR` reported success because `errors.Is(err,io.EOF)` matched. Runtime traversal checks that all causes represent exhaustion. [VM iteration][audit-eof] · [Runtime exhaustion][audit-alleof] | Use the same exhaustion rule for ordinary and timed iteration. Preserve independent read errors with cleanup. A caller formerly receiving a partial successful result will see the fault. |
| OW-10 · High · [Scalar aggregate inputs][i1139] | `COLLECT AGGREGATE n=COUNT(RESOURCE(i))` returned `[3]` with three opens and zero closes. `AGGUPD` retires its argument although COUNT stores just an integer. Grouped fused and generic reducers also leaked the inputs. [Aggregate dispatch][audit-agg] · [Numeric state][audit-aggstate] | Treat evaluation and reduction as uses of each value. Retain the cleanup obligation. Preserve numeric semantics and the scalar fast path while qualifying fused and unfused selectors. |
| OW-11 · Medium · [Traversal panic][i1140] | `RETURN [...@src]` acquired a distinct host cursor. An ordinary read failure closed it once. A panic at the same read skipped the post-loop close, leaving the cursor open after VM shutdown. The outer VM cannot find this acquisition. [Spread][audit-spread] · [ForEach][audit-foreach] | Install local cleanup immediately after acquisition under the agreed self/borrowed rule. Preserve the original panic or converted execution error according to the caller's panic policy. |
| OW-12 · Medium · [Session close hooks][i1141] | With one permit, ordinary and debug close hooks that panicked prevented its release. Repeated close returned nil and a later session timed out in virtual time. Non-panicking controls readmitted immediately. Both paths run hooks before later cleanup. [Ordinary session][audit-closehook] · [Debug services][audit-debughook] | Guarantee service, VM and permit cleanup across hook invocation. Preserve the chosen outward panic policy. The permit loss was directly measured. Skipped service callbacks follow from source ordering and need independent tests. |
| OW-13 · Medium · [Cleanup-error reporting][i1081] · documented limitation | Failed raw `Run` calls `endRun()` and ignores returned cleanup errors. The execution fault stays visible while its closer's sentinel disappears. `Result.Close` on success returns cleanup errors. The existing tail-call failure test checks that the run fault survives and the cleanup sentinel disappears. Pool eviction/release also lacks an error channel. [Two-error control](../../../pkg/vm/tail_call_test.go) [Run cleanup][audit-end] · [Pool][pool] | Choose `errors.Is` and join semantics for failed execution, cancellation and pool disposal. Test primary-error matching and panic propagation for compatibility. |
| OW-14 · High · [Host result provenance][i1079] · missing contract | `RETURN ECHO(@p)` closed the same caller-owned pointer once at result close. `RETURN @p` left it open. `BOTH()` returning a fresh value and an error received zero closes because the VM ignores the output. A `(Value,error)` return carries no ownership disposition. [Host signature][audit-hostfn] · [Host success][audit-callresult] | Decide compatible declarations for owned, borrowed and failure results. Identify who rolls back partial acquisitions. Include nested native and opaque outputs and shared singletons. |
| OW-15 · Medium · [Comparable non-reflexive identity][i1142] · confirmed production defect | `TestOwnershipAuditVMIdentity` adopted the same comparable by-value closer twice. The zero-tag control closed once. The otherwise identical NaN-tag value closed twice. Go accepts it as a map key but lookup never finds the prior entry. [Key resolution][audit-key] · [Close set][clset] | Admit a compatibility key only when it can reliably identify the same obligation. Decide the rejection/fallback and diagnostic for existing by-value closers. Require an explicit stable ID where this representation cannot deduplicate. |

| Additional classification | Finding, evidence and disposition |
| --- | --- |
| Architectural design deficiency | **OW-16, high**. Deferral to result closure gives cleanup a boundary but leaves 16, 64 and 256 open handles at the corresponding loop sizes even for a scalar result. All closed once at result close. Specify early settlement for operation-local temporaries and a boundedness policy. These counts measure open handles. Heap and external storage limits need separate qualification. [Run handoff][finish] · [Resource management][i1081] |
| Unsupported operation or host precondition | **OW-17, medium**. Simultaneous colliding live IDs violate the host uniqueness guarantee. Automatic frame tracking declines plain non-comparable closers with no ID. Document that limit, typed-nil handling and the supported adoption domain separately from OW-15. [Key resolution][audit-key] · [Resource management][i1081] |
| Intentional supported behavior | **OW-18, informational**. Raw direct owned values remain open through VM shutdown and close once with the result. Direct borrowed parameters stay open. Authorized adoption and one-shot materialization, including failure, are separate lifecycle operations. Retain these controls through remediation. [Result][result] · [Resource management][i1081] |
| Verification deficiency | **OW-19, medium**. The existing COLLECT fixture adopts every handle before inspecting the output. It qualifies explicit adoption and closure phases. Pair it with automatic raw transfer tests when addressing OW-01/02. [Existing probe][audit-oldprobe] · [Specification framework][i1117] |
| Unconfirmed hypothesis | **OW-20, medium**. Same-key overwrites and borrowed writes update frame alias counts asymmetrically. An externally observable optimizer-specific premature close on these paths remains unconfirmed. Pair register reuse and shared-cell unwind or tail calls with independent access assertions before assigning a production defect. [Register writes][writes] · [Resource management][i1081] |

## 6. Reproducible evidence

The evidence targets [8a2f8ac0][base], Go 1.27.4, darwin/arm64, Darwin 25.6.0, `CGO_ENABLED=1`, no active Go workspace. Overlays add virtual test files. FQL probes select ordinary None, Basic and Full explicitly. Four session hook controls exercise setup/teardown without executing FQL. The raw escaping-resource probes use zero test-side adoption. Identity and explicit-adoption controls exercise adoption deliberately.

| Replay and expected exit at the audited revision | Independent observations and scope |
| --- | --- |
| [FQL ownership][fqlprobe], 1 | 93 leaves, 31 per verified optimization level. 30 passed, 63 violated the target contracts. All 30 positive controls passed three repetitions. Each fixture records acquisition, pointer and ID, accesses and per-handle close phases through result and VM shutdown. |
| [Iterator contracts][iterprobe], 1 | 21 leaves. Four passed and 17 failed the stated cursor contracts. Nine direct Go runtime/SDK cases and 12 FQL cases cover distinct cursors, self-iterators and subscriptions. Positive controls require one close on an independently acquired cursor. |
| [VM baseline][vmprobe], 0 | 69 leaf tests passed, 78 named outcomes including parents. Descriptive assertions capture observed counts, including defects. Cases cover identity, errors, panics, successful/rejected/partially mutated host writes, overlapping results, bytecode explicit-close aliases, singular WAITFOR, native and opaque host-returned containers, and opaque indexed writes. |
| [Public embedding][embedprobe], 0 | 79 observational leaves passed. 69 compare raw/native/UAPI across levels, six hold overlapping pooled results and four use virtual time for session-close hooks. Correct encoded bytes can coexist with a wrongly closed parameter. A missing codec failed before discovery, leaving a nested owned member open after output and engine shutdown. |

For #1124, `RETURN FOR i IN 1..3 { LET h=RESOURCE(i) COLLECT g=7 INTO hs=h RETURN g }` returned `[7]`. The raw path recorded three separate zero-close counts after both result and VM closure. The original `spec.Run` reproduced the bytes `[7]` and the same counts after both closes. Returning `[g,hs]` exposed all three original open handles in order. Raw result closure still released none. Direct `RETURN RESOURCE(1)` released exactly one. [Original report][i1124] · [FQL replay][fqlprobe]

Run from the audit branch root. The following commands install one temporary Go overlay referring to all four checked-in fixtures. Run each `go test` separately to observe all outcomes, including the two expected nonzero exits.

```sh
scratch=$(mktemp -d)
python3 - "$scratch/overlay.json" <<'PY'
import json, pathlib, sys
root = pathlib.Path.cwd()
evidence = root / 'docs/maintainers/architecture/resource-ownership-evidence'
files = {
    'test/integration/vm/ownership_review_test.go': 'fql_test.go.txt',
    'test/integration/vm/ownership_audit_iterator_test.go': 'iterator_test.go.txt',
    'pkg/vm/resource_ownership_audit_test.go': 'vm_test.go.txt',
    'ownership_audit_embedding_test.go': 'embedding_test.go.txt',
}
replacement = {str(root / target): str(evidence / fixture) for target, fixture in files.items()}
pathlib.Path(sys.argv[1]).write_text(json.dumps({'Replace': replacement}))
PY
go test -overlay="$scratch/overlay.json" -count=1 -v -run '^TestOwnershipReviewFQL$' ./test/integration/vm
go test -overlay="$scratch/overlay.json" -count=1 -v -run '^TestOwnershipAudit(RuntimeIterators|FQLIterators)$' ./test/integration/vm
go test -overlay="$scratch/overlay.json" -count=1 -v -run '^TestOwnershipAuditVM' ./pkg/vm
go test -overlay="$scratch/overlay.json" -count=1 -v -run '^TestOwnershipAudit(Embedding|PooledResults|SessionClosePanic)$' .
```

To isolate #1124, use the first command with `-run '^TestOwnershipReviewFQL$/(none|basic|full)/^(discard_collect|materialize_discard)$'`. All six leaves failed on the audited revision. Descriptive expectations pinning defects must change when their repairs land. The fixtures establish lifecycle events. Heap usage and arbitrary host implementations were outside these measurements.

## 7. Host and native container contracts

**Approved.** A successful write through `Appendable`, `KeyWritable` or `IndexWritable` does not transfer ownership. **Proposed.** An opaque receiver may borrow a stored reference for the producing execution's lifetime. A receiver that mutates and then returns an error may still hold a reference. In either case, the execution keeps responsibility for every resource it acquired. Replacement, deletion and failed writes have the same ownership rule. An opaque receiver needing a longer lifetime must obtain its own independent acquisition or an authorized transfer. [Runtime capabilities](../../../pkg/runtime/collections.go) · [Storage interfaces](../../../pkg/runtime/storage.go)

**Approved.** A VM-owned resource escaping through supported native storage stays usable while its raw result is open and is cleaned up by closing that result. **Proposed.** Cover `runtime.Array`, `runtime.Object`, VM-shaped objects (`data.FastObject`) and native buffered query results (`data.DataSet`), including nested, shared and cyclic storage, by registering obligations at acquisition. Appending, setting, spreading, removing or overwriting an entry changes references. None of these operations creates a new obligation. Grouping, aggregation and sorting can drop a value, retain it or compute a scalar; all three cases preserve the acquiring party's obligation. The execution can transfer its outstanding obligations to the result without a graph walk. In the raw `RETURN MAKE_BOX()` probe, the host returned either a native array or an opaque wrapper. An independently recorded fresh child and a borrowed child each stayed open through result and VM closure at all three levels. Host-side cleanup followed observation. The returned shape alone cannot distinguish who acquired the child. By contrast, a prior VM-known acquisition remains the execution’s duty if a later write conceals it. [Array](../../../pkg/runtime/array.go) · [Object](../../../pkg/runtime/object.go) · [Current frame policy][memdoc]

**Documented.** Host parameters remain borrowed when they are stored, returned or materialized. A host function currently communicates `(Value, error)`. Under all three optimizer levels, raw `RETURN PASS_HANDLE(@p)` closed the caller's handle once; raw `RETURN @p` kept it open. A zero-argument host function can return an externally owned singleton just as easily as it can create a resource. Comparing a return to immediate arguments would protect only some aliases. [Runtime guide](runtime.md#resource-ownership) · [Function signatures](../../../pkg/runtime/function.go) · [Host call][hcall] · [Embedding probes](resource-ownership-evidence/embedding_test.go.txt)

**Decide.** Producer provenance can be declared per registration for always-borrowing or always-producing functions, or per invocation for functions with mixed outcomes. The former has lower integration cost and cannot express a callback choosing between reuse and creation. The latter can name newly acquired obligations, including children of an otherwise opaque return, without enumerating its contents. A host retaining ownership of children can instead expose a borrowed value or one owning wrapper that closes its own children. Specify who rolls back a partial acquisition returned with an error. The proposed default gives the producer rollback until the execution accepts a successful acquisition. Existing unannotated constructors and passthrough functions need an explicit compatibility decision and migration tests before changing their interpretation. [SDK registration](../../../pkg/sdk/function_registration.go) · [Opaque SDK value](../../../pkg/sdk/host_value.go)

**Proposed if external retention is required.** Permit transfer only when the current owner offers a specific, live resource identity to a named receiver that explicitly accepts responsibility. Offer and acceptance apply to one obligation. Host storage may be staged, with all fallible work before the handoff. At commit the receiver assumes cleanup and the offering owner retires that obligation exactly once. Before commit, rejection, cancellation, panic or partial mutation leaves cleanup with the offering owner; the receiver discards staged aliases or treats them as short-lived borrows. After commit, the receiver handles later failures and cleanup. Existing aliases gain no close authority. The handoff must preserve any outstanding execution or open-result borrow until its promised boundary; defer transfer until that boundary if the receiver cannot guarantee it. Reject a stale, borrowed-only or already-settled offer. Hosts using ordinary writes need no changes. **Decide** whether Beta needs this protocol, who may authorize offers, and how the host proves the lifetime guarantee. No public method or wire shape is approved.

## 8. Execution, result and shutdown contracts

**Documented.** The low-level caller owns a successful `vm.Result`. `Root` is usable while open. `Close` clears the root, attempts registered cleanups, and a repeated call returns nil. `vm.Materialize` is terminal even if conversion fails. A successful `Materialized.Closers` return passes those obligations to the result. Closers returned alongside an error are ignored. **Proposed.** The callback retains responsibility for those pending acquisitions; `AdoptValue` or `AdoptCloser` called before an error has already registered the closer. Explicit adoption requires the caller to have authority to give. Merely encountering a child during encoding supplies no such authority under the proposed model. [Result implementation][result] · [Materialization controls](../../../pkg/vm/vm_lifecycle_test.go)

**Observed.** Across None, Basic and Full, two ordinary raw results from the same pooled VM remained readable after pool shutdown. Closing the results in reverse order released each directly owned root exactly once. With `RETURN [NEW_HANDLE()]`, both remained readable and both had zero closes after shutdown. Successful JSON recovered the missing nested cleanup through discovery. Selecting a missing codec returned `ErrCodecNotFound` and left the fresh nested handle open. In the opposite direction, JSON, MessagePack and a decorated JSON codec closed a caller-owned `@p` before native and Universal API `Run` returned. The JSON error path also closed the borrowed parameter. Retaining tracked obligations addresses the nested leak. Recording acquisition provenance addresses premature closure. [Embedding and pool probes](resource-ownership-evidence/embedding_test.go.txt) · [Native materialization][materialize] · [Value discovery][discovery]

**Proposed.** On failure or cancellation before a raw result is published, the execution closes its outstanding acquisitions. On success an independent result receives them before VM storage is reset. Borrowed children retain their original owner. Result closure may settle a discarded intermediate as well as an escaping one. This meets eventual cleanup while retaining one open obligation per distinct acquisition. The 16/64/256 iteration observations in §6 establish a linear peak for that workload. Earlier release requires an independently known end of use, such as completion of traversal for a distinct operation-owned cursor; resource limits and early-retirement policy require separate qualification. [Run completion][finish] · [Codec iterator](../../../pkg/encoding/internal/codecutil/iterator.go)

**Failure and shutdown boundaries.** The current contracts differ by entry point.

| Boundary | Current behavior and consequence |
| --- | --- |
| Setup and cancellation | A failed session constructor rolls back acquired services and defers permit release. After transfer, cancellation before publication closes the completed session. Engine bootstrap documents an exception for construction panics. A plan drains idle VMs; direct callers settle sessions before their plan and engine. [Acquisition][acq] · [Runtime guide](runtime.md#engine-plan-and-session-lifecycle) |
| VM failure, protected recovery and panic | An unhandled failure returns its primary execution error. Ordinary `endRun` discards the error returned by cleanup. Protected unwinds retain outstanding work for the surviving run. A closer panic can interrupt later releases. **Proposed** to retain primary failure, attempt each independent cleanup and expose returned cleanup causes through `errors.Is`. **Decide** how to retain panic identity while completing remaining releases. [VM run](../../../pkg/vm/vm.go) · [Cleanup](../../../pkg/vm/state.go) · [Closer set][clset] |
| Native and Universal output | After admission, `Run` returns a detached output handle. `Collect` or `Consume` reports execution, hooks, encoding and cleanup errors with available bytes. `Output.Close` reports cleanup errors. Ordinary native after-run hooks precede materialization. Engine convenience execution releases its temporary session and plan before publishing output. Closing an already detached output confers no ownership of query values. [Session](../../../pkg/engine/session.go) · [Output](../../../pkg/engine/output.go) · [UAPI delegation](../../../uapi/runtime.go) |
| Retained debugger | Inspection borrows values for a stop. A rejected resume retains handles; an admitted resume, termination or close invalidates them. Child providers must be deterministic and side-effect free. They borrow stable backing for the stop and may not perform I/O or consume iterators. The handle tests establish reference invalidation; they do not measure resource closure. [Provider contract](../../../pkg/runtime/debug_inspectable.go) Debug completion materializes, closes the result, then runs after-hooks and joins those errors. Termination preserves cleanup failures for repeated debugger close. [Inspection](../../../pkg/debugger/inspection_batch.go) · [Debug lifecycle][debuglife] · [Handle controls](../../../pkg/debugger/inspection_page_test.go) |
| Session hook panic | A panicking close hook prevented release of the sole session permit in both ordinary and debug sessions. The second close returned nil; the next session reached its virtual deadline. Both non-panicking controls readmitted immediately. Independent service and permit release must survive a callback panic. [Execution][execution] · [Debug services](../../../pkg/engine/internal/session/debug_services.go) · [Paired probes](resource-ownership-evidence/embedding_test.go.txt) |

## 9. Architectural alternatives

Each row evaluates the same workloads: borrowed echo, COUNT with a discarded fresh input, two aliases in different containers, a failed opaque insertion, two open results, and a scalar-only loop. Costs below describe the designs. Only the current implementation was measured.

| Candidate | Authority, aliasing, failure and escape | Host/backend compatibility, cost and maintenance |
| --- | --- | --- |
| Extend frame tracking | Fast for direct temporaries. Every cell, suspended frame, shared collection and result needs an additional transfer rule. The frame that retires a key cannot reliably name a receiver or find a borrowed reference in a different owner. | Sensitive to lowering and optimizer register reuse. More per-opcode exceptions would reproduce the conflict between raw and encoded callers. |
| Give each intermediate collection its elements | Can release private backing storage early. Cannot give two collections exclusive cleanup of the same handle. Replacement, partial writes, cycles and escapes require coordination outside each container. A reducer can consume an input without storing it. | Retrofitting arbitrary host implementations changes capability contracts. Appropriate for an independently acquired cursor, spill file or backing store with an explicit owner. |
| Discover result contents at return/encoding | Traversal can find reachable concrete objects and deduplicate cycles. It misses discarded values and values hidden by opaque storage, and cannot identify borrowed members from shape. Failed runs have no result to walk. | Requires more graph access, memory and potentially host I/O. Restricting the walk to native containers improves predictability but does not recover acquisition provenance. |
| Execution owns all acquisitions until its end | One authority survives every register, frame, and storage transition. A failed run can drain it. On success, blanket execution-end closure invalidates escaping resources. | Simple, lazy identity table. Holding every acquisition costs O(acquisitions still registered), including discarded loop inputs. Needs a result boundary. |
| Execution authority with result handoff and operation-local releases **(recommended)** | One collection of outstanding obligations changes owner on success. Empty, aliased, cyclic and opaque references need no graph walk. Known-private cursors settle at operation end. A move to a host needs a separately authorized receiver. | Preserves storage and function surfaces while their provenance contracts are qualified. Additional memory scales with outstanding obligations. A producer that cannot distinguish a loan from an acquisition must resolve that distinction at its API boundary. |
| Explicit external transfer as the primary mechanism | Effective where both parties can authorize and accept custody. It cannot govern routine register moves or make an unannotated host result unambiguous. | Useful as an optional extension for persistent hosts. A mandatory protocol for every write would break existing hosts and make partial failure difficult to reason about. |

## 10. Recommended ownership architecture

Use the physical closer and a validated identity to represent one successful acquisition. Allocate the execution's record lazily on its first owned resource. A record contains the canonical release operation and its disposition. Keep state with the acquisition across register moves, calls, storage and result handoff. Frame-local metadata can support debugging and early release where its owner proves exclusivity. It must never become a second party entitled to call Close. Keep engine-service, output-byte and limiter lifetimes in their existing subsystems.

**Proposed target transition matrix**

| Event | Prior state → next state | Required observation |
| --- | --- | --- |
| Host supplies a parameter, element, alias or inspection handle | External owner → external owner with a bounded borrow | No cleanup registration. Copy, capture, equality, returned pointer and successful mutation do not authorize acquisition. |
| Producer supplies a fresh owned handle | Producer → execution-owned on successful acceptance | Producer rolls back partial acquisition on failure. One active record per underlying obligation. A second wrapper for the same obligation adds an alias. |
| Register, frame, capture, array, object, sorter or storage changes | Owner stays with the original obligation | Replacement, deletion, failed writes and tail replacement preserve its record, even if the last FQL reference disappears. |
| Local cursor or subscription finishes | Owning operation → attempted/released | Close exactly once, on success, failure, cancellation or unwind. A self-iterator borrows its underlying source. A consuming wrapper must borrow it or explicitly take over the existing obligation. |
| Execution succeeds | Execution-owned → result-owned | Detach outstanding records into an independent result before recycling run state. Owned members of native results remain usable. Parameters and host-owned opaque children remain borrowed. |
| Execution fails or is canceled | Execution-owned → attempted/released | Drain all outstanding records. Each cleanup outcome remains attributable alongside the run error according to the approved precedence policy. |
| Authorized explicit close | Current owner → attempted/released | Mark before invoking host code. A failed callback has been attempted. Aliases no longer authorize another close. The operation that later sees a stale alias cannot reconstruct authority from its type. |
| Explicit adoption or external handoff | Previous owner → named receiver on acceptance | Receiver assumes exactly one obligation. Duplicate references do not create new acquisitions. Absent acceptance, previous owner retains duty. |
| Result.Close | Result-owned → attempted/released | Invalidate inspection and drain independently of the VM. Repeated calls have no additional effects. One failing action must not strand the rest. |

```mermaid
stateDiagram-v2
    [*] --> Producer
    Producer --> Execution: accepted fresh acquisition
    Producer --> Released: failed acquisition rollback
    Execution --> Execution: move, capture, write, return from UDF
    Execution --> Result: successful Run
    Execution --> Released: proven private operation ends or run fails
    Result --> Released: result closes
    Execution --> ExternalOwner: approved and accepted transfer
    ExternalOwner --> Released: external owner closes
```

```mermaid
sequenceDiagram
    participant H as Host
    participant E as Execution
    participant S as Storage
    participant R as Raw result
    H->>E: Lend parameter P
    H->>E: Transfer fresh acquisition A
    E->>S: Store references to P and A
    E->>R: Return root and outstanding obligation for A
    Note over E,R: VM can be reused while ordinary result stays open
    R->>R: Inspect original open references
    R->>R: Close A once
    H->>H: P remains under host control
```

The conservative handoff covers even VM-owned handles hidden behind opaque values, because the producer already registered the obligation. This does not extend the lifetime of arbitrary host-owned children. A host that creates hidden resources must keep responsibility or deliver an explicit description of acquisitions. No general reference count, tracing collector, recursive host walk or pool-global deduplication is needed for these guarantees.

## 11. Compatibility, resource consumption and performance

- **Raw and embedded callers.** Automatic cleanup of nested VM-owned handles changes the two [raw lifecycle tests][rawlegacy] that currently expect zero closes. Consumers that manually close these children could double-close after migration. Replace those historical assertions during remediation with open-result access, once-only cleanup, and borrowed negative controls. Keep explicit adoption as a separately authorized operation. Document migration for codecs and hosts that depended on adoption during traversal.
- **SDK and codec contracts.** The [codec guide](codecs.md) explicitly limits its source/cursor borrowing rule to encoders and currently treats observed roots, yields, list reads and map keys/values as acquisitions for native materialization. The [SDK decode test](../../../pkg/sdk/decode_test.go) and [cancellation and close-error tests](../../../pkg/sdk/conversion_behavior_test.go) expect closure of a self-returning iterator. OW-04 and OW-05 expose a conflict between these practices and a uniform borrowed-source promise. Agree on migration for callers that depend on automatic closure or on its error before changing either API.
- **Extensions and storage.** Preserve existing callable and mutation signatures during this audit. A registration-level return policy can express an always-borrowing function or a fresh factory. A function that sometimes returns a loan, a fresh resource, or several independent children needs per-call provenance or a host-owned wrapper with a documented release contract. Audit built-in mutators and extension callers before choosing a default. Per-engine service managers cannot safely deduplicate guest resources across simultaneous borrowed sessions. Future storage providers can own their physical backing independently of the stored references. [Embedding qualification][i1079] · [storage backends][i1076]
- **Bounded consumption.** The 16/64/256 replacement loop measured peak simultaneously open handles, not heap bytes. Result-only deferral is a correctness fallback for unknown aliases and can exhaust external capacity in a long run. Require early release of proven private operation acquisitions. For a value exposed to the host or a shared container, require a demonstrated lifetime contract before releasing earlier. If Beta promises a general upper bound, choose a limit and failure semantics, or qualify narrower early release, before advertising that promise. Whole-process isolation, global quotas, spill, and sustained stress remain RC work. [Runtime limits][i1081]
- **Cost qualification.** Compare equivalent before/after revisions with the same Go version, architecture, workload and benchmem settings. Separate a no-closer scalar loop, callback/recursive UDF traffic, generic/fused grouping, discard-heavy loops, alias-heavy native results and codec adoption. Record ns/op, B/op, allocs/op, peak live handles and post-failure live handles. Keep nil/empty ownership paths allocation-free where they are today. The scalar path must avoid per-value graph walks and new synchronization. Investigate repeatable cost changes using the [benchmark policy](../engineering/testing.md#significant-changes-and-benchmarks).

Five baseline samples per variant used an Apple M2 Max and Go 1.27.4. The Full medians were 98.92 ns/op, 0 B/op, 0 allocs/op for scalar binding mutation; 125.0 ns/op, 24 B/op, 1 alloc/op for the top-level zero-argument host call; 43,186 ns/op, 34,520 B/op, 654 allocs/op for the custom projection; and 540,683 ns/op, 234,993 B/op, 29,365 allocs/op for the discarded-result workload. These are reference measurements for future changes. This investigation has no production before/after delta.

```sh
go test -run '^$' -bench '^(BenchmarkDirectMutation_BindingNumeric_Full|BenchmarkForResultDiscarded_Full|BenchmarkCollectProjection_Custom_Full|BenchmarkUdfCalls_HostBaseline)$' -benchmem -count=5 ./test/benchmarks
```

## 12. Maintainer decisions required

| Decision | Recommendation for review | What approval unlocks |
| --- | --- | --- |
| D1. What does a successful legacy host return grant? | Retain fresh-factory compatibility. Provide a way to declare borrow/fresh per registration and express mixed outcomes explicitly. Decide defaults after auditing existing producers, including echo, mutation, query results, returned errors and nested resources. A borrowed-argument match alone cannot identify a fresh hidden acquisition. | A public extension migration under [#1079][i1079] and an independently specified ownership oracle. |
| D2. Which identities and explicit-close operations are supported? | Require stable, unique identities within overlapping lifetimes, one canonical release action across aliases, and defined treatment of invalid, unkeyed and non-reflexive values. Decide whether unsupported acquisition rejects at entry or remains producer-owned. Clarify authorized low-level explicit close and re-encounter of previously closed handles. | A compatibility table for host authors and safe exactly-once acquisition/adoption. |
| D3. How long can opaque receivers use stored references? | Default to a synchronous execution borrow. Require an explicit accepted transfer or separately owned lease for retention beyond the promised boundary. Defer a public wire/API shape until a real host use case establishes it. | Safe successful and partial host writes without inferring consent. |
| D4. When must discarded intermediates close? | Guarantee eventual close at the latest at failed execution or successful result closure, plus early close for independently scoped cursors/subscriptions. Decide what additional bound Beta must enforce before enabling long-running resource-producing workloads. | A measurable Beta peak-live criterion and a boundary with RC execution limits. |
| D5. How do errors and panics compose? | Settle remaining independent obligations first. Keep primary execution/cancellation identity, preserve ordinary cleanup causes with errors.Is, and decide panic precedence and replay of close errors on repeated Close for each API. Existing Result, VM, Output and debug behavior differs. | Failure-path expectations and changes to observable error reporting. |
| D6. How should encoders acquire newly created children? | Remove ownership inference from discovery of existing values. Support explicit registration for genuinely acquired encoder temporaries and producer-declared descendants. Decide the migration for custom codecs/hooks relying on current discovery. | Raw/native/Universal lifecycle parity, including missing-codec and partial-output failures. |

## 13. Prioritized remediation roadmap

The minimum Beta gate is an approved D1–D6 disposition, one ownership authority for produced resources, preservation of caller loans, correction of the concrete failures below, and a measured resource envelope with documented limits. A maintainer may explicitly accept a narrower supported host contract or defer a case with stated impact. None of these implementation tasks starts with this report. The model and effort are estimates for future work.

| Order and owners | Dependencies and invariant | Regression, performance and acceptance | Suggested model |
| --- | --- | --- | --- |
| 1. Confirm identity and producer contracts. Runtime/SDK, VM and embedding. [#1079][i1079] [#1142][i1142] [#1117][i1117] | Maintainers decide D1–D3/D6. Inventory existing callback, query, mutation, factory, codec and adoption users. Each successful acquisition has one identifiable owner. | Publish a host migration table and expected results for fresh, borrowed, mixed, opaque, partial and invalid returns. Select scalar, call and codec baselines before changing dispatch. | GPT-6.2 Astra, high |
| 2. Centralize execution-to-result handoff. VM/mem, frames and storage opcodes. [#1124][i1124] [#1131][i1131] [#1132][i1132] [#1139][i1139] | After 1 and D4. Preserve provenance across UDF and storage; receiver must explicitly accept any transfer. Keep already private cursor scopes. | Raw no-adoption, aggregate, partial write, failure/cancel, alias/cycle, recursive/tail and overlapping-result probes meet the approved oracles in all modes. Measure scalar, host, grouping and peak-live deltas at growing N. | GPT-6.2 Astra, xhigh |
| 3. Reconcile native output and inspection with the new authority. Engine/session, codecs, SDK and UAPI. [#1133][i1133] [#1079][i1079] | After 1–2/D6. Encoding and debugger inspection borrow existing values; explicit acquisition/adoption names an owner. | JSON, MessagePack, decorated codec, missing codec, failing hook, cancellation and stop/resume preserve loans and release fresh resources once. Compare adoption and detached output benchmarks. | GPT-6.2 Astra, high |
| 4. Repair operation-local acquisitions. Runtime, VM iteration, stdlib callers and SDK. [#1134][i1134] [#1135][i1135] [#1136][i1136] [#1138][i1138] [#1140][i1140] | Can proceed after D2/D5 alongside 2. Distinct cursors close once, self-iterators preserve source ownership, singular subscriptions have one closer. | Success, exhaustion, early exit, joined EOF, timeout, panic and failed conversion preserve close/access counts and error identities. Qualify iterator, no-resource scan and wait workloads. | GPT-6.2 Astra, high |
| 5. Make teardown robust under faults. VM result, native and debug session teardown. [#1137][i1137] [#1141][i1141] [#1081][i1081] | D5 and integration with 2/4. Every obligation gets one attempt; session capacity returns even when a callback panics. | Two independent closers, joined sentinels, both panic policies, recovered hook panic and next-session admission. Check failed pooled reuse and repeated Close. Compare normal/error release paths and allocation counts. | GPT-6.2 Astra, high |
| 6. Independently qualify Beta. Core testing and runtime owners. [#1115][i1115] [#1079][i1079] [#1081][i1081] | After 1–5. Each public promise has an independent oracle, issue disposition and agreed consumption bound. | Replay the matrix on a clean candidate, compare baseline failures, run race-enabled owning suites and repeat peak-live/benchmark measurements. Publish compatibility decisions and the outstanding RC list. | Fresh GPT-6.2 Astra, high |
| RC. Production limits and future storage. Runtime, platform and storage owners. [#1081][i1081] [#1076][i1076] | Build on qualified Beta lifetimes. Separately specify resource budgets, enforcement, long-running concurrency and backend contracts. | Sustained workloads, isolation, fault injection, memory/handle baselines and release guidance under the existing RC issue. | GPT-6.2 Astra, high |

## 14. Verification and independent review

The author checked the complete change against [REVIEW.md](../../../REVIEW.md) at the audited revision. The normative runtime guide, production Go packages, public API and grammar have no changes in this candidate. Replay fixtures live under the review as text and become Go tests only in an isolated overlay. Their red assertions are evidence of the audited revision.

`make verify-full` passed the repository test composition, including race-enabled suites, the specification harness, staticcheck, revive and the CLI build. The first sandboxed invocation could not write the shared Go build cache. The rerun with cache and local fixture access exited 0 (approximately 192 seconds). The benchmark command in §11 exited 0 (148.457 seconds package time). No new production performance behavior was measured. Results describe a single local darwin/arm64 environment. Hosted, race, and bare VM evidence are distinct.

Additional owner checks run on the pinned baseline included the following commands. The VM/memory control selection passed 143 named outcomes, including parents, with zero skips. The final tail-call selection passed all six leaves. The native, SDK, codec and debug selections passed; the second command for these packages selects the specific codec tests because the broad selection matched no tests in two codec packages.

```sh
go test -count=1 -json -run 'Test(Lifecycle_|TailCallElimination|UnwindToProtected_|ReturnToCaller_|StreamGroup|SubscribeStreamGroup|Run_DefaultMode|VMCloseReturns|DebugExecutionClose|ResourceKeyOf|OwnedResources|CloserSet|CanTrackValue|IteratorTracking)' ./pkg/vm ./pkg/vm/internal/mem
go test ./pkg/engine/internal/session ./pkg/engine/internal/resource ./pkg/engine ./pkg/debugger ./pkg/encoding/internal/codecutil ./pkg/encoding/json ./pkg/encoding/msgpack ./pkg/sdk ./pkg/vm ./uapi -run 'Acquisition|Rollback|Materialize|Ownership|Retained|InspectionOccurrenceLifetime|AdmittedResumeReleasesStoppedValues|Pool|Closer|CloseLifecycleStates|RealOutputEagerExecution|Iterator' -count=1
go test ./pkg/encoding ./pkg/encoding/json ./pkg/encoding/msgpack ./pkg/engine ./pkg/engine/internal/session ./pkg/debugger ./pkg/vm ./uapi -run 'TestCodec(BorrowsSelfIterators|Iterator)|TestJSONWritesIterable|TestMsgpack(Adoption|CachesAdoption)|TestDebugTerminationRetainsResourceCleanupFailures|TestVMCloseReturnsAndCaches|TestDebugExecutionTermination|TestInspectionOccurrenceLifetime|TestAdmittedResumeReleasesStoppedValues|TestRejectedResumePreservesStopReferences|TestMaterializeCanceledRoot|TestCodecDiscoversStoredMutation|TestSessionAfterRunFailure|TestRunPanicClosesMaterialized|TestLifecycle_Materialize|TestResultCloseReleasesClosersAdopted|TestNativeCapacityWait|TestRealOutputEagerExecution' -count=1
go test -count=1 -run '^TestTailCallEliminationFrameOwnedResourcesOnFailure$' -v ./pkg/vm
```

A fresh verifier independently authored a separate public-VM recorder from the three-row query and the proposed lifetime oracle. With zero adoption and all three effective levels, the discarded and escaping groups had zero closes for IDs 1–3 at open result, after result closure, and after VM closure. The escaping group contained the same three readable handles in acquisition order. A mixed array also lost a newly produced handle and preserved a loan. All nine contract leaves failed and all six direct owned/borrowed controls passed. The verifier ran `go test -overlay=<independent-overlay.json> -run '^TestIndependent1124Lifetime$' -v -count=1 ./pkg/vm`. Section 6 provides the durable equivalent using a separate recorder.



[base]: https://github.com/MontFerret/ferret/tree/8a2f8ac06c404919aff0ca89d48bde1334ccfcca
[memdoc]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/mem/doc.go#L1
[frame]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/frame/frame.go#L10
[owned]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/mem/owned_resources.go#L28
[aliases]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/mem/alias_tracker.go#L14
[deferred]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/mem/deferred_closers.go#L15
[clset]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/mem/closer_set.go#L24
[manager]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/resource/manager.go#L47
[registry]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/function_registry.go#L49
[sdkreg]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/sdk/function_registration.go#L19
[params]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L602
[hcall]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L538
[query]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L1195
[querydef]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/queryable.go#L39
[clone]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/cloneable.go#L28
[datasetop]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L1219
[writes]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L739
[reads]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L1737
[cells]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L653
[unwind]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L452
[call]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/call_udf.go#L47
[proj]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/compiler/internal/loop_collect_prj.go#L47
[sortlower]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/compiler/internal/loop_sort.go#L136
[loop]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/compiler/internal/core/loop.go#L161
[live]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/compiler/internal/optimization/pass_liveness.go#L275
[tailopt]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/compiler/internal/optimization/pass_tail_call_elimination.go#L81
[sinks]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L732
[collector]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/collector_key_group.go#L153
[aggregate]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/aggregate_math.go#L24
[sorter]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/sorter.go#L43
[dataset]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/dataset.go#L31
[set]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L833
[array]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/array.go#L344
[object]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/object.go#L379
[spread]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/spread.go#L11
[iterop]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L1017
[wrapiter]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/iterator.go#L52
[conv]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/value_helpers.go#L296
[foreach]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/iterator.go#L24
[decode]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/sdk/decode.go#L718
[codeciter]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/encoding/internal/codecutil/iterator.go#L19
[wait]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/compiler/internal/wait_event.go#L208
[stream]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/stream.go#L35
[group]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/stream_group.go#L38
[arms]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/stream_group.go#L68
[explicit]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L1433
[finish]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L106
[result]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/result.go#L48
[materialize]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/session/output.go#L17
[discovery]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/session/output_resources.go#L19
[factory]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/collections.go#L94
[reverse]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/stdlib/collections/reverse.go#L33
[merge]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/stdlib/objects/merge.go#L32
[bootstrap]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/bootstrap/bootstrap.go#L41
[acq]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/session/acquisition.go#L30
[pool]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/pool.go#L107
[execution]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/session/execution.go#L60
[debugvm]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/debug.go#L371
[debuglife]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/debugger/session_lifecycle.go#L167
[rawlegacy]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm_lifecycle_test.go#L549
[i1076]: https://github.com/MontFerret/ferret/issues/1076
[i1079]: https://github.com/MontFerret/ferret/issues/1079
[i1081]: https://github.com/MontFerret/ferret/issues/1081
[i1115]: https://github.com/MontFerret/ferret/issues/1115
[i1117]: https://github.com/MontFerret/ferret/issues/1117
[i1124]: https://github.com/MontFerret/ferret/issues/1124
[i1131]: https://github.com/MontFerret/ferret/issues/1131
[i1132]: https://github.com/MontFerret/ferret/issues/1132
[i1133]: https://github.com/MontFerret/ferret/issues/1133
[i1134]: https://github.com/MontFerret/ferret/issues/1134
[i1135]: https://github.com/MontFerret/ferret/issues/1135
[i1136]: https://github.com/MontFerret/ferret/issues/1136
[i1137]: https://github.com/MontFerret/ferret/issues/1137
[i1138]: https://github.com/MontFerret/ferret/issues/1138
[i1139]: https://github.com/MontFerret/ferret/issues/1139
[i1140]: https://github.com/MontFerret/ferret/issues/1140
[i1141]: https://github.com/MontFerret/ferret/issues/1141
[i1142]: https://github.com/MontFerret/ferret/issues/1142

[audit-resource]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/resource.go#L5
[audit-key]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/mem/resource_key.go#L65
[audit-gen]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/sdk/resource.go#L9
[audit-collect]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L742
[audit-groupclose]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/collector_key_group.go#L153
[audit-array]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L766
[audit-set]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L937
[audit-retire]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L568
[audit-wrap]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/iterator.go#L48
[audit-foreach]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/iterator.go#L24
[audit-sdkiter]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/sdk/decode.go#L270
[audit-codeciter]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/encoding/internal/codecutil/iterator.go#L45
[audit-conv]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/value_helpers.go#L296
[audit-int]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/int.go#L91
[audit-float]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/float.go#L100
[audit-stream]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/stream.go#L35
[audit-streamiter]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/observable_iter.go#L58
[audit-end]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L75
[audit-eof]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L1041
[audit-alleof]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/iterator.go#L65
[audit-agg]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/vm.go#L813
[audit-aggstate]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/internal/data/aggregate_math.go#L25
[audit-spread]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/spread.go#L11
[audit-closehook]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/session/execution.go#L70
[audit-debughook]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/session/debug_services.go#L90
[audit-hostfn]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/function.go#L10
[audit-callresult]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/state.go#L538
[audit-oldprobe]: https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/test/integration/vm/vm_collect_scope_test.go#L221
[fqlprobe]: resource-ownership-evidence/fql_test.go.txt
[vmprobe]: resource-ownership-evidence/vm_test.go.txt
[iterprobe]: resource-ownership-evidence/iterator_test.go.txt
[embedprobe]: resource-ownership-evidence/embedding_test.go.txt
