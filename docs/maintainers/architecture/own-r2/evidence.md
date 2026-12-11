# Source and evidence registry

Sources accessed on 10 December 2026 (America/New_York). **Contract** denotes the specified language or documented API for the named version. **Implementation** denotes a source reading at the linked revision. An absence claim applies to the traced path. **Observation** refers to an assertion or measurement in the [replay record](experiments.md). **Inference** denotes the researcher's comparison or conditional consequence for Ferret.

| Key | Implementation studied | Exact source revision |
| --- | --- | --- |
| A | MontFerret public result contract v1.0.0-alpha.22 | `b92c0fb17a82eee79763b65ca934a41c69855f19` |
| G | Go 1.27.4, standard toolchain and library | `7b2881024c95a11ddb86663a616340aa3a88b67f` |
| S | Starlark-Go v0.0.0-20261204002516-d911e04ae551 | `d911e04ae5514dc526e6f45db140f55134d9de14` |
| J | goja v0.0.0-20261210182859-bc3d2a2b584b | `bc3d2a2b584b4068cf34422558283aa0a406140d` |
| L | PUC-Lua 5.4.8 | `6e22fedb74cf0c9b6656e9fce8b7331db847c605` |
| T | Java SE 21, javac source from OpenJDK jdk-21+35 | `890adb6410dab4606a4f26a942aed02fb2f55387` |
| Q | SQLite 3.50.4, official amalgamation | Git mirror `8ed5e7365e6f12f427910188bbf6b254daad2ef6`, Fossil source ID `4d8adfb30e03f9cf27f800a2c1ba3c48fb4ca1b08b0f5ed59a4d5ecbf45e20a3` |
| F | Ferret v2, pre-ownership comparison point | `8a2f8ac06c404919aff0ca89d48bde1334ccfcca` |

### G1

**Contract.** The spec's *Defer statements* and *Handling panics* associate deferred calls with the surrounding function, including unwinding and recovery. The `io.Closer` method has an error result and leaves later calls to each implementation. POSIX `os.File.Close` specifies an error on a second close. File methods support concurrent use. [Go specification](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/doc/go_spec.html) · [Closer](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/io/io.go) · [File](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/os/types.go) · [File.Close](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/os/file_posix.go)

### G2

**Contract and implementation.** `Context`, `WithCancel`, `AfterFunc` and their comments delimit cooperative signaling, cancellation trees and concurrent use. Canceling a derived context releases its associated machinery. `runtime.AddCleanup` and `SetFinalizer` specify eligibility, scheduling constraints and cases where callbacks never run. Cleanups can overlap and holding the target reachable through a callback or argument defeats collection. [context.go](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/context/context.go) · [mcleanup.go](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/runtime/mcleanup.go) · [mfinal.go](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/runtime/mfinal.go)

### G3

**Contract and implementation.** `DB.QueryContext`, `RawBytes`, `Rows.Next`, `Rows.Close`, `Rows.Err`, `Rows.initContextClose`, `Rows.awaitDone`, `Rows.close`, and `DB.SetMaxOpenConns` distinguish borrowed data, cursor termination, pooled capacity and cancellation. A successful `Rows.Scan` with a `*RawBytes` destination retains `closemu.RLock` until the caller advances or closes the rows. The cancellation watcher enters `Rows.close` and waits for the write lock. The code skips the watcher for noncancelable query and transaction contexts. The upstream test checks lock retention and concurrent cancellation while reading the bytes. [database/sql](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/database/sql/sql.go) · [TestContextCancelDuringRawBytesScan](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/database/sql/sql_test.go#L4835)

### S1

**Contract and implementation.** `Value.Freeze` specifies transitive immutability. `Iterator.Done` is a consumer obligation with no error result. `NewBuiltin` and `Builtin.CallInternal` pass the thread, builtin, positional and keyword arguments. `Call` reuses or allocates a frame, defers frame clearing, invokes the callable and wraps errors. `Thread.Local/SetLocal`, `Cancel`, and `SetMaxExecutionSteps` document distinct lifetimes and threading rules. [value.go](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/value.go) · [eval.go](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/eval.go) · [language specification](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/doc/spec.md)

### S2

**Implementation.** `Function.CallInternal` maintains the active iterator stack. ITERPUSH, ITERPOP and the deferred exit path call the iterator protocol. The deferred loop walks remaining entries in slice order. The evaluation interrupt path reads thread cancellation state. [interp.go](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/interp.go)

### J1

**Documented embedding contract and implementation.** The README's goroutine and timer sections specify runtime affinity and host scheduling. `Runtime.Set`, `ToValue/toValue`, `wrapReflectFunc`, and `AssertFunction` distinguish native signatures, reflection conversion and an exported JS function that retains the originating runtime. `FunctionCall` carries a receiver and arguments. Native dispatch uses a slice of the VM stack. [README](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/README.md) · [runtime.go](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/runtime.go) · [object.go](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/object.go) · [nativeFuncObject.vmCall](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/func.go)

### J2

**Documented embedding contract and implementation.** `Interrupt`, `ClearInterrupt`, `SetMaxCallStackSize`, `runWrapped`, `leave` and `leaveAbrupt` distinguish native work, JS interruption and job draining. Stack and job cleanup in these paths has no general host disposal callback. [runtime.go](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/runtime.go)

### J3

**Contract, implementation and observation.** `NewSharedDynamicObject` and `NewSharedDynamicArray` wrap Go handlers in objects with null prototypes and no runtime binding. The constructor comments require goroutine-safe handlers. `Runtime.toValue` rejects a foreign object when its runtime is non-nil and differs from the receiving runtime. The upstream tests exercise concurrent writes from separate runtimes through synchronized handlers. The Ferret research probe confirms rejection of an ordinary foreign object. Disposal of any external resource accessed by a handler belongs to the host. [Shared constructors](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/object_dynamic.go#L116-L170) · [Runtime conversion](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/runtime.go#L1895-L1899) · [Upstream tests](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/object_dynamic_test.go) · [Focused replay](experiments.md#goja-runtime-affinity)

### L1

**Contract.** Manual §§2.1, 2.5.3, 3.3.8, 4.2, 4.5 and 4.7 cover userdata, finalizers, to-be-closed variables, C closures, continuation contexts and hooks. Entries for `coroutine.close`, `lua_toclose`, `lua_newstate` and `luaL_ref/unref` cover abandonment, C stack slots, allocator policy and anchoring values. [Lua 5.4 reference manual](https://www.lua.org/manual/5.4/manual.html)

### L2

**Implementation.** `luaF_newtbcupval` links marked stack slots. `luaF_close` removes a slot before calling its metamethod. `StackValue.tbclist.delta` provides space in the stack representation. `OP_TBC`, `OP_CLOSE` and the RETURN variants distinguish marked paths. `luaD_closeprotected` continues after errors. `luaE_resetthread` performs protected closing. Freeing an abandoned coroutine uses `luaE_freethread`. `luaC_checkfinalizer` enrolls a separate GC callback. [lfunc.c](https://github.com/lua/lua/blob/6e22fedb74cf0c9b6656e9fce8b7331db847c605/lfunc.c) · [lobject.h](https://github.com/lua/lua/blob/6e22fedb74cf0c9b6656e9fce8b7331db847c605/lobject.h) · [lvm.c](https://github.com/lua/lua/blob/6e22fedb74cf0c9b6656e9fce8b7331db847c605/lvm.c) · [ldo.c](https://github.com/lua/lua/blob/6e22fedb74cf0c9b6656e9fce8b7331db847c605/ldo.c) · [lstate.c](https://github.com/lua/lua/blob/6e22fedb74cf0c9b6656e9fce8b7331db847c605/lstate.c) · [lgc.c](https://github.com/lua/lua/blob/6e22fedb74cf0c9b6656e9fce8b7331db847c605/lgc.c)

### T1

**Contract.** JLS §14.20.3 specifies resource initialization, reverse closure and suppression on abrupt completion. `AutoCloseable.close` can throw and does not require idempotence. `Throwable.addSuppressed` documents disabled suppression and self-suppression. JNI Design §2 distinguishes thread-local interface pointers, native method local references and explicitly retained global references. [JLS §14.20.3](https://docs.oracle.com/javase/specs/jls/se21/html/jls-14.html#jls-14.20.3) · [AutoCloseable](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/lang/AutoCloseable.html) · [Throwable](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/lang/Throwable.html) · [JNI Design](https://docs.oracle.com/en/java/javase/21/docs/specs/jni/design.html)

### T2

**Implementation.** OpenJDK javac's `Lower.visitTry` calls `makeTwrTry` for a try with resources. `makeTwrBlock` emits nested cleanup, null checks and suppression. This is a compiler observation, independent of which machine instructions a JIT eventually emits. [Lower.java](https://github.com/openjdk/jdk/blob/890adb6410dab4606a4f26a942aed02fb2f55387/src/jdk.compiler/share/classes/com/sun/tools/javac/comp/Lower.java)

### Q1

**Contract and implementation.** The release header comments for `sqlite3_open_v2`, `prepare_v2`, `step`, `column_text/blob`, `finalize`, `close` and `close_v2` define out-parameters, invalidation, evaluation errors and dependent handles. `sqlite3_finalize` enters the DB mutex path and finalizes the VM. `sqlite3Close` and `sqlite3LeaveMutexAndCloseZombie` distinguish busy refusal and deferred destruction. [release header template](https://github.com/sqlite/sqlite/blob/8ed5e7365e6f12f427910188bbf6b254daad2ef6/src/sqlite.h.in) · [vdbeapi.c](https://github.com/sqlite/sqlite/blob/8ed5e7365e6f12f427910188bbf6b254daad2ef6/src/vdbeapi.c) · [main.c](https://github.com/sqlite/sqlite/blob/8ed5e7365e6f12f427910188bbf6b254daad2ef6/src/main.c) · [result values](https://sqlite.org/c3ref/column_blob.html) · [connection close](https://sqlite.org/c3ref/close.html)

### Q2

**Contract and implementation.** The same release header specifies `create_function_v2`, `user_data`, `set_auxdata`, `result_blob`, `interrupt`, threading modes and `limit`. `sqlite3VdbeAddFunctionCall` allocates a context when emitting an opcode. The VM’s `OP_Function/OP_PureFunc` retrieve it and invoke the callback. `sqlite3_set_auxdata` finds or allocates an auxiliary entry and may call the destructor immediately. Registration-data destructors and function-argument cache destructors have different triggers. [sqlite.h.in](https://github.com/sqlite/sqlite/blob/8ed5e7365e6f12f427910188bbf6b254daad2ef6/src/sqlite.h.in) · [vdbeaux.c](https://github.com/sqlite/sqlite/blob/8ed5e7365e6f12f427910188bbf6b254daad2ef6/src/vdbeaux.c) · [vdbe.c](https://github.com/sqlite/sqlite/blob/8ed5e7365e6f12f427910188bbf6b254daad2ef6/src/vdbe.c) · [vdbeapi.c](https://github.com/sqlite/sqlite/blob/8ed5e7365e6f12f427910188bbf6b254daad2ef6/src/vdbeapi.c) · [auxiliary data API](https://sqlite.org/c3ref/get_auxdata.html)

### F1

**Public contract at the historical anchor.** `runtime.Function` and arity helpers take a Go context. `runtime.Value` specifies formatting, hashing and shallow copying. Public `Output`, `Content` and `Consumer` distinguish an owned one-shot result, detached bytes and synchronous borrowed chunks. [function.go](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/function.go) · [value.go](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/runtime/value.go) · [output.go](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/output.go) · [encoding.Output](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/encoding/output.go)

### F2

**Historical behavioral evidence.** `TestSessionCustomCodecRetainsOwnershipHook` checks exactly one close of a nested leaf after collection and repeated output close. `TestSessionBuiltinAdoptsStoredChildrenBeforeRootHook` exercises a hook that mutates the graph and fails. `TestOutputCloseCancelsAndWaitsForBorrowedCallback`, `TestOutputCompletionAndCloseRace` and `TestOutputPanicFinalizesAndPropagates` constrain public cleanup and competition. These are compatibility witnesses for R3, read at the anchor. [codec tests](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/output_discovery_test.go) · [output tests](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/output_lifecycle_test.go)

### F3

**Historical implementation and observation.** At `8a2f8ac0`, raw `vm.Result` can retain closers. `Session.execute` calls `Execution.MaterializeAndClose` before the public `Output` is constructed. It encodes detached content, closes the VM result, and carries separate encoding and cleanup errors into the outcome. The output lifecycle guide describes ownership and transfer of detached bytes. The tracked audit fixture from `bfdc9801` exercises overlapping raw results at the historical anchor. [VM Result](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/vm/result.go) · [Session.execute](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/session.go#L68-L129) · [MaterializeAndClose](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/internal/session/execution.go#L58-L65) · [Output lifecycle](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/docs/maintainers/architecture/runtime.md#output-lifecycle) · [Overlapping-results fixture](https://github.com/MontFerret/ferret/blob/bfdc98015dc8ee29e5aaebf5d4d58fa693d6df8b/docs/maintainers/architecture/resource-ownership-evidence/vm_test.go.txt#L500-L533)

### F4

**Public contract and historical controls.** The API revision in A prohibits synchronous close by the consuming callback. It specifies read-only callback-scoped chunks, external close that cancels and waits, and admission rules for competing and reentrant consumption. At F, the consumption test reenters Collect and gets `ErrOutputInUse`. The external-close test confirms cancellation, readable bytes through callback completion, and preserved cleanup errors. The committed-finalization test separately checks that Close waits for completion. Reentry from a resource cleanup hook depends on the owning cleanup path and is a separate architectural question. [Consumer and Output contract](https://github.com/MontFerret/api/blob/b92c0fb17a82eee79763b65ca934a41c69855f19/result/types.go#L47-L103) · [Historical output tests](https://github.com/MontFerret/ferret/blob/8a2f8ac06c404919aff0ca89d48bde1334ccfcca/pkg/engine/output_lifecycle_test.go) · [Focused replay](experiments.md#historical-ferret-result-and-output-replay)
