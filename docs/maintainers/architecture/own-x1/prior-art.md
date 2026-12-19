# Prior art

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined.

How other runtimes tie external resources to a lifetime, what carries over to
Ferret, and what does not. Every entry was checked against its primary source
during this investigation unless marked otherwise.

Verification marks: **read** means the cited page was fetched and the stated
facts were found in it. **partly** means some facts come from an automated
summary of the page rather than its text. **not verified** means the source
could not be fetched and the entry rests on recollection.

## What Ferret is, for the purpose of comparison

A garbage-collected host (Go) embedding an interpreter whose values are host
objects, whose native functions are trusted host code, and whose executions are
short, bounded units that return data. The comparison points that matter are
therefore: who knows about an acquisition, what bounds a lifetime, and whether
the runtime controls value memory.

## Scope-bound cleanup lists

These systems keep a list of obligations per unit of work and empty it when
the unit ends. None of them infers obligations from values.

### PostgreSQL `ResourceOwner` — read

Source: [`src/backend/utils/resowner/README`](https://github.com/postgres/postgres/blob/master/src/backend/utils/resowner/README)

- Introduced to track query-lifespan resources such as buffer pins and locks,
  so that they are released at query end even after an error, without requiring
  every executor data structure to be error-proof.
- Owners form a tree: one per transaction, subtransaction and portal. Releasing
  a parent releases its children.
- Code that acquires a resource *remembers* it with the current owner and
  *forgets* it on normal release. A generic descriptor lets any resource kind
  take part.
- On normal commit, anything still remembered produces a warning. On abort,
  leftovers are expected and are released silently.
- Release runs in phases with per-kind priorities, children before parents.

Transfers: remember at acquisition, forget on explicit release, release
everything at the end; and the commit-time warning as a leak diagnostic that
costs nothing on the normal path. Does not transfer: phases and priorities,
which exist because locks must outlive other resources; the owner tree, since a
Ferret execution has one level.

### APR pools and Subversion's conventions — read

Sources: [APR memory pools](https://apr.apache.org/docs/apr/trunk/group__apr__pools.html),
[pool cleanup](https://apr.apache.org/docs/apr/trunk/group___pool_cleanup.html),
[Subversion coding conventions](https://subversion.apache.org/docs/community-guide/conventions.html)

- A cleanup registered on a pool runs when the pool is cleared or destroyed;
  cleanups run last-in, first-out.
- Subversion's convention for unbounded loops is an *iteration pool*: created
  before the loop, cleared at the start of each iteration, destroyed after it,
  to keep usage constant instead of proportional to the iteration count.
- Functions take a `result_pool` for what they return and a `scratch_pool` for
  temporary data.

Transfers: this is the loop-peak problem, and the answer is an explicit,
conventional inner scope, not inference. The result/scratch split is the same
distinction Ferret faces between what the result still needs and what it does
not, and there too the caller states it because the callee cannot know.

### Python `contextlib.ExitStack` — read

Source: [contextlib](https://docs.python.org/3/library/contextlib.html#contextlib.ExitStack)

- Callbacks registered during execution run in reverse order when the stack
  closes. They do not run when the stack is garbage collected.
- `pop_all()` moves every callback into a new stack and runs nothing. Its
  stated use is all-or-nothing setup that keeps resources open afterwards.

Transfers: dynamic registration, reverse order, and `pop_all` as the model for
handing a run's obligations to its result.

### TC39 explicit resource management — read

Source: [proposal README](https://github.com/tc39/proposal-explicit-resource-management) (stage 3)

- `using` disposes bindings in reverse order when the block exits.
- `DisposableStack` offers `use`, `adopt(value, fn)` for a value that is not
  itself disposable, `defer(fn)`, and `move()`, which transfers everything to a
  new stack and leaves the original empty.
- A disposal error that follows an earlier error is wrapped so that both are
  preserved.

Transfers: `adopt` as registration of an arbitrary cleanup function, `move` as
transfer, and the rule that cleanup errors never replace the primary one.

### Haskell `resourcet` — partly

Source: [Control.Monad.Trans.Resource](https://hackage.haskell.org/package/resourcet/docs/Control-Monad-Trans-Resource.html)

- `allocate` registers a release action and returns a `ReleaseKey`.
  `release key` runs it now, at most once. `unprotect key` removes it and hands
  the action back to the caller.
- Remaining actions run when `runResourceT` exits; cleanup failures are
  reported together with the original exception.
- The page does not state the order of cleanup.

Transfers: the key is the registration handle this investigation calls a
lease, with the same two operations.

### JNI local reference frames — read

Sources: [JNI design](https://docs.oracle.com/en/java/javase/21/docs/specs/jni/design.html),
[JNI functions](https://docs.oracle.com/en/java/javase/21/docs/specs/jni/functions.html)

- A local reference lives for one native call and is freed when the call
  returns. Native code may delete one earlier.
- The specification warns that a loop creating many local references can
  exhaust memory and recommends deleting each when no longer needed.
- `PushLocalFrame`/`PopLocalFrame` create and discard a nested frame;
  `PopLocalFrame` can carry one result into the outer frame.
- A global reference lives until explicitly deleted. Local references are not
  valid in other threads.

Transfers: scope-bound by default, explicit early release for loops, explicit
promotion for anything that must outlive the scope. Thirty years of JNI did not
find an automatic answer to the loop case either.

### Erlang ports — read

Source: [ports reference](https://github.com/erlang/otp/blob/master/system/doc/reference_manual/ports.md)

- The process that opens a port is its owner; the port terminates when the
  owner does. Ownership moves with `port_connect`.

Transfers: a resource bound to the unit of execution that opened it, with
explicit transfer. Does not transfer: process isolation.

### Structured concurrency — read

Source: N. J. Smith, [Notes on structured concurrency](https://vorpus.org/blog/notes-on-structured-concurrency-or-go-statement-considered-harmful/)

- A nursery block does not exit until every task started in it has exited,
  which is what makes block-scoped cleanup reliable: nothing can keep using a
  resource after the block that closes it.

Transfers: the principle. Ferret cannot make host goroutines finish, but it can
refuse registrations once the execution is settled, so that late work owns what
it acquires.

## Lexical constructs

### Lua 5.4 to-be-closed variables — read (C API: partly)

Source: [Lua 5.4 manual, §3.3.8](https://www.lua.org/manual/5.4/manual.html#3.3.8)

- Closed on every exit from the block: normal end, `break`, `goto`, `return`,
  error. Reverse declaration order.
- If a closing method fails, the remaining ones still run.
- A coroutine that yields and is never resumed never closes its pending
  variables; the manual points to finalizers or `coroutine.close`.

Transfers: Ferret already uses this model where the compiler can see both
ends, for `FOR` and `WAITFOR`. A lexical construct for host resources would be
a language change. The coroutine caveat is the general weakness of lexical
cleanup: it needs control to come back, so it needs a backstop.

### Java try-with-resources and `AutoCloseable` — read

Sources: [JLS §14.20.3](https://docs.oracle.com/javase/specs/jls/se21/html/jls-14.html#jls-14.20.3),
[`AutoCloseable`](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/lang/AutoCloseable.html)

- Resources close in reverse order of initialization; a failure to close one
  does not prevent closing the others; close failures are attached to the
  primary exception as suppressed.
- `AutoCloseable.close` is not required to be idempotent but implementers are
  strongly encouraged to make it so, and to mark the resource closed before
  throwing. `Closeable.close` must have no effect when repeated.

Transfers: the error policy, and idempotent close as the contract a runtime
asks of resource authors.

### Go `defer` and `io.Closer` — read

Source: [`io.Closer`](https://pkg.go.dev/io#Closer)

- The behaviour of `Close` after the first call is undefined unless an
  implementation documents otherwise.

Consequence: a runtime that may call `Close` on arbitrary closers must
guarantee at most one call itself, and must ask for idempotence wherever
module code can also close.

### C++ RAII — read

Source: [object lifetime and resource management](https://learn.microsoft.com/en-us/cpp/cpp/object-lifetime-and-resource-management-modern-cpp)

Release in a destructor that runs when the owning object leaves scope. It
depends on deterministic destruction, which Go values do not have.

## Finalization

### Go `runtime.AddCleanup` and `SetFinalizer` — partly

Source: [package runtime](https://pkg.go.dev/runtime#AddCleanup)

- A cleanup runs at some point after the object becomes unreachable, on a
  separate goroutine, with no ordering and no guarantee that it runs at all,
  including before exit.
- The documentation recommends `AddCleanup` over finalizers for new code and
  describes finalizers on file descriptors as a safety net.

Measured here: in an idle process nothing was released after 200 ms; under
allocation it took one collection
([experiments.md](experiments.md#gc-cleanup-latency)). Usable only as a leak
detector or last resort.

### Java finalization and `Cleaner` — partly

Sources: [`Object.finalize`](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/lang/Object.html),
[`Cleaner`](https://docs.oracle.com/en/java/javase/21/docs/api/java.base/java/lang/ref/Cleaner.html).
JEP 421 itself could not be fetched; the deprecation note in `Object.finalize`
was used instead.

- Finalization is deprecated for removal, citing security, performance and
  reliability problems; the recommended alternatives are explicit `close` with
  try-with-resources, or `Cleaner`.
- `Cleaner` gives no guarantee that an action runs, and an action that refers
  to its object never runs.

### .NET `Dispose` and `SafeHandle` — read

Sources: [implementing Dispose](https://learn.microsoft.com/en-us/dotnet/standard/garbage-collection/implementing-dispose),
[`SafeHandle`](https://learn.microsoft.com/en-us/dotnet/api/system.runtime.interopservices.safehandle)

- `Dispose` should be callable repeatedly without effect.
- `SafeHandle` exists as a finalization backstop and to prevent an operating
  system handle from being recycled while a native call still uses it.

Transfers: idempotence. Does not transfer: the recycling hazard, which belongs
to integer handles. Ferret values are Go pointers; the collector cannot reuse
one while something still refers to it.

### SQLite `sqlite3_close_v2` — read

Source: [closing a database connection](https://www.sqlite.org/c3ref/close.html)

`sqlite3_close` refuses while statements are open. `sqlite3_close_v2` exists
for garbage-collected languages where destructor order is arbitrary: the
connection becomes a zombie until its children are finalized.

Lesson: unordered cleanup pushes the ordering problem into every resource.
The `contrib` postgres module does the same thing by tracking its own
transactions. Reverse-order release removes the need.

## Ownership conventions at a native boundary

### Rust `Drop` and leak safety — read

Sources: [Nomicon, "Leaking"](https://doc.rust-lang.org/nomicon/leaking.html),
[`mem::forget`](https://doc.rust-lang.org/std/mem/fn.forget.html)

- Safe Rust does not guarantee that destructors run. APIs whose safety
  depended on a guard's destructor were removed or redesigned, the scoped
  thread guard being the best-known case.

Transfers: a guarantee should hang on a scope that the runtime closes, not on
a value that someone must not lose. And a lost registration may leak but must
never make anything unsafe.

### CPython owned and borrowed references — read

Source: [C API introduction](https://docs.python.org/3/c-api/intro.html#reference-count-details)

- Ownership belongs to references, not objects. Each API function documents
  whether it returns a new reference or a borrowed one, and a few steal one.
  It cannot be deduced from the types.
- Borrowed references are hazardous because unrelated code can release the
  object underneath them.

Transfers: at a native boundary the convention must be stated, because the
signature does not carry it. CPython needs the convention for memory and so
needs it on every call. Ferret needs it only for external resources, so the
convention can be one sentence: values are lent, obligations are registered.

### WebAssembly component model `own` and `borrow` — partly

Source: [component model explainer](https://github.com/WebAssembly/component-model/blob/main/design/mvp/Explainer.md)

- Resources cross component boundaries as integer handles into per-instance
  tables. An `own` handle carries the right to destroy; a `borrow` must be
  dropped before the call returns, enforced by trapping.

Transfers: borrow-by-default for arguments. Does not transfer: the tables,
which exist because components share no memory and do not trust each other.
Ferret host functions share the heap and are trusted.

### Deno resource table — read

Sources: [`ResourceTable`](https://docs.rs/deno_core/latest/deno_core/struct.ResourceTable.html),
[`Resource`](https://docs.rs/deno_core/latest/deno_core/trait.Resource.html)

- Resources live in a per-runtime table keyed by an integer id, described as
  the equivalent of file descriptors. `take` removes an entry without closing.

Transfers: a per-runtime registry with explicit removal. Does not transfer:
the integer ids, needed because JavaScript and Rust exchange numbers. Ferret
exchanges Go values.

### PHP resources — partly

Sources: [resources](https://www.php.net/manual/en/language.types.resource.php),
[persistent connections](https://www.php.net/manual/en/features.persistent-connections.php)

- A resource with no remaining references is freed automatically; persistent
  database links are the stated exception and survive the script.

Does not transfer: PHP can count references because it owns every value.
Ferret values are Go objects that Go code copies freely.

## Embedded interpreters in Go

| Runtime | What its documentation offers for external resources | Mark |
| --- | --- | --- |
| [goja](https://github.com/dop251/goja) | Nothing: the README describes value conversion and interruption, no release mechanism. | read |
| [gopher-lua](https://github.com/yuin/gopher-lua) | `collectgarbage` runs the Go collector; examples close the whole state with `defer L.Close()`. Whether userdata finalizers are supported could not be confirmed from the README. | read |
| Go [`database/sql`](https://pkg.go.dev/database/sql) | The pool owns connections; `Rows` and `Tx` are leases. `Rows.Close` is idempotent; a finished `Tx` answers every operation with `ErrTxDone`. | partly |

`database/sql` is the closest model for a provider with its own lifetime: the
long-lived thing is never handed out, and what is handed out refuses use once
returned.

## Ferret's own history

| Tree | Mechanism | Known gap |
| --- | --- | --- |
| v1 | One list per program run; any closer bound to a variable is appended; closed at the end in insertion order. | Closers never bound to a variable; duplicates closed twice. |
| v2 before March 2026 | None, apart from compiler-emitted close for iterators and streams. | Everything a host function returned. |
| v2 baseline | Per-frame tracking of register-held closers, plus encoder-time discovery. | See [problem.md](problem.md). |

## What the survey says

| Question | Answer across the survey |
| --- | --- |
| Who records an obligation? | The acquirer, explicitly: PostgreSQL, APR, ExitStack, DisposableStack, resourcet, JNI global references, Deno. |
| What bounds a lifetime? | A unit of work: query, pool, block, native call, process, runtime instance. |
| In what order? | Reverse, wherever an order is stated. |
| Early release? | Always explicit: forget, release key, delete local reference, iteration pool. |
| Outliving the scope? | Always explicit: `pop_all`, `move`, `unprotect`, global reference, `port_connect`. |
| Inference from values? | Only where the runtime owns value memory and counts references: PHP, CPython. |
| Finalizers? | Demoted to a backstop everywhere, deprecated in Java. |
| Close twice? | Idempotence is asked of resource authors in Java, .NET and `database/sql`. |

No system in the survey that embeds trusted native code in a garbage-collected
host tracks where values go.
