# Baseline: Ferret before comprehensive ownership

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined.

This document records which revision the investigation studied, why, and how
Ferret executes a query at that revision, with the facts that later documents
rely on. Paths and line numbers refer to the baseline commit.

## The revision

| | |
| --- | --- |
| Baseline | `e11ab2346763e0e873b0bea35af2b45122571aee` (2026-12-04, "Support independent benchmark baselines for hosted runner cohorts", #1130) |
| Why this one | It is the parent of the first commit of the ownership series on `main`. The series is linear and contiguous from there, so the baseline is the last tree that contains no comprehensive lifecycle management. |
| What it lacks | No `pkg/internal/ownership`, no `resource-ownership*` documents. |
| What it has | An older, deliberately narrow cleanup layer added in March 2026 (#890, `6c1d44bd`). Its package comment says it covers direct register-held closers only and is not a universal lifetime manager (`pkg/vm/internal/mem/doc.go:1-22`). |

The narrow layer is treated here as one more existing decision to question, not
as a given. Two older trees were read for history only:

- `5f387ebc` (2026-03-11), the commit before the narrow layer. The v2 VM had no
  resource tracking at all: `Run` returned a bare value, registers were written
  directly, and the only cleanup was the compiler-emitted `OpClose` for
  iterators and streams.
- `origin/v1` (`6b4e740c`). Ferret v1 kept one flat list of closers per program
  run: every value bound to a variable that implemented `io.Closer` was
  appended, and the list was closed when the program ended
  (`pkg/runtime/core/scope.go`). Values that were never bound to a variable
  were not tracked, and a closer bound twice was closed twice.

So Ferret has already lived with three answers: a run-scoped list fed by type
inference (v1), nothing (early v2), and per-frame value tracking (the
baseline).

## How a query runs

```text
source ─▶ parser ─▶ compiler ─▶ bytecode.Program ─▶ VM ─▶ runtime.Value ─▶ encoder ─▶ bytes
                                                    │
                                 host functions ◀───┘ (Go, receive context + values)
```

Embedding layers, outermost first:

| Layer | Lifetime | Holds |
| --- | --- | --- |
| `Engine` | process or service | modules, codecs, host services, hooks |
| `Plan` | one compiled query | program, a pool of VMs |
| `Session` | one or more runs | parameters, session-scoped host services |
| run | one `Session.Run` | a VM borrowed from the pool, a live `vm.Result` |
| `Output` | until consumed | encoded bytes and errors |

### Values

`runtime.Value` is `fmt.Stringer` + `Hashable` + `Copy()`
(`pkg/runtime/value.go:9-14`). Every value is an ordinary Go heap object:
scalars, `*runtime.Array`, `*runtime.Object`, VM-internal containers such as
`data.FastObject`, and any Go type a host function chooses to return.
Capabilities are optional interfaces discovered by type assertion: iteration,
observation (`Observable`/`Stream`), querying, dispatch.

Memory is managed entirely by the Go garbage collector. Nothing in the language
or the runtime frees a value, and no FQL construct observes when a value dies.

The one lifetime-related interface is `runtime.Resource`: `io.Closer` plus
`ResourceID() uint64` (`pkg/runtime/resource.go:9-12`).

### Host functions

A host function is `func(ctx context.Context, args ...Value) (Value, error)`,
with fixed-arity variants (`pkg/runtime/function.go:10-28`). The signature says
nothing about ownership: a returned value may be freshly acquired, one of the
arguments, a shared singleton, or a view of something else. The VM cannot tell
these apart.

Host code is unrestricted Go. It can start goroutines, keep values in package
variables, and wrap values in types of its own.

### The VM

The VM is a register machine. Each user-defined function call gets a register
window and a frame; closures capture variables through cells. Host calls run on
the VM's goroutine and block it.

At the baseline every register write goes through one of four helpers
(`pkg/vm/state.go:739-909`):

| Helper | Used for | Ownership effect |
| --- | --- | --- |
| `writeProducedRegister` | host call results, iterators, streams, query results, collectors | the frame owns the value if it is a closer |
| `writeBorrowedRegister` | everything else that is not a copy | none; may release what was overwritten |
| `copyRegister` | `OpMoveTracked` | one more alias of an owned value |
| `clearRegister` | scope exit | one alias fewer |

Supporting state per frame: `OwnedResources` (a map), `AliasTracker` (alias
counts), and a run-level `DeferredClosers` set (`pkg/vm/state.go:38-40`).
Identity is a `ResourceKey`: the `ResourceID` if the value has one, otherwise
the closer itself when its dynamic type is comparable, checked by reflection
(`pkg/vm/internal/mem/resource_key.go:66-98`).

What the layer does with a tracked value:

- **Overwritten or cleared with no alias left**: moved to the deferred set
  (`state.go:557-563`). It is not closed.
- **Stored into a container** (19 call sites in `pkg/vm/vm.go`): ownership is
  *retired*, meaning the VM forgets the value (`state.go:568-576`).
- **Returned from a user-defined function**: ownership moves to the caller
  (`state.go:495-536`); arguments of calls are re-extracted and re-aliased
  (`pkg/vm/call_udf.go:100-170`).
- **Closed by `OpClose`**: released and closed immediately
  (`pkg/vm/vm.go:1433-1456`). The compiler emits `OpClose` at five places, all
  lexical: the end of a `FOR … IN` loop, `WAITFOR EVENT` streams, and one
  member-expression iterator (`pkg/compiler/internal/core/loop.go:166` and
  others).
- **Run ends in failure**: everything owned or deferred is closed
  (`state.go:79-100`). The cleanup error is discarded (`state.go:75-77`).
- **Run succeeds**: everything owned or deferred moves into the `vm.Result`
  and is closed by `Result.Close` (`state.go:106-137`,
  `pkg/vm/result.go:134-146`), in insertion order.

Two consequences matter later. During a successful run nothing is ever closed
early except by `OpClose`. And a plain `OpMove` bypasses the helpers
(`vm.go:591`), as do `OpLoadNone`, `OpLoadBool` and `OpLoadZero`, so alias
counts are a best effort.

### Results and encoding

`VM.Run` returns a `*vm.Result` holding the root value and the closers adopted
at run end. The embedder of the low-level API reads the live root and then
calls `Result.Close`.

The public API never hands out a live value. `Session.Run` executes, runs the
after-run hooks, encodes the result and closes it before returning
(`pkg/engine/session.go:69-131`,
`pkg/engine/internal/session/execution.go:57-65`):

```text
BeforeRun hooks ─▶ VM run ─▶ AfterRun hooks ─▶ encode ─▶ Result.Close ─▶ Output (bytes)
```

Because a result can carry resources the VM retired or never saw, the encoder
looks for them: while encoding, it reports every value it visits to an adopter
that walks concrete `*runtime.Array` and `*runtime.Object` values and adds any
closer it finds to the result (`pkg/engine/internal/session/output_resources.go:11-77`,
`pkg/encoding/json/encoder.go:34-106`).

Encoding uses the caller's original context, not the one a before-run hook may
have substituted (`pkg/engine/session.go:126-128`).

### Debugging sessions

A third way into the VM, beside `Session.Run` and `VM.Run`.
`Engine.CompileDebug` compiles without optimization
(`pkg/engine/engine_compile.go:28-32`), and `Plan.NewDebugSession` returns a
`debugger.Session` that its caller starts, steps and continues.

- The VM runs a debugging execution through an entry of its own. It keeps the
  machine's state between stops and re-enters the interpreter on every step
  (`pkg/vm/debug.go:384`). An ordinary run enters at `pkg/vm/vm.go:162-171`.
- When the query ends, the session encodes the result, closes it and then
  runs the after-run hooks (`pkg/debugger/session_lifecycle.go:167-173`).
  `Session.Run` runs the hooks before it encodes. The close is not deferred,
  so a panic while encoding skips it.
- Closing a session that is stopped in the middle of a query terminates the
  execution and releases what the run tracked.

### Cancellation, errors and panics

- The VM checks the context at loop back-edges, calls, `OpClose` and return.
  A host function that is blocked is not interrupted; it must observe the
  context itself.
- Errors can be handled inside the query (`ON ERROR`, `?`, retry). Handling an
  error does not release what the failed expression acquired.
- A host panic is converted to an error by default, or re-raised after cleanup
  under the propagate policy (`pkg/vm/vm.go:86-112`).

### Engine and session services

Host services with engine or session lifetime (the filesystem root, the network
client) are managed by an explicit registry: `Own(name, close)` or
`Borrow(name)`, closed in reverse order, rejecting registrations after close
(`pkg/engine/internal/resource/manager.go`). This is explicit registration with
a scope, applied one level above query execution.

## Where external resources come from

In the Ferret repository itself, no standard-library function returns a handle
to an external resource. File and HTTP helpers open, use and close inside one
call. Every closable *value* the core creates is VM-internal: iterator
wrappers, event streams, in-memory sorters and collectors.

External resources enter through modules and embedder host functions. The
sibling `contrib` repository (read at `cc618db`, whose modules pin Ferret
`alpha.62`–`alpha.64`, the baseline API) shows what real modules do:

| Module | Resource | How its lifetime is handled |
| --- | --- | --- |
| `web/html` | browser page, documents, elements | `DOCUMENT()` returns the page value directly and relies on the VM noticing that it is a closer. `Close` is idempotent. Under a managed browser policy the driver owns the page and `Close` only invalidates the handle. |
| `db/postgres`, `db/sqlite` | connection, transaction | `OPEN` and `BEGIN` return closer values. Queries may also call `CLOSE`, `COMMIT` or `ROLLBACK` themselves; closing twice is documented as harmless. The connection keeps its own set of open transactions and rolls them back when it closes, because nothing guarantees that the transaction closes first. |
| `ai/llm` | provider session | The module builds its own per-run scope: a before-run hook installs it in the context, functions register sessions with it, an after-run hook closes it. |
| `document/xlsx` | workbook | Direct closer value plus an explicit close function for queries. |
| `document/pdf`, `db/redis` | document, client | Direct closer values. |

Four different lifetime strategies coexist, and one module wrote the run scope
that the runtime does not provide.

## Contracts versus implementation choices

| Contract (changing it breaks users) | Implementation choice (free to change) |
| --- | --- |
| FQL has no construct that frees a value or observes its death | How the VM stores and copies values |
| A host function receives a context and values and returns a value and an error | Whether the VM inspects the returned value |
| The public API returns encoded output, never live values | When, between run end and `Run` returning, cleanup happens |
| `VM.Run` returns a result the caller must close | What the result holds internally |
| Iterators and streams opened by `FOR` and `WAITFOR` are closed when the construct ends | That this is done by `OpClose` |
| Hooks run before and after each run | The per-frame ownership bookkeeping |
| Not stated anywhere: what happens to a closer a host function returns | The whole of the narrow layer |

The last row is the gap. The baseline closes some returned closers and not
others, by rules that are documented only in a package comment inside the VM.
