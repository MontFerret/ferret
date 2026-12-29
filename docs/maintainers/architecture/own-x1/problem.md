# The actual problem

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined.

This document derives, from the code and from measurements, what Ferret
actually has to manage. Scenario identifiers such as `N3` refer to the cleanup
matrix in [experiments.md](experiments.md).

## Memory is not part of the problem

Every Ferret value is a Go heap object ([baseline.md](baseline.md#values)).
The Go collector reclaims all of them, including cyclic containers, with no
help from the runtime. No value needs an owner for memory safety or for
reclamation, and nothing in FQL can observe when a value dies.

"Ownership" in Ferret can therefore mean only one thing: **who is responsible
for calling `Close` on something that holds an external resource, and when.**

The collector cannot take over that job. In an idle process, 200 ms after 1000
objects with attached cleanups became unreachable, none had been released; they
were released only when something else forced or caused a collection
([experiments.md](experiments.md#gc-cleanup-latency)). A browser tab or a
database connection cannot wait for unrelated allocation.

## What needs releasing

| | Kind | Examples | Acquired by | Needed until | Evidence |
| --- | --- | --- | --- | --- | --- |
| T1 | Call-local | file descriptor of `WRITE`, HTTP response body | host function | the call returns | `pkg/stdlib/io/fs/write.go:84`, `pkg/net/http/helpers.go:87` |
| T2 | Construct-local | iterator of a `FOR`, stream of a `WAITFOR` | the VM | the construct ends | compiler `OpClose` sites, `pkg/compiler/internal/core/loop.go:166` |
| T3 | Run-local handle | browser page, database connection, LLM session, workbook | host function, returned as a value | the run's result is settled | `contrib` modules, [baseline.md](baseline.md#where-external-resources-come-from) |
| T4 | Derived handle | element of a page, transaction of a connection | host function, from a T3 handle | no later than its parent | postgres `Connection` tracks its transactions |
| T5 | Lent by the host | a value passed as `@param`, a provider singleton, a pooled connection | embedder or module | after the run | scenarios `X6`–`X9`, `V1`–`V3` |
| T6 | Engine or session service | filesystem root, network client | engine | engine or session close | `pkg/engine/internal/resource/manager.go` |
| T7 | VM internals | register windows, pooled VMs, in-memory sorters | VM | the run | memory only |
| T8 | Output | encoded bytes | engine | the caller drops it | memory only |

Only three rows need a mechanism in the query runtime:

- **T1** is solved by `defer` inside the host function.
- **T6** is already solved by an explicit registry.
- **T7** and **T8** are memory.
- **T5** needs the runtime to do *nothing*.
- **T2, T3 and T4** are the problem.

T2 is fully visible to the VM: it performs the acquisition itself and the
compiler knows where the construct ends. T3 and T4 are acquired inside opaque
Go code and reach the VM only as a return value.

## "Until the result is settled"

A T3 handle is needed for longer than the statement that created it, and for
longer than the VM run:

```fql
LET page = DOCUMENT(@url)
RETURN ELEMENTS(page, "a")        // elements are views of the page
```

The elements are encoded after the VM has finished. Encoding reads from the
page. The page must stay open until the output exists. The same holds for any
value that reads lazily from its source (`E5`, `E6`).

Two consequences:

- No rule based on "the variable is dead" or "the frame returned" may close a
  handle. The runtime cannot know which later values depend on it.
- The natural release point is after materialization, not after the VM run.
  A hook that runs before encoding is too early, and one that runs at session
  close is too late for a reused session.

## Where lifetime is decided

```text
          acquisition                       release points
               │
host fn ───────┤                 construct end   (T2, known to the compiler)
               │                 explicit        (the query or the module asks)
               ▼                 result settled  (after encoding, every exit path)
        value flows anywhere     session close   (T6)
   registers, containers,        engine close    (T6)
   host values, the result
```

Exactly one party knows that a new obligation exists: the code that performed
the acquisition. Everything downstream sees only a value.

## What the value cannot tell the runtime

The baseline infers obligations from values: a closer that a host function
returns is assumed to be new and owned by the run. Measured on the baseline,
that inference is wrong in both directions.

**It misses obligations** (leaks), whenever the closer is not itself the
returned value or does not stay in a register:

| Situation | Scenarios | Why |
| --- | --- | --- |
| Stored in an array or object that is not returned | `R3`, `N1`–`N4` | container stores retire ownership (`pkg/vm/state.go:568-576`) |
| Flows through `SORT` or `COLLECT … INTO` | `N5`, `N6` | same, inside VM collections |
| Host function returns a container or an object holding it | `F2`, `F3` | only the outer value is inspected |
| Host function returns an opaque wrapper | `F4` | nothing to inspect |
| Host function returns a value together with an error | `F6` | the value is dropped |
| Returned inside an object literal | `E3`, `E4` | the VM's object type encodes itself through `MarshalJSON`, bypassing the encoder's discovery (`pkg/vm/internal/data/fast_object_runtime.go:14-16`) |

**It invents obligations** (closing what the run does not own), whenever a
closer the host lent comes back as a function result:

| Situation | Scenarios |
| --- | --- |
| A host-owned parameter passed through any function, including `FIRST([@res])` | `X7`, `X8`, `H4` |
| A host-owned parameter returned as the result | `X9` |
| A provider handing out its long-lived handle | `V1`–`V3` |
| A nested run forwarding a value it borrowed from the outer run | `X5` (the outer run then fails on a closed resource) |

These are not bugs in the bookkeeping. `IDENT(x)` and `OPEN()` have the same
signature and return the same kind of value. No amount of tracking after the
call can recover a fact that only the callee had.

## What the baseline's bookkeeping buys

The narrow layer tracks which frame owns each closer, counts register aliases,
transfers ownership on call and return, and retires it on container stores.
Follow any tracked closer to its end and it lands in the same place: the
run-level deferred set, closed when the run ends
(`pkg/vm/state.go:557-563`, `:106-137`). Nothing is closed earlier, except by
the compiler's `OpClose`.

- A resource local to a user-defined function stays open after the function
  returns (`X1`: two calls, peak of two open).
- A resource opened in a loop body stays open after the iteration
  (`I11`: five iterations, five open).
- A resource opened by an expression whose error the query handled stays open
  (`P5`).

So the per-frame and per-alias distinctions have no effect on *when* anything
is released. Their only observable effect is on *whether* it is released, and
there the effect is negative: retiring on container stores is what produces the
leaks above. A prototype that replaces all of it with one run-level list
passes Ferret's own test suite except for three tests that assert the old
release order or the retire rule; the white-box tests of the removed internals
no longer compile and were set aside
([experiments.md](experiments.md#ferrets-own-tests)).

## What can be guaranteed, and by whom

**Enforceable by the runtime**, whatever host code does:

- Everything that was *registered* with an execution is released when the
  execution is settled: on success, error, cancellation, host panic and
  encoding failure.
- The runtime releases a registration at most once.
- Release order is defined.
- A failing or panicking `Close` does not stop the others, and its failure is
  reported.
- A registration that arrives after the execution was settled is refused.
- Whatever the VM acquires itself (T2) is released when its construct ends.

**Only by API contract**, because the facts live in host code:

- That an acquirer registers what it acquires.
- That a handle refuses use after it was closed.
- That `Close` tolerates a second call, or that the module closes only through
  its registration.
- That host-owned values are not registered.
- That a blocking host function observes cancellation.

**Impossible under unrestricted Go interop**:

- Deciding from a returned value whether it is new or lent.
- Finding a resource inside an opaque host value.
- Preventing native code from keeping a value, or from using it on another
  goroutine after the run (`G1`, `G2`). The runtime can make the *resource*
  refuse; it cannot take the pointer back.
- Interrupting a host call that ignores its context. Cleanup then waits for it:
  about 120 ms after the deadline for a 150 ms call
  ([experiments.md](experiments.md#cleanup-latency)).
- Guaranteeing exactly one `Close` call when module code also calls `Close`
  directly (`C1`).
- Determining the last use of a value that may sit in containers and host
  values. Any automatic early release would close pages that pending result
  values still read from.

## Requirements

Correctness:

| | Requirement |
| --- | --- |
| R1 | Every resource a run acquired is released once its result is settled, on every exit path. |
| R2 | Nothing is released while the run or materialization may still use it. |
| R3 | The runtime never releases what the run does not own. |
| R4 | The runtime releases each obligation at most once. |
| R5 | Cleanup failures are reported; one failing closer does not prevent the others. |
| R6 | Release order is deterministic, and a derived resource is released before its parent. |
| R7 | A run that acquires nothing pays nothing measurable. |
| R8 | Safe when sessions run in parallel and when host goroutines register. |

Conveniences, worth having only if they cost little:

| | Convenience |
| --- | --- |
| V1 | Release one resource before the run ends, to bound the peak in loops. |
| V2 | Move a resource out of the run, to a longer-lived owner. |
| V3 | Keep working for modules that return a bare closer and register nothing. |
| V4 | Tell a module author what leaked and where it was acquired. |

## Requirements that are too broad

None of the following is needed to meet R1–R8, and each costs something on
every execution or every contributor:

- Knowing where a value is: registers, aliases, frames, containers.
- Transferring ownership on call, return or tail call.
- Discovering resources inside containers, at run time or at encoding time.
- Counting references.
- Any ownership concept for memory.

The problem is narrower than the word "ownership" suggests. Ferret needs:

1. a place where the acquirer records "release this when the execution is
   settled";
2. a guarantee that the place is emptied once, in a defined order, on every
   exit path, after materialization;
3. a way to release one entry early or to take it back.

It does not need to know where values go.
