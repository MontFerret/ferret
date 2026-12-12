# What transfers to a Go-hosted register VM?

Primary sources checked on 2026-12-12. Mechanisms here are comparisons, not requirements. [The archive inventory](baseline.md) supplies the Ferret side of each analogy.

## Go foundations

- [Go GC guide, cleanups and finalizers](https://go.dev/doc/gc-guide) and [runtime.KeepAlive](https://pkg.go.dev/runtime#KeepAlive). Go already traces reachable objects. A closed wrapper may remain reachable through an idle register window. Conversely, an unreachable wrapper gives no deterministic release deadline. GC can queue callbacks without waiting for them. Use explicit release for externally scarce resources and KeepAlive for controlled heap experiments. A second collector would still miss the provider's rules.
- [Go specification on defer](https://go.dev/ref/spec#Defer_statements) and [io.Closer](https://pkg.go.dev/io#Closer). Deferring immediately after success works for operation-local I/O. Deferred calls unwind in reverse order at function exit. A defer placed in a Go loop can therefore keep every iteration's resource until return. A VM loop's exit and a Go function's exit differ too. The interface alone supplies no general promise for repeated close. Ownership and idempotence are independent questions.
- [context.CancelFunc](https://pkg.go.dev/context#CancelFunc). Cancellation signals intent without waiting for work to finish. A worker using a connection still needs a completion handshake or its own lease. An interrupted wait must release a successful subscription on its own exit path. A token cannot compel a blocked foreign callback to return.

## Four contrasting ways to end a lifetime

| Mechanism and primary reference | What it gives the owner | Limit in Ferret |
| --- | --- | --- |
| [Lua 5.4 generic for](https://www.lua.org/manual/5.4/manual.html#3.3.5) and [to-be-closed variables](https://www.lua.org/manual/5.4/manual.html#3.3.8) | A generic loop accepts a separate closing value. Control flow out of the block can trigger release even if a loop body fails. Keep a traversal's release action independent of the last item yielded. | This relies on VM knowledge of block exits. Suspended or abandoned coroutines complicate it. No FQL syntax or general destructors are required to test the traversal idea. |
| [Python contextlib.ExitStack](https://docs.python.org/3/library/contextlib.html#contextlib.ExitStack) and [pop_all](https://docs.python.org/3/library/contextlib.html#contextlib.ExitStack.pop_all) | A dynamic set of acquired resources can unwind in reverse order. A successful transaction can move all callbacks to another stack without invoking them. This is a useful rollback versus delivery distinction for R. | An all-or-nothing handoff also moves irrelevant callbacks. It cannot identify which page is still needed. Python exception suppression is a separate semantic choice. |
| [Rust Reference on drop scopes](https://doc.rust-lang.org/reference/destructors.html#drop-scopes) | Compiler-known exit scopes order destruction of initialized variables and temporaries. Recording which cleanup regions a jump leaves is a smaller transferable idea. | A Go interface assignment or shallow FQL array copy does not express Rust move semantics. A last-use proof would require restrictions on aliases, native retention and mutation absent here. |
| [SQLite close and close_v2](https://www.sqlite.org/c3ref/close.html) | A connection may reject shutdown while dependent work exists, or retire and delay final deallocation. Either makes the parent/child relation explicit. | SQLite knows its dependent statements and handles. A browser client may share its transport with other executions or external Go consumers. The provider must expose or enforce the dependency. |

## Row lifetime is separate from cursor lifetime

Go's [database/sql Rows.Close](https://pkg.go.dev/database/sql#Rows.Close) specifies idempotence and automatic close after the last result set is exhausted. [RawBytes](https://pkg.go.dev/database/sql#RawBytes) can nevertheless expire on the next read or scan. [Scan](https://pkg.go.dev/database/sql#Rows.Scan) offers a copying alternative. Keeping the cursor alive cannot extend an overwritten buffer.

For a Ferret loop that appends several rows to a dataset, require the provider to yield stable values, or make the adapter detach volatile data while it is valid. Copying the outer collection does not guarantee either. A lazy result can adopt a stricter row validity rule only if its consumers know and obey it. The archive's ordinary FQL values carry no such annotation.
