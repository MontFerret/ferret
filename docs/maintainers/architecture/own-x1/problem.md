# What needs an owner?

Consider two programs using the same host object.

```fql
RETURN @client
```

```fql
RETURN {client: @client}
```

Suppose the application keeps the client for a second run and its value implements `io.Closer`. The parameter load preserves the reference. Closing the first result calls the client's `Close`. Closing the second has no path from the ordinary object to its child. See `OpLoadParam` and `OpLoadObject` (`pkg/vm/vm.go:132–137`), `execDatasetOps` (`pkg/vm/vm_exec_dataset.go:68–89`) and `newResult` and both close methods (`result.go:31–74`). The caller's intention was the same in both cases. The archive has no parameter annotation to express it.

Now replace `@client` with a call that creates a fresh lease. Leaving the child alone can strand it. Recursively closing everything would also close the application client in the first example. **The missing information is who accepted a duty to release an acquisition, and for how long consumers may use it.**

## Separate the problems

| Concern | Unit and natural boundary | Evidence and consequence |
|---|---|---|
| Go memory | Reachable heap objects, including graphs and cycles | Ordinary strings, buffers, arrays, maps and interface slots can follow Go reachability. Retaining a closed object's reference can keep a large buffer live. Dropping the last reference schedules no reliable close deadline. See [Go foundations](prior-art.md#go-foundations). |
| Temporary native I/O | An operation owns what it opens for private use | `makeRequest` registers cleanup after reading the body (`pkg/stdlib/io/net/http/request.go:70–84`). On read failure there is no value for an ownership system to discover. The fix belongs immediately after successful acquisition. |
| Execution machinery | One traversal or subscription, including all wrappers | `OpIter` calls `Iterate` on an input. `OpStream` subscribes to an observable (`pkg/vm/vm_exec_iter.go:20–46`, `pkg/vm/vm_exec_stream.go:16–55`). The consumer can arrange release even when its input is borrowed. |
| Data that depends on a resource | A view plus the period for which its provider promises validity | `finalizeSorting` saves data across loop finalization (`pkg/compiler/internal/loop_sort.go:125–158`). `ApplyQuery` copies item references across inner traversals (`pkg/vm/internal/operators/query.go:38–71`). A row backed by a buffer reused on the next read can already be invalid before the query ends. Keeping the cursor open alone cannot fix that. |
| Externally usable acquisitions | A module, application, or explicit recipient of a release obligation | `Function` returns only a value and error (`pkg/runtime/function.go:10–29`). New resources can be discarded, nested, aliased or returned. A raw `VM.Run` returns no closer of its own (`pkg/vm/vm.go:50–57`). An owner must be identified before any of those outcomes. |
| Result consumption | A caller controls the time between delivery and last use | `rowsResult.Next` may open a cursor after the session and plan have closed (`result.go:76–105`, `engine.go:99–126`, `Engine.Run`). `One` can stop immediately and `Collect` can retain all rows (`helpers.go:35–62`). EOF need not end use of those rows. |
| Independent provider | Client, pool, browser or storage manager with its own shutdown rules | Engine hooks and `StorageManager.Close` are distinct from any one result (`hooks.go:59–65`, `pkg/runtime/storage.go:31–40`). Returning a connection to a pool and shutting down the pool are separate operations. Which one is valid depends on the provider contract. |

An **obligation** means one agreed release action. A **lease** gives a holder the right to use a resource for a stated period and carries a release obligation. A **borrow** permits use within an existing lifetime without acquiring that obligation. A **view** may depend on several things, such as a browser page and its context. A resource **escapes** when permitted use must extend past the boundary that would otherwise end its validity. A Go pointer that happens to survive the boundary proves neither permission nor continued validity.

## What the VM cannot infer

**Acquisition.** Imagine two implementations of `LOOKUP()`. They return the same wrapper and nil error. One lends the module's singleton. The other transfers the last lease on it. Both executions can produce exactly the same registers and output graph. Any deterministic algorithm restricted to those observations must choose the same release behavior for both, and one choice is wrong. Even a perfect graph walk cannot tell them apart.

**Last use.** A second native function can save its input in a field, enqueue work, mutate a supplied map or do nothing, returning the same scalar each time. The dispatcher test actually stores events (`test/integration/vm/vm_dispatch_test.go:18–29,78–105`, `Dispatch` and `TestDispatch`). `ProxyMap.Set` can persist a reference outside the VM (`pkg/sdk/proxy_map.go:52–66`). If unrestricted retention is valid forever, there is no finite safe release deadline. Require a bounded borrow, a detached copy with specified semantics, or a separately acquired right. Forbid undeclared longer use by contract. Enforcement requires provider cooperation.

**Identity.** Two aliases of a lease should trigger one return. Two checkouts of the same physical client can require two returns. Wrapper address, content equality and resource identity all answer different questions. `Box.Copy` can produce another wrapper for the same target (`pkg/runtime/box.go:38–40`). `DataSet.Hash` returns zero and `data.Iterator.Hash` panics (`pkg/vm/internal/data/dataset.go:61–67`, `pkg/vm/internal/data/iterator.go:59–65`). `Binary` is a slice (`pkg/runtime/binary.go:9–13`), so using every dynamic `Value` as a Go map key can panic. Give each accepted release its own identity.

**Discovery.** Calling `Iterate` to find children might consume a one-shot cursor or run arbitrary host code (`pkg/sdk/proxy.go:168–176`, `Proxy.Iterate`). The next row might not exist yet. Calling every apparent closer is unsafe even within the archive. `NewSorter` stores an ordinary array and `Sorter.Close` makes an unchecked `io.Closer` assertion on its list (`pkg/vm/internal/data/sorter.go:16–23,70–79`). A blanket sweep that reaches such a sorter could panic. This hypothetical sweep goes beyond the normal sorting path.

## Two failure paths to reproduce

1. **Caught loop body.** Try `LET r = (FOR i IN @src LIMIT 1 RETURN FAIL())? RETURN r` with a counted iterator and a failing host function. `compilePredicateAtom` targets `endCatch - 1` for caught FOR IN (`pkg/compiler/internal/expr.go:322–341`). `compileLimit` registers a reset (`pkg/compiler/internal/loop.go:457–463`). `EmitFinalization` emits that reset **after** `OpClose` (`pkg/compiler/internal/core/loop.go:159–170`). `setCallResult` can jump directly to the target (`pkg/vm/vm_host_calls.go:154–168`). The emitted sequence suggests a path to the reset that skips close. Inspect O0 and O1 bytecode and count attempts. `TestOptionalChaining` covers a caught loop without that LIMIT and checks the answer (`test/integration/vm/vm_member_test.go:257–260`). This was a static hypothesis. The [O0 and O1 probe](initial/raw/extra.txt) subsequently confirmed it.
2. **Successful print.** `execQuery` defers `res.Close` then calls `printResult`, which defers it again (`test/e2e/cli.go:413–431,587–590`). On normal return, a non-idempotent top-level closer can receive both calls (`result.go:47–55,66–74`). A once-only guard would prevent repetition. It would still allow the first call to close a borrowed client.

## Retention can outlive cleanup

A memory profile needs a control for the following roots. These are possible references inferred from code. Their size and duration require measurement.

- **Reusable VM.** `runCore` resets dirty registers after validation and warmup on the next run. It stores the environment and leaves the answer in slot zero (`pkg/vm/vm.go:86–115,602–616`). `RegisterFile.Reset` clears the current slice (`pkg/vm/internal/mem/registers.go:36–42`). `bindParams` fills scratch slots (`pkg/vm/vm_warmup.go:98–125`). A still-live session can therefore retain earlier data without any external resource.
- **Shorter slices.** `CallStack.Reset` and `Pop` truncate the frame slice (`pkg/vm/internal/frame/stack.go:16–23,35–44`). `tailCallUdf` can shorten a window before clearing it and `Pool.Put` clears the visible length (`pkg/vm/vm_udf_calls.go:180–194`, `pkg/vm/internal/frame/pool.go:37–50`). A pointer in the old tail may remain reachable through backing storage. `Array.RemoveAt` similarly shortens a slice (`pkg/runtime/array.go:364–376`). User-visible slices can share storage, so indiscriminate clearing can change results.
- **Aborted frames.** `callUdf` replaces the active window (`pkg/vm/vm_udf_calls.go:118–130`). `UnwindToProtectedFrame` returns without restoring a caller when no protected frame exists (`pkg/vm/internal/frame/stack.go:81–104`). An uncaught failure can leave the callee window active. Check whether a subsequent run needing a wider root window can proceed. Stack restoration is independently important even if every lease closed.
- **Bound function closures.** `functionsHash` hashes sorted names (`pkg/runtime/function_registry.go:42–60`). `warmup` skips rebinding on an equal hash and `execHostCall` uses the cached function (`pkg/vm/vm_warmup.go:13–51`, `pkg/vm/vm_host_calls.go:131–134`). Reusing a raw VM with same-named functions capturing different pools could keep calling the first pool. This is a separate binding risk outside the fixed-environment session contract.

## Necessary and optional work

Preserve observable FQL values, aliases, protected control flow, lazy reads, documented session reuse and error reporting. Make local releases reliable wherever Ferret acquires a cursor or subscription. Define how a provider supports yielded data. Specify which party may close a returned resource before promising deterministic cleanup.

A generic facility for handing native acquisitions to the caller is conditional on a supported use case. Prompt release of every dead intermediate, transparent export through any Go object, automatic cleanup of abandoned results, and zero-cost handling of arbitrary mutation are stronger demands. The archive does not establish them as language requirements. [Invariants](invariants.md) sets out the enforceable subset.
