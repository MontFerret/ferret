# Source and evidence registry

Access date for all entries: 2026-12-10 (America/New_York). **Contract** denotes the specified language or documented API for the named version. **Implementation** denotes a source reading at the linked revision. An absence claim applies to the traced path. **Observation** refers to an assertion or measurement in the [replay record](experiments.md). **Inference** denotes the researcher's comparison or conditional consequence for Ferret.

| Key | Implementation studied | Exact source revision |
| --- | --- | --- |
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

**Contract and implementation.** `DB.QueryContext`, `RawBytes`, `Rows.Next`, `Rows.Close`, `Rows.Err`, `Rows.initContextClose`, `Rows.awaitDone`, `Rows.close`, and `DB.SetMaxOpenConns` distinguish borrowed data, cursor termination, pooled capacity and cancellation. The code skips the watcher for noncancelable query and transaction contexts and serializes close on the result. [database/sql](https://github.com/golang/go/blob/7b2881024c95a11ddb86663a616340aa3a88b67f/src/database/sql/sql.go)

### S1

**Contract and implementation.** `Value.Freeze` specifies transitive immutability. `Iterator.Done` is a consumer obligation with no error result. `NewBuiltin` and `Builtin.CallInternal` pass the thread, builtin, positional and keyword arguments. `Call` reuses or allocates a frame, defers frame clearing, invokes the callable and wraps errors. `Thread.Local/SetLocal`, `Cancel`, and `SetMaxExecutionSteps` document distinct lifetimes and threading rules. [value.go](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/value.go) · [eval.go](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/eval.go) · [language specification](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/doc/spec.md)

### S2

**Implementation.** `Function.CallInternal` maintains the active iterator stack. ITERPUSH, ITERPOP and the deferred exit path call the iterator protocol. The deferred loop walks remaining entries in slice order. The evaluation interrupt path reads thread cancellation state. [interp.go](https://github.com/google/starlark-go/blob/d911e04ae5514dc526e6f45db140f55134d9de14/starlark/interp.go)

### J1

**Documented embedding contract and implementation.** The README's goroutine and timer sections specify runtime affinity and host scheduling. `Runtime.Set`, `ToValue/toValue`, `wrapReflectFunc`, and `AssertFunction` distinguish native signatures, reflection conversion and an exported JS function that retains the originating runtime. `FunctionCall` carries a receiver and arguments. Native dispatch uses a slice of the VM stack. [README](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/README.md) · [runtime.go](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/runtime.go) · [object.go](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/object.go) · [nativeFuncObject.vmCall](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/func.go)

### J2

**Documented embedding contract and implementation.** `Interrupt`, `ClearInterrupt`, `SetMaxCallStackSize`, `runWrapped`, `leave` and `leaveAbrupt` distinguish native work, JS interruption, job draining and invalid cross-runtime object use. Stack and job cleanup in these paths has no general host disposal callback. [runtime.go](https://github.com/dop251/goja/blob/bc3d2a2b584b4068cf34422558283aa0a406140d/runtime.go)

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
