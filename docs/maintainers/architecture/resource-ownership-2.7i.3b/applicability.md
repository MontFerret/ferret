# Mechanism applicability matrix

The [source traces](comparative-runtimes.md) supply the linked implementation
paths for this matrix. "Ordinary" means the traced call path without optional
profiling, listeners, snapshots, async jobs, resource creation, or exceptional
cleanup. It is not an allocation-free guarantee for an entire runtime.

| Dimension | Go | wazero | Goja | Starlark-Go |
| --- | --- | --- | --- | --- |
| Host representation | Function/interface plus explicit parameters | Registered GoFunction; borrowed value stack | nativeFuncObject and FunctionCall stack view | Builtin callback, Thread, tuple arguments |
| Shared vs local state | Immutable context chain; separate cancellation nodes | Engine/module plus callEngine stack | Runtime/VM plus saved call contexts | Thread locals plus private per-depth frames |
| Context propagation | Explicit Context; optional methods matter | Existing Context forwarded to host | Embedder state; optional async tracker | Explicit Thread and client locals |
| Resource boundary | Explicit owner/defer; GC is reachability | Module/runtime close; host owns other resources | Runtime GC; external resources need host policy | GC/freeze; external close policy remains host-owned |
| Exceptional cleanup | Defer/unwind and returned errors | Outer recovery, frame attribution, state reset | VM try state; nested/top-level leave handling | Deferred frame clear/pop; EvalError snapshot |
| Escaping references | Arbitrary Go references can escape | Context can escape; stack view has narrower role | Runtime-bound values; async captured state | Values escape; inspected call frames are copies |
| Lazy state | Done channel, context nodes only when requested | Optional snapshot/listener/termination work | Tracker only when configured; job state on scheduling | Locals map and extra frames on demand |
| Concurrency/reentrancy | Context methods concurrent; other data needs synchronization | Function call engine is not goroutine-safe | One goroutine per Runtime; saved nested state | Serial Thread mutation; atomic Cancel/Uncancel exceptions |
| Ordinary allocation avoidance | Existing values and compiler-approved stack storage | Reused stack; CallWithStack avoids result-slice construction | Existing stack segment and registered callback | Freelist of scrubbed private frames |

| Dimension | Lua | Wasmtime | CPython | V8 |
| --- | --- | --- | --- | --- |
| Host representation | lua_CFunction(lua_State*) and CallInfo | HostFunc trampoline and borrowed Caller | Registered C-method vectorcall pointer | FunctionCallbackInfo view and function pointer |
| Shared vs local state | global_State vs lua_State/CallInfo | Engine/Store/host registration vs borrowed call view | Interpreter/thread state vs interpreter frame | Isolate/context vs callback/handle scope |
| Context propagation | Registry, upvalues, extra space; embedder hooks | Store data and Caller reborrows | ContextVar logical context in thread state | Current context/isolate and embedder data |
| Resource boundary | GC roots and explicit to-be-closed variables | Store ownership and component resource scopes | Owned/borrowed references, decref and GC | Handle roots and persistent handles; host cleanup remains explicit |
| Exceptional cleanup | Protected call, restored state, protected close loop | Trap/host-entry boundary and Store drop machinery | Thread exception state and result consistency checks | External callback scope and isolate exception state |
| Escaping references | Closed upvalues or registry references | Owned handles; Caller lifetime cannot escape in safe Rust | Owned references; observable frame materialization | Persistent/escaping roots, never stale local callback views |
| Lazy state | Stack/CallInfo growth and upvalue promotion | Shared callback registration; scopes as required | Context creation, persistent-map sharing, frame objects | Handle block growth and durable roots on demand |
| Concurrency/reentrancy | Shared mutable state requires embedding policy | Exclusive Store borrow; sub_caller reborrow | Thread state; GIL/free-threaded paths differ | Isolate thread/locking rules and nested state restoration |
| Ordinary allocation avoidance | Existing stack and call-info capacity | Thin temporary Caller and raw argument slice | Vectorcall argument arrays avoid tuple/dict assembly | Stack callback view and scoped handle storage |

## What can be transferred without a new public API?

| Mechanism | Ferret applicability | Required proof or limitation |
| --- | --- | --- |
| Shared immutable dependencies | High; keep Context values/services/cancellation available | Effective replacement context and optional AfterFunc remain observable |
| Lazy private diagnostics | High; baseline already does this | Stable first lookup before/after settlement; concurrent publication and occurrence preservation |
| Independent durable views | High; measured single-/two-word controls | Retained heap and fixed run cost, not only allocation count |
| Reusable private frames | Conditional; private execution metadata only | Views cannot retain a mutable frame; clear references on all exits and handle nesting |
| Borrowed callback state | Cannot silently replace current CallContext contract | Go has no Rust lifetime borrow or noncopyable C++ interface restriction |
| Shared ownership/diagnostic settlement | Promising 2.7e research direction | Revocation, cancellation, budgets, rollback and diagnostics remain separate capabilities |
| Batched storage | Useful for nonescaping private state | Consulted sibling reachability is a material cost for retained public views |
| Ambient thread state | Low for Ferret's current callbacks | Does not supply Go-context semantics or joined-worker concurrency |
| Specialized argument transport | Internal-only opportunity | Existing fixed/variadic callback signatures and FQL results remain unchanged |

No matrix cell recommends scalar-only callbacks, context-free categories, purity
annotations, or function classification by module authors. The inventory's
research labels are observations, not registration requirements.
