# Comparative runtime mechanisms

Task 2.7i.3b. These are implementation traces, not cross-runtime throughput
comparisons. [Pinned revisions](upstreams.json) and [retrieved file hashes](evidence/upstream-files.json)
define the inspected source corpus. Upstream default branches were frozen on
2026-12-10; they are not asserted to be stable releases. Go is the actual
measurement toolchain's `go1.27.4` revision. API documentation supplies context;
the pinned implementation controls each mechanism claim below.

## Go standard library and compiler

[`Context`](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/context/context.go)
is an interface passed by value, not an instruction to derive a new context.
`WithValue` constructs a value node, `WithCancel` constructs cancellation state,
and `cancelCtx.Done` creates its channel on demand under synchronization.
`propagateCancel` first looks for a compatible parent cancellation object, then
an `AfterFunc` implementation, and otherwise starts a propagation goroutine.
Wrapping can therefore change more than the number of wrapper bytes: hiding an
optional method can change cancellation propagation strategy. `WithoutCancel`
deliberately removes cancellation while forwarding ordinary values. `Cause`
uses private value lookup to find the parent's cancellation state.

The compiler's
[`escape`](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/cmd/compile/internal/escape/escape.go)
analysis establishes whether storage can remain on the stack. In
[`iface.go`](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/runtime/iface.go),
`convT`/`convTnoptr` allocate and copy dynamic interface data when needed;
pointer-shaped interface data does not require an additional value box.
This does **not** mean every interface conversion allocates: escape, shape,
inlining, constants, and an existing box matter. The experimental escape and
allocation evidence must decide which path Ferret actually takes.

[`ssagen`](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/cmd/compile/internal/ssagen/ssa.go)
has open-coded defer handling; [`panic.go`](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/runtime/panic.go)
handles stack defers and unwinding. A defer's cost includes its body, captured
state, and compiler lowering, so a synthetic empty defer cannot explain an
entire invocation settlement path. Go GC preserves a retained object's pointer
graph; it does not collect independently dead elements of a reachable backing
array. Atomic publication protects initialization and settlement, not the
unrelated mutable objects reachable through the published pointer.

**Transfer:** share immutable dependencies, preserve context behavior, allocate
private diagnostics on first use, and keep independently retained objects out
of shared backing allocations. Go permits these techniques. It does not enforce
that an interface or pointer handed to arbitrary Go callbacks stays inside one
invocation, and escape analysis cannot revoke references retained by host code.

## wazero

The API's [`Function`](https://github.com/wazero/wazero/blob/403749ff39e0dfbbee107d16f784595c16dfcae2/api/wasm.go#L378)
documents that calls on one function are not goroutine-safe and exposes
`CallWithStack` for caller-supplied parameter/result storage. In the compiled
engine's
[`callEngine`](https://github.com/wazero/wazero/blob/403749ff39e0dfbbee107d16f784595c16dfcae2/internal/engine/wazevo/call_engine.go#L192),
`Call` allocates a parameter/result slice; `CallWithStack` reaches the same
`callWithStack` without that construction. The engine owns stack and execution
context storage, while each public call supplies an ordinary Go context.

`callWithStack` normally forwards that context unchanged. Snapshot support
conditionally derives a value context. Optional termination support checks
cancellation and registers a module-close watcher; these are execution-level
operations, not a fresh generic wrapper at each guest-to-host call. The
`ExitCodeCallGoFunction` branch resolves the registered callback and calls
`f.Call(ctx, goCallStackView(...))`; its argument slice aliases active execution
storage. Listener and snapshot paths add their own work conditionally.

The outer deferred recovery builds frame-aware errors, notifies abort listeners,
and resets exit/handler state before reuse. The
[`interpreter`](https://github.com/wazero/wazero/blob/403749ff39e0dfbbee107d16f784595c16dfcae2/internal/engine/interpreter/interpreter.go)
is a separate implementation of the same API; private call machinery must not be
confused with a persistent host-visible context identity. The
[`store`](https://github.com/wazero/wazero/blob/403749ff39e0dfbbee107d16f784595c16dfcae2/internal/wasm/store.go)
owns module registration and closure boundaries. Neither ordinary Go-context
propagation nor module closure supplies Ferret's per-attempt diagnostic identity,
revocable acquisition budget, or late-deposit attribution.

**Transfer:** move reusable execution storage behind the callback boundary and
preserve existing context parameters. Borrowed argument-stack reuse needs its
own retention contract; it cannot silently narrow Ferret's context lifetime.
The [API rationale](https://github.com/wazero/wazero/blob/403749ff39e0dfbbee107d16f784595c16dfcae2/RATIONALE.md)
also distinguishes lifecycle/host context propagation from instruction-level
operations. That distinction does not justify a new context-free Ferret API.

## Goja

[`nativeFuncObject.vmCall`](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/func.go#L578)
pushes VM execution context, points `FunctionCall.Arguments` into the VM stack,
calls the registered Go function, writes its return value, and pops execution
context. `FunctionCall` is a small call view; the owning Runtime/VM contains
mutable execution state. It is not a Go `context.Context` carrier. Runtime-local
state or an embedder's closure must supply cancellation/services as appropriate.

[`runWrapped`](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/runtime.go#L2607)
uses VM exception handling, preserves uncatchable failures, and distinguishes
top-level leave from nested execution. `leave` drains promise jobs and clears
the VM stack; `leaveAbrupt` discards jobs and clears the interrupt. Nested calls
therefore require restoration of saved execution context, not reuse of one
unqualified global current-call slot. The
[`VM`](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/vm.go)
contains the context, try, iterator, and reference stacks that make this work.

Async propagation is explicit and conditional:
[`builtin_promise.go`](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/builtin_promise.go#L155)
captures `AsyncContextTracker.Grab` state when a reaction is registered and calls
`Resumed`/`Exited` around its execution. Retention belongs to the queued job's
captured state. Ordinary calls do not manufacture this async tracking object.
Escaping JavaScript values remain tied to their Runtime and Go GC graph; this
is not an automatic close protocol for arbitrary external Go resources.

The [concurrency contract](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/README.md#is-it-goroutine-safe)
restricts a Runtime to one goroutine at a time. Interrupt signaling is a separate
supported operation. **Transfer:** saved private frames and lazy async capture.
Do not transfer unsynchronized mutable runtime-local state into Ferret's joined
worker calls, or mistake a borrowed stack view for a durable invocation object.
The pinned [interrupt regression corpus](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/runtime_test.go#L1963)
checks nested async/generator interruption and frame cleanup. This is a useful
counterpart to Ferret's nesting/retry/Goexit controls, not proof of equivalent
external resource or retained-context contracts.

## Starlark-Go

[`Thread`](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/eval.go#L25)
holds the call stack, client locals, profiling state, step budget, and an atomic
cancellation reason. `SetLocal` lazily creates its map before execution; locals
are shared thread dependencies, not per-call state. `Cancel`/`Uncancel` are
explicit concurrency exceptions. A builtin that blocks owns the responsibility
for observing cancellation while the interpreter is not running.

[`Call`](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/eval.go#L1196)
uses unused capacity in `thread.stack` as a freelist of private frames. It only
allocates a frame when none is available, pushes it, calls `CallInternal`, and
uses defer to clear the entire frame and pop it even when a builtin panics.
Before popping, ordinary errors are converted to frame-aware `EvalError` values.
`CallFrame` returns a copy and `CallStack` allocates a snapshot; consumers are
not given the reusable internal frame itself.

[`Builtin.CallInternal`](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/value.go#L830)
invokes a registered function with Thread, builtin, positional tuple and keyword
tuples. Closures/free variables and value freezing have distinct ownership from
the active frame. GC/freeze do not settle arbitrary host I/O resources.

**Transfer:** this is a concrete Go example of reuse with reference scrubbing
and snapshot-based observation. Ferret can reuse a private frame while preserving
its existing callback signature. Starlark's frame scheme does not establish that
a retained Ferret CallContext may point into that reusable frame or that Thread
mutation is safe for concurrently joined workers.

## Lua

[`precallC`](https://github.com/lua/lua/blob/bd1578bdc53afd234e4ad8dd59bc0e99ea3ddc1f/ldo.c#L624)
ensures stack capacity, prepares `CallInfo`, sets the active call, and invokes
`lua_CFunction(lua_State*)`. The
[`state`](https://github.com/lua/lua/blob/bd1578bdc53afd234e4ad8dd59bc0e99ea3ddc1f/lstate.h#L285)
separates thread stack/current-call data from shared `global_State`; registry,
upvalues, and extra space carry embedder dependencies. Cancellation/deadlines
are embedder/hook policy, not Go-context propagation.

[`luaD_pcall`](https://github.com/lua/lua/blob/bd1578bdc53afd234e4ad8dd59bc0e99ea3ddc1f/ldo.c#L1065)
saves call/error-handler state, enters a protected execution boundary, restores
it on failure, and runs protected closing. `luaD_closeprotected` retries closing
after a closer raises so subsequent obligations can still be attempted. Its
status/error-object policy is different from Ferret's ordered secondary error
aggregation. [`luaF_close`](https://github.com/lua/lua/blob/bd1578bdc53afd234e4ad8dd59bc0e99ea3ddc1f/lfunc.c#L232)
closes open upvalues and to-be-closed variables. Open upvalues are promoted from
stack locations to closed storage when they escape; registry references through
[`luaL_ref`](https://github.com/lua/lua/blob/bd1578bdc53afd234e4ad8dd59bc0e99ea3ddc1f/lauxlib.c)
provide explicit longer-lived roots. C closures allocate captured-upvalue storage
when created, not on every ordinary call.

**Transfer:** preserve reusable stack frames privately, promote escaping state,
and protect each exceptional cleanup boundary. C `setjmp`/`longjmp` machinery
and Lua's VM-owned reference model do not translate to Go's arbitrary retained
interfaces. Lua's state is not a lock-free concurrent context; embedding policy
must serialize shared mutable state. The [5.5 manual](https://www.lua.org/manual/5.5/manual.html)
provides the public stack, registry, protected-call and close contracts.

## Wasmtime

[`HostFunc`](https://github.com/bytecodealliance/wasmtime/blob/16f15f7b4c0212291db84dae34be5bbbc1dc6ed9/crates/wasmtime/src/runtime/func.rs#L2328)
owns a registered callback context. `array_call_trampoline` loads that persistent
callback, constructs a temporary `Caller`, borrows the raw argument slice, enters
a GC LIFO scope, calls the host closure and exits the GC scope through the host
entry machinery. The representation separates function registration, Store data,
and invocation-local borrowed views.

[`Caller<'a, T>`](https://github.com/bytecodealliance/wasmtime/blob/16f15f7b4c0212291db84dae34be5bbbc1dc6ed9/crates/wasmtime/src/runtime/func.rs#L2109)
contains `StoreContextMut<'a, T>` and caller-instance information. `sub_caller`
reborrows it for nesting. Rust lifetimes and exclusive mutable borrowing prevent
retaining this caller beyond its permitted lifetime in safe code. Store data is
the service/context carrier; it is not Go's cancellation context. Host functions
have explicit Send/Sync bounds, while mutable Store access is controlled by the
borrow. Async APIs and engine interruption have their own machinery.

[`invoke_wasm_and_catch_traps`](https://github.com/bytecodealliance/wasmtime/blob/16f15f7b4c0212291db84dae34be5bbbc1dc6ed9/crates/wasmtime/src/runtime/func.rs#L1472)
and Store entry/exit manage traps and unwind state. The
[`Store`](https://github.com/bytecodealliance/wasmtime/blob/16f15f7b4c0212291db84dae34be5bbbc1dc6ed9/crates/wasmtime/src/runtime/store.rs)
owns runtime objects and has explicit drop machinery. Component
[`resources`](https://github.com/bytecodealliance/wasmtime/blob/16f15f7b4c0212291db84dae34be5bbbc1dc6ed9/crates/wasmtime/src/runtime/component/resources.rs)
distinguish owned and borrowed resource handles and dynamic resource scopes.
These are additional lifetime contracts, not evidence that a generic host callback
automatically provides Ferret's acquisition and secondary-diagnostic guarantees.

**Transfer:** share registrations/dependencies and keep invocation views thin.
Safe borrowed Caller retention restrictions cannot be imposed on Ferret's Go
interface without changing its contract. Reproduce their effect using durable
identity and synchronization, not an undocumented stack-only assumption.

## CPython

[`PyCMethod_New`](https://github.com/python/cpython/blob/5ca3102a792a4799ff02a55031a46be53b38b7e7/Objects/methodobject.c#L47)
selects a vectorcall entrypoint from the C method flags when the callable is
constructed. `cfunction_vectorcall_FASTCALL` takes a borrowed argument array,
gets the current `PyThreadState`, enters recursive-call accounting, calls the C
method and leaves that accounting. The
[`call protocol`](https://docs.python.org/3/c-api/call.html#the-vectorcall-protocol)
avoids otherwise unnecessary argument tuple/dictionary construction; it does not
remove the callable's result/error contract. `_Py_CheckFunctionResult` in
[`call.c`](https://github.com/python/cpython/blob/5ca3102a792a4799ff02a55031a46be53b38b7e7/Objects/call.c#L25)
checks consistency between the returned object and thread exception state.

[`context.c`](https://github.com/python/cpython/blob/5ca3102a792a4799ff02a55031a46be53b38b7e7/Python/context.c#L319)
keeps logical context in thread state. Context creation is lazy; copies share
persistent HAMT storage. Enter/exit preserve a previous-context link and update
the context version. ContextVar lookup can use a thread/version cache in the
GIL build; that cache is explicitly disabled under `Py_GIL_DISABLED`. Context
variables are not cancellation/deadline propagation. The
[`C API`](https://docs.python.org/3/c-api/contextvars.html)
defines reference ownership for those context objects.

Interpreter frames and externally observable frame objects have different
representations in
[`pycore_frame.h`](https://github.com/python/cpython/blob/5ca3102a792a4799ff02a55031a46be53b38b7e7/Include/internal/pycore_frame.h).
The [frame design](https://github.com/python/cpython/blob/5ca3102a792a4799ff02a55031a46be53b38b7e7/InternalDocs/frames.md)
is realized by `_PyFrame_MakeAndSetFrameObject` and `take_ownership` in
[`Python/frame.c`](https://github.com/python/cpython/blob/5ca3102a792a4799ff02a55031a46be53b38b7e7/Python/frame.c#L21):
observable frame objects are created on demand; when one outlives its interpreter
frame, frame data is copied into the durable object and its owner/linkage updated.
Escaping objects require owned references; reference decrements and GC participate
in reclamation. Neither refcount finalization nor exception state matches
Ferret's exactly-once managed release and multi-occurrence cleanup reporting.

**Transfer:** specialize private argument transport, share immutable context
structure, and materialize diagnostics/observable state on demand. Keep Ferret's
existing public callback kinds. CPython's native ABI, refcounts, current-thread
state and GIL-specific fast paths cannot be transplanted as Go concurrency or
retained-context guarantees.

## V8

[`FunctionCallbackInfo`](https://github.com/v8/v8/blob/45424ec5d801f3bb78610412fd141e62ca067ac0/include/v8-function-callback.h#L126)
is a view over callback stack storage; copying and moving it are disabled.
[`FunctionCallbackArguments::CallOrConstruct`](https://github.com/v8/v8/blob/45424ec5d801f3bb78610412fd141e62ca067ac0/src/api/api-arguments-inl.h#L157)
retrieves the registered function pointer, constructs an `ExternalCallbackScope`,
and invokes the callback with that view. Isolate and current context contain
shared execution and embedder state. The external callback scope provides
entry/exit attribution rather than a fresh generic environment per call.

[`HandleScope`](https://github.com/v8/v8/blob/45424ec5d801f3bb78610412fd141e62ca067ac0/src/handles/handles.cc#L185)
uses handle storage that grows in blocks. The
[`scope destructor`](https://github.com/v8/v8/blob/45424ec5d801f3bb78610412fd141e62ca067ac0/src/handles/handles-inl.h#L195)
calls CloseScope to restore the active boundary and remove extensions. Escaping
values need an escaping/persistent rooting mechanism;
[`GlobalHandles`](https://github.com/v8/v8/blob/45424ec5d801f3bb78610412fd141e62ca067ac0/src/handles/global-handles.cc#L624)
allocates durable roots and has explicit weak-handle paths. Retaining a callback
view or a dead local handle is not that mechanism. The
[`embedder guide`](https://v8.dev/docs/embed)
separates isolate, context, local handles and scopes. These roots keep JS values
alive; arbitrary host-resource cleanup still needs an embedding contract.

[`Isolate`](https://github.com/v8/v8/blob/45424ec5d801f3bb78610412fd141e62ca067ac0/src/execution/isolate.cc)
contains exception, stack and execution bookkeeping. Nesting must restore that
state. Isolate access must follow its thread/locking rules; callback state is
not an independently concurrent Go context. Cancellation is explicit embedder
termination policy, not an inherited Go deadline.

**Transfer:** privately batch nonescaping handles/frames and make escaped roots
independent. C++ noncopyable views, scope destruction, and VM-controlled rooting
provide restrictions that Ferret cannot assume for its existing Go callbacks.

## Convergence implications

1. Keep the existing CallContext and context-dependent resource-free functions.
   Sharing dependencies does not imply that a callback ignores context.
2. Reuse only execution-private state. Durable callback-visible identity must
   survive retention, derived contexts, VM reuse, nesting, and settlement races.
3. Materialize private diagnostic state lazily, but preserve its identity after
   settlement and keep physical failure occurrences distinct.
4. Measure backing-allocation reachability, not just view size or allocation
   count. Foreign runtimes' borrowed frames do not justify sibling-scope retention.
5. A common lifecycle handshake is plausible for 2.7e, but unifying ownership and
   diagnostic authority requires its own proof of revocation, rollback, reporting,
   concurrency and result-handoff contracts. The isolated experiment is not that
   production proof.
