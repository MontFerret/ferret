# Historical baseline

The March 11, 2026 archive already has three ways to release something. A Go function can defer cleanup, the compiler can emit `OpClose`, and a caller can close a `Result`. They cover different lifetimes. None tells a native function whether returning a value transfers a cleanup duty.

## Evidence and scope

| Item | Basis |
|---|---|
| Revision | `5f387ebcfc956840d42a146f7a55f49766e809ff`, tree `b19fe79c9c7c604deabbce01cd1becc9baa3f372` |
| Selection | Git history identifies this as the immediate parent of `6c1d44bd`, the first v2 addition of `pkg/vm/internal/mem/owned_resources.go`. This gives a close boundary with existing lifecycle behavior to study. |
| Source check | The archived `pkg/vm/internal/mem/` contains `cache.go`, `registers.go` and `scratch.go`. The module is `github.com/MontFerret/ferret/v2`, Go 1.23, toolchain go1.24.5 (`go.mod:1–5`). |
| Method | Static trace from grammar to emitter, dispatch, helpers and embedding, cross-checked against test assertions. All file references in this series start at the archive root and use one-based inclusive lines. |

The coordinator verified the parent with `git rev-parse 6c1d44bd^` and the addition with `git log --diff-filter=A -- pkg/vm/internal/mem/owned_resources.go`. The investigator used a standalone archive. This assessment excludes later source and earlier design reports. The test references describe assertions in source. The [separate experiments](initial/results.md) measure selected paths. Live providers remain unverified.

## The embedding boundary

```text
New → Engine.Compile → Plan.NewSession → Session.Run → Result.Next … → Result.Close
                           │                  │
                           └ fresh VM         └ may run again sequentially
Engine.Run wraps the middle steps and closes Session then Plan before delivery.
VM.Run alone returns (runtime.Value, error).
```

1. **Bootstrap.** `Module.Register` gets host configuration and hooks (`module.go:3–14`). `hostBuilder.Build` builds functions and clones parameter and encoding registries (`host.go:9–26,51–64`). `Params.Clone` copies map entries, preserving value references (`pkg/runtime/params.go:133–145`). `New` runs engine close hooks on module, host-build and init errors and joins failures (`engine.go:19–63`). See `TestEngineNewJoinsModuleRegistrationAndCloseHookErrors` (`engine_test.go:128–165`).
2. **Plan and session.** `Engine.Compile` runs compile hooks and constructs a plan sharing host state (`engine.go:66–88`). `Plan.NewSession` extends the environment and creates a VM for that program (`plan.go:17–35`). With no options, `ExtendEnvironment` returns the supplied environment as is (`pkg/vm/env.go:114–126`). A directly created session permits sequential reuse with unchanged environment and encoding registry. Concurrent use is excluded (`session.go:12–27`).
3. **Run and delivery.** Before hooks may replace the context. A before-hook error returns immediately. Otherwise `Session.Run` adds the encoding registry, runs the VM and passes its error to after hooks. An after-hook error can discard a successful output. Only success through both steps calls `newResult` (`session.go:29–49`). `TestSessionRunReturnsAfterHookErrorOnSuccess` and `TestSessionRunJoinsVMAndAfterHookErrors` assert the distinction (`session_test.go:52–85,117–162`).
4. **Teardown.** `Engine.Run` defers session then plan close, logging returned failures. Its caller receives the result after those defers (`engine.go:90–127`, `engine_lifecycle_test.go:146–204`, `TestRunLogsDeferredCleanupErrorsWithoutChangingRunResult`). The close methods dispatch hooks (`engine.go:129–135`, `plan.go:37–44`, `session.go:51–57`). The registries call them in reverse order, join errors and leave the lists in place (`hooks.go:207–225,304–322,407–425`, `runCloseHooks`). Close hooks take no execution argument (`hooks.go:63–89`). They give no automatic result lease or once-only guard.

### What the consumer receives

`Result` exposes `Next(ctx)` and `Close()`. `newResult` treats non-iterables and maps as scalars. A scalar yields once. Other iterables become rows. The first `rowsResult.Next` creates an iterator using the reader's context, which may differ from the run context. EOF is remembered, as are other returned errors (`result.go:11–45,57–64,76–105`).

Both close methods type-assert the **original top-level value** to `io.Closer` on each call (`result.go:47–55,66–74`). Neither explicitly closes a separately created iterator, descends into children, sets a closed flag or clears the stored value. A source may implement its own delegation. `ForEach`, `Collect`, `One` and `JSONStream` consume results without closing them. `Collect` saves value interfaces and `One` can stop after one row (`helpers.go:19–81`). `IsScalar` checks a concrete type (`helpers.go:13–17`), which matters for any wrapper.

## From FQL to storage

| Step | Evidence | Consequence |
|---|---|---|
| Program | `pkg/parser/antlr/FqlParser.g4:149–220,249–262,552–554,714–731,899–901`, `body`, `functionBlock`, `forExpression`, `expressionAtom` and `errorOperator` | Statements can have side effects. Programs end in a return or loop. A call or parenthesized expression can be protected with `?`. An evaluated value need never appear in the answer. |
| Lowering | `pkg/compiler/visitor.go:28–41`, `VisitProgram`. `pkg/compiler/internal/stmt.go:125–139,165–170,202–209`, `CompileExpressionStatement` and `CompileVariableDeclaration`. `pkg/compiler/internal/expr.go:3054–3098,3118–3145`, `compileHostFunctionCallWith`, `compileUdfCallWith`, `EmitUdfTailCall` and `prepareUdfCallArgs` | The visitor collects user-defined functions (UDFs), compiles the body and emits UDFs. Ignored bindings still evaluate. A host call binds name and arity, with result type `TypeAny`. UDF captures become extra arguments. |
| Program layout | `pkg/compiler/compiler.go:20–35,80–132`, `New` and `Compile`. `pkg/bytecode/program.go:12–35,55–67`, `Program` and `MarshalJSON`. `pkg/bytecode/instruction.go:3–6`, `Instruction`. `pkg/bytecode/operand.go:5–24`, `Operand` | The compiler produces code, register count, functions, constants, parameters, catch triples and metadata, then runs optimization. Instructions have three operand slots. Negative operands encode constants. Slot zero is reserved for the final answer. Catch targets survive serialization. |
| Start | `pkg/vm/vm.go:15–47,86–137`, `NewWith` and `runCore`. `pkg/vm/vm_warmup.go:13–54,98–125`, `warmup` and `bindParams` | The VM holds reusable storage, instructions, caches, PC and frames. Validation and warmup precede dirty-register reset. Parameters bind into scratch slots. Dispatch increments PC before executing each instruction. Loads and moves assign interfaces directly. |
| Host call | `pkg/runtime/function.go:10–29`, `Function` through `Function4`. `pkg/vm/vm_host_calls.go:26–35,47–118,121–175`, `hostCallArgs`, `callCachedHostFunction`, `execHostCall` and `setCallResult` | Fixed arities and variadic fallback receive context and values. The large variadic path copies slots into a slice. A successful return writes the value. On error the output is discarded, including when a protected call yields `None`. See `TestHostFunctionCallArities` and `TestHostFunctionProtectedCall` (`test/integration/vm/vm_host_call_test.go:31–77`). |
| UDF | `pkg/vm/vm_udf_calls.go:64–79,109–132,159–199`, `callUdf` and `tailCallUdf`. `pkg/vm/internal/frame/stack.go:65–104`, `ReturnToCaller` and `UnwindToProtectedFrame`. `pkg/vm/vm.go:602–639`, `OpReturn` | A call saves the caller's window and copies arguments. Tail calls stage arguments and clear or replace the active window. Return restores a caller and writes its destination, or saves the top-level result in slot zero. Protected unwind discards windows and writes `None`. |
| Collection | `pkg/compiler/internal/loop.go:281–318`, `compileFinalization`. `pkg/vm/vm_exec_dataset.go:20–51,52–90`, `execDatasetOps`. `pkg/vm/internal/data/dataset.go:14–50,61–75,150–165`, `NewDataSet`, `Append` and `canAdd` | A loop can accumulate values before the host ever reads rows. Array pushes, object stores and dataset appends pass through values. Distinct filtering can omit an item. A dataset can itself be the returned list. |

### Aliasing and native code

`Value` declares stringification, hashing and a documented shallow `Copy` (`pkg/runtime/value.go:9–15`). `ValueOf` passes through existing values and can build nested arrays and objects (`pkg/runtime/value_helpers.go:94–108,129–160`). Copy behavior varies by implementation.

- `Array.Copy` and `Object.Copy` allocate new outer storage. Children can remain shared. `Array.Slice` shares even the backing array. `Append`, `SetAt` and `Object.Set` store supplied values (`pkg/runtime/array.go:114–147,252–267,314–327`, `pkg/runtime/object.go:157–192,300–314`). A Go caller can append an array to itself.
- `Clone` recursively delegates where possible and can fail. The nested array in `TestObject` becomes independent (`pkg/runtime/object_test.go:490–508`). `Box.Copy` preserves a pointer or slice target (`pkg/runtime/box.go:25–40`, `pkg/runtime/box_test.go:152–169`, `TestBox`). A clone of arbitrary input carries no general promise of detachment.
- `Proxy.Copy` wraps the target again. `Proxy.Iterate` may invoke host code. `ProxyMap.Set` can write straight into a Go map, and `bindUnwrapped` can assign the original Go object (`pkg/sdk/proxy.go:118–135,168–176`, `pkg/sdk/proxy_map.go:30–66`, `pkg/sdk/decode.go:176–200`). A VM store hook would miss changes through another reference to that map.

- `OpLoadObject` creates a `FastObject` (`pkg/vm/vm.go:134–137`). Even `FastObject.Clone` retains the VM's shape cache (`pkg/vm/internal/data/fast_object_runtime.go:15–96`, `Copy` and `Clone`). Adding a key can touch shared mutable state through `SetStringCached` and `Transition` (`pkg/vm/internal/data/fast_object_storage.go:139–164`, `pkg/vm/internal/data/shape_cache.go:58–84`). Keeping a result alive grants no concurrency guarantee.
- `DataSet.Copy` returns its receiver (`pkg/vm/internal/data/dataset.go:61–67`). `Append` in the standard library calls `Copy` on a non-array list then appends to the returned list (`pkg/stdlib/arrays/append.go:39–66`). As a static probe, try `LET xs = (FOR i IN [1] RETURN i) LET ys = APPEND(xs, xs) RETURN [LENGTH(xs), LENGTH(ys)]`. If the dataset flows through unchanged it can contain itself. Inspect lengths without recursively rendering the graph. The array and object clone loops above have no cycle memoization.

Host behavior also enters through `OpDispatch` (`pkg/vm/vm.go:527–549`) and `ApplyQuery` (`pkg/vm/internal/operators/query.go:23–72`). A single queryable can return a preexisting list. A list of queryables is flattened by iterating and appending the items. `testDispatcher.Dispatch` retains events in Go and `TestDispatch` inspects their options after execution (`test/integration/vm/vm_dispatch_test.go:12–30,52–105`). Hidden retention is possible with the ordinary API.

## Cursors, waits and exits

**FOR IN.** `emitForInLoopIteration` emits `OpIter` and `OpIterNext`. EOF and LIMIT target the end label. Offset and filter can continue. `EmitFinalization` emits `OpClose` for the iterator state followed by any counter resets (`pkg/compiler/internal/core/loop.go:59–69,159–170,196–204`, `pkg/compiler/internal/loop.go:457–484`, `compileLimit`, `compileOffset` and `compileFilterClause`). `execIterOps` wraps a successful iterator, advances it and exposes key/value references (`pkg/vm/vm_exec_iter.go:20–72`). `OpClose` clears its register before calling the optional closer. `data.Iterator.Close` delegates to the underlying iterator if supported (`pkg/vm/vm.go:271–285`, `pkg/vm/internal/data/iterator.go:22–49`).

**Other consumers.** `Iterator` requires `Next` and EOF. `runtime.ForEach` closes an optional closer after `ForEachIter` returns, even on an early stop. A close error takes precedence and a panic bypasses that code. `ForEachIter` leaves close to its caller (`pkg/runtime/iterator.go:10–63`). The iterable branch of `Includes` and the conversion loop in `ToList` open iterators without an explicit close (`pkg/stdlib/collections/include.go:24–43`, `pkg/runtime/value_helpers.go:284–307`). SDK `bindSlice` uses a background context and defers `closeIterOnReturn`, keeping a primary error if both fail (`pkg/sdk/decode.go:203–227,550–562`). `TestDecode` asserts close on success (`pkg/sdk/decode_test.go:313–329`).

**Event wait.** `Observable.Subscribe` returns a closable `Stream` with channel-based reads (`pkg/runtime/observable.go:31–41`). `compileEvent` reuses one register for the source copy, stream and iterator. It retries rejected events and closes at its end label (`pkg/compiler/internal/wait.go:113–164`). `execStreamOp` subscribes before `execStreamIterOp` casts the timeout (`pkg/vm/vm_exec_stream.go:16–57`). `StreamValue.Iterate` builds a wrapper (`pkg/vm/internal/data/stream.go:21–31`). `StreamIterator.Next` passes context to the first read, then selects between the channel and a per-call timer. Channel EOF sets `closed`, so subsequent `Close` skips `stream.Close` (`pkg/runtime/observable_iter.go:21–63`). `TestWaitforEvent` counts reads on matches. Its stream close is a no-op (`test/integration/vm/vm_waitfor_event_test.go:24–34,56–62,88–145`).

**Predicate wait and cancellation.** `emitWaitPredicatePollLoop` re-evaluates, sleeps and may move a successful value to the result (`pkg/compiler/internal/wait.go:336–366,420–436`). `Sleep` observes `ctx.Done()` (`pkg/vm/internal/data/helpers.go:22–33`). The dispatch loop has no uniform cancellation check (`pkg/vm/vm.go:113–138,582–616`). A context reaching a provider does not establish when the provider will return.

**Failure.** `handleErrorWithCatch` can redirect the PC, while `handleProtectedError` only tries a protected frame (`pkg/vm/vm_errors.go:12–50,68–84`). Non-EOF iteration errors use the latter. `VM.Run` defaults to panic recovery with diagnostics and can propagate instead (`pkg/vm/options.go:20–36`, `pkg/vm/vm.go:50–84`, `pkg/vm/vm_test.go:28–96`, `TestPanicPolicyRecoversPanics` and companions). `TestUDFProtectedUnwindDeepFrames` verifies resumed computation and repeated failures (`test/integration/vm/vm_udf_protected_unwind_test.go:5–36`). `TestCallStackUnwindToProtectedFrame_ReclaimsRegisters` verifies window reuse (`pkg/vm/internal/frame/stack_test.go:10–96`). Neither counts provider releases.

## External resources represented here

`Read` returns bytes and `Write` defers file close without reporting its error (`pkg/stdlib/io/fs/read.go:13–27`, `pkg/stdlib/io/fs/write.go:49–64`). HTTP `makeRequest` returns bytes too, but registers body close only after `ReadAll` succeeds. Its read-error branch returns before that defer (`pkg/stdlib/io/net/http/request.go:52–85`). The body never enters a VM register.

`StorageManager` embeds `io.Closer` and `StateManagerFactory.New` can return it (`pkg/runtime/storage.go:31–41`). These declarations alone establish no active storage lifetime. The browser driver setup in `examples/embedded/main.go:66` and `test/e2e/cli.go:336` is commented out. `mockNode.Query` and `mockDBQueryable.Query` supply test data (`test/integration/vm/vm_queryable_test.go:123–165`). Browser sessions, database pools and dependent pages or cursors below are design cases, not observed live integrations.

The [problem analysis](problem.md) separates cleanup gaps from heap retention and from contracts that would have to be added.
