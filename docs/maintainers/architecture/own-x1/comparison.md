# Comparison with the contemporary implementation

> **Status: research.** This document was written after the independent
> assessment was committed and pushed (`51931d5d`). It is the first point at
> which this investigation looked at Ferret's current ownership work.

This document describes what `main` contains today, sets it beside the
independent proposal, measures both, and says where each is better. The
assessment documents are unchanged; where this comparison changes a
conclusion, [recommendation.md](recommendation.md#post-comparison) records it
in a section of its own.

## What was compared

| | |
| --- | --- |
| Baseline | `e11ab2346763e0e873b0bea35af2b45122571aee` (2026-12-04, `v2.0.0-alpha.64-10`), as in [baseline.md](baseline.md) |
| Contemporary | `6c656a22056df37da4103596ba31510b4801c0f6` (2026-12-11, `v2.0.0-alpha.64-20`), the tip of `main` when it was fetched on 2026-12-12 |
| Between them | Ten commits: nine of the ownership work, and one unrelated fix to JSON encoding of non-finite floats (#1187) |
| Tagged releases that contain the ownership work | None |

**Read:** the code, tests and code comments of the contemporary revision.

**Not read, at any point:** the ownership research and specification documents
under `docs/maintainers/architecture/`, pull request and issue discussions,
commit message bodies, and work in progress on other branches. Two of the ten
commits contain only such documents and were not opened.

The consequence is stated once here and applies to everything below: **intent
is inferred from code.** Comments in the contemporary revision refer to a
later step that they call the ownership activation ("Task 2.7e"). What that
step will contain is known here only from those comments.

## What `main` contains

The contemporary revision is an intermediate state. A new mechanism has been
built and tested beside the old one. The old one still runs every execution.

| | Lines of production code | Lines of test code |
| --- | --- | --- |
| The ownership work, baseline to `7ddea064` | +3,333 −853 in 241 files | +11,270 −1,391 |
| of which a new internal ledger, `pkg/internal/ownership` | +1,051 in 10 files | +1,697 |
| of which the runtime package: call context, cursor, stream and destination grants | +971 −73 | +2,733 |
| of which the standard library, almost all of it one changed parameter type | +387 −627 in 185 files | +1,324 −969 |
| of which the SDK: acquisition functions and a resource value | +364 −45 | +1,997 |
| of which the VM | +215 −64 | +1,341 |

Exported identifiers, counted from the syntax trees of both revisions:

| | Added | Existing signatures changed |
| --- | --- | --- |
| `pkg/runtime` | 61 | 12 |
| `pkg/sdk` and `pkg/sdk/sdktest` | 22 | 6 |
| Standard library functions | 0 | 190 |
| For comparison, prototype `P2` | 16 | 0 |

### What runs in production

| Change | Where | Effect |
| --- | --- | --- |
| Host functions receive `runtime.CallContext` instead of `context.Context` | `runtime.Function` and every function built on it | The interface adds `Adopt`. The VM passes a context whose `Adopt` always refuses |
| A subscription is released once however many values share it | `pkg/vm/internal/data/stream.go` | Fixes the double close in `I7` and `I8` |
| A closer that panics while a result closes becomes an error, and the rest still close | `pkg/vm/internal/mem/closer_set.go`, `pkg/internal/ownership/release.go` | Fixes `L3` |
| A debugging session closes its result if converting the final event fails | `pkg/debugger/session.go`, 3 lines | Fixes `P11` in debugging sessions |
| A producer can declare that the iterator it hands out is borrowed | `runtime.CursorProvider`, used by `FOR`, `runtime.ForEach`, the conversion helpers and SDK decoding | A declared loan is not closed by the consumer |
| `runtime.ForEach` releases the iterator it opened on every exit, including a panic. The conversion helpers release a cursor that its producer declared as fresh | `pkg/runtime/iterator.go`, `value_helpers.go`, `int.go`, `float.go` | Fixes a leak that the cleanup matrix did not look for (`OP3`, `OP11`). The conversions still leave a cursor open when its producer declares nothing (`OP9`) |
| Three standard library functions release a closable destination they created when filling it fails | `runtime.BuildCollection` | Rollback of a partly built collection |
| One identity rule for closers in the old tracker and the encoders | `pkg/internal/ownership/identity.go` | Replaces the baseline's `ResourceKey` computation |

The baseline's tracker still does the work. Per-frame owned resources, the
alias tracker, deferred closers and the 19 retire calls at container stores
are identical in both revisions. Three of its files changed: the identity
rule (`resource_key.go`), the panic-safe close (`closer_set.go`) and a switch
in the encoder context that a later step will use to turn discovery off.

### What is built and not yet connected

| Part | State |
| --- | --- |
| The ledger: `Owner`, `Permit`, `Reservation`, `Acquisition` | Used in production only for the private scope of a declared fresh cursor. No execution has one |
| `sdk.Acquire`, `sdk.AcquireHost`, `sdk.HostResource` | Exported. Under the engine they return `ErrOwnershipUnavailable` before the factory runs (probe `M1`) |
| `CallContext.Adopt` | Refuses under the engine (probe `M2`) |
| Issued call contexts, `pkg/internal/invocation` | Used by the test scope `sdktest.ManagedScope` and by the staged materializer |
| Result handoff and materializer, `pkg/internal/materialization` | No production caller |
| `CursorIterator`, `openStreamGroup`, `ManagedQueryable`, explicit encoder traversal | Comments name each as a target of the activation |

A module author who reads the SDK documentation today finds `AcquireHost`,
calls it, and gets an error in production. The package comment says so. It is
the expected state of a staged migration and it is the reason the cleanup
matrix below shows almost no change.

## The staged mechanism

Read from the code, the mechanism is this:

```text
account            a budget: at most N live acquisitions and reservations
 └─ owner scope    one per execution; holds a ledger
     ├─ ledger     acquisitions in the order they were accepted
     ├─ permit     admission for one host call; revoked when the call returns
     │   └─ reservation   one slot charged before a factory runs
     ├─ private scope     one per operation that opens a cursor, a stream or
     │                    a destination; settles on exit or publishes upward
     └─ handoff    moves the ledger to the result; the result drains it

acquisition        a handle with one release action, shared by every alias;
                   closes once; refuses a direct Close while an owner holds it
```

- **Registration happens where the resource is acquired.** `sdk.Acquire`
  reserves a slot, runs the module's factory, and commits what the factory
  returned. On failure it refunds the slot and releases what the factory
  produced.
- **Release is in reverse order of acceptance**, every entry, panics caught,
  errors joined (`Owner.Drain`).
- **The result takes the ledger** and releases it when it closes. Encoding
  runs under an invocation of the result's owner, so a value that acquires
  while it is encoded is accepted by the result.
- **Values carry no lifetime in the new mechanism.** Nothing in the ledger
  follows registers, frames, aliases or containers.

That is the model the independent assessment recommends:
a list per execution, filled at the acquisition site, emptied in reverse order
after the result is materialized. The two were arrived at separately. They
differ in what surrounds the list.

## Side by side

| Concern | Contemporary, staged | Independent proposal (`P2`) |
| --- | --- | --- |
| Lifetime model | One ledger per execution, handed to the result | One scope per execution, shared with the result |
| Who registers | The acquirer, through `sdk.Acquire`, `sdk.AcquireHost` or `ctx.Adopt` | The acquirer, through `runtime.Own` |
| How the acquirer reaches the execution | A typed capability: the call context is the permit | A context value: any context derived from the run's finds the scope |
| A context derived from the call context | Cannot acquire. A fresh cursor opened through it is refused (probe `MS11`) | Acquires like the original |
| After the host call returned | Refused, even while the execution runs (`MS5`) | Accepted until the execution settles, refused afterwards |
| After settlement | Refused; the factory does not run (`MS6`) | Refused with `ErrScopeClosed`; the caller releases |
| Order of acquisition and registration | Reserve, then acquire, then commit | Acquire, then register |
| Limit on live resources per execution | Yes, a budget fixed when the execution starts (`MS4`) | No |
| Early release by the module or the query | Not in the public API of this revision: closing the handle is refused while an owner holds it (`MS8`). The ledger has the operation internally | `Lease.Release` |
| Taking a resource back | Not found | `Lease.Forget` |
| The same resource registered twice | Recognised: the acquisition handle is the identity. A second owner is refused (`MS7`, `MS13`) | Not recognised: two registrations are two releases. A registration is created once, where the resource is |
| Direct `Close` by the module | Refused by the handle while owned, for resources created through the SDK (`MS8`) | Reaches the closer; the scope then closes it again (`C1`) |
| Iterators | The producer declares borrowed or fresh. A fresh cursor is owned by the operation that opened it and released on exit, or published to the execution | A closable iterator is released by whoever asked for it. Lending means handing out something without `Close` |
| A closer that fails or panics | Others still run; errors joined; a panic keeps its value and stack (`MS2`, `MS3`) | Others still run; errors joined; a panic becomes an error naming it |
| Cost on every host call | An issued permit: allocate, later revoke under a lock | None: the context is made once per run |
| Change to existing modules | Every host function: the first parameter type. Then every acquisition site | Every acquisition site |
| Transition for modules that do not change | The comments describe one switch, after which an undeclared closable iterator is a loan | A measured intermediate build that keeps inference as a fallback (`PT`) |
| Size of the mechanism | 1,051 lines of ledger, about 1,400 more around it | 308 lines; the patch removes more than it adds |

## Measurements

Three builds were measured again in one session for this document: `I0`, the
baseline; `I3`, the contemporary revision; and `P2`, the prototype of the
independent proposal, which is a patch against the baseline. The method is
that of [experiments.md](experiments.md#environment-and-method). Raw output
is in [experiments/results/contemporary](experiments/results/contemporary).
The matrix files of `I3` are from a second run later the same day, made after
its probes were renamed; every verdict is the same in both runs. Two more
builds were made for the added requirement and are reported in
[reconstruction.md](reconstruction.md).

### Cleanup matrix

Clean runs of 149, and of 83 in debugging sessions:

| Group | Runs | `I0` | `I3` | `P2` |
| --- | --- | --- | --- | --- |
| R: multiple references | 10 | 8 | 8 | 10 |
| N: nested in arrays and objects | 12 | 0 | 0 | 12 |
| F: returned from native functions | 12 | 4 | 4 | 12 |
| X: between execution contexts | 20 | 11 | 11 | 20 |
| G: retained by native code | 6 | 4 | 4 | 6 |
| E: escaping through results | 17 | 9 | 9 | 17 |
| H: host containers | 8 | 6 | 6 | 8 |
| I: iteration and streams | 22 | 16 | 20 | 22 |
| P: errors, cancellation, panics | 18 | 18 | 18 | 18 |
| C: reentrant and concurrent use | 8 | 2 | 2 | 6 |
| L: cleanup failures | 6 | 2 | 4 | 6 |
| V: providers | 6 | 0 | 0 | 6 |
| O: release order | 4 | 2 | 2 | 4 |
| **Total** | **149** | **82** | **88** | **147** |
| Debugging sessions | 83 | 49 | 53 | 81 |

- **Four scenarios change between the baseline and `main`, all for the
  better.** A subscription shared by several values is no longer closed twice
  (`I7`, `I8`). A closer that panics no longer stops the others (`L3`). A
  debugging session that fails on its last event closes its result (`P11`).
- **The other 61 failing runs are the baseline's, unchanged.** Resources
  stored in arrays and objects or behind host values are never released,
  values the host lent are closed, release order varies, and a cleanup error
  is lost when the run itself failed (`L2`).
- **`P2` fails `C1`** on both API levels, and `P11` in debugging sessions.

Raw: [`matrix-i0.txt`](experiments/results/contemporary/matrix-i0.txt),
[`matrix-i3.txt`](experiments/results/contemporary/matrix-i3.txt),
[`matrix-p2.txt`](experiments/results/contemporary/matrix-p2.txt) and the
`matrix-debug-*.txt` files beside them.

### Order, latency, retained heap, data races

| Measurement | `I0` | `I3` | `P2` |
| --- | --- | --- | --- |
| A parent and its child, 200 runs each on the engine and the low-level API: parent released first | 179 and 176 | 178 and 174 | 0 and 0 |
| Three independent resources: distinct release orders in 200 runs | 3 | 3 | 1 |
| Five opened in a loop: distinct release orders in 200 runs | 5 | 5 | 1 |
| 200 resources, the host call observes cancellation: last release after the deadline, median | 1.11 ms | 1.10 ms | 1.08 ms |
| One resource, the host call ignores cancellation for 150 ms | 116.7 ms | 116.7 ms | 116.8 ms |
| One resource, cancelled inside a scalar loop | 1.04 ms | 1.04 ms | 1.03 ms |
| Heap retained by a pooled VM after one run with 100,000 resources | 18.6 MB | 18.6 MB | None |
| The same for an engine and its sessions | 18.7 MB | 18.7 MB | None |
| Left open or closed twice, of 2.4 million opened | 0 | 0 | 0 |
| Data races reported while the cleanup matrix runs | 0 | 0 | 0 |

Cleanup latency does not separate the builds: it is set by when the VM
regains control, which no mechanism changes. The retention and race rows for
`I0` and `P2` are from the first commit's files; the others are from this
session.

### The December API, as far as it can be exercised

Under the engine (`M`), and in the test scope that the SDK ships,
`sdktest.ManagedScope` (`S`). The probes are in
[experiments/matrix/contemporary_test.go](experiments/matrix/contemporary_test.go).

| Probe | What was tried | Observed |
| --- | --- | --- |
| `M1` | Under the engine, a host function calls `sdk.AcquireHost` | Refused with `ErrOwnershipUnavailable`. The factory did not run |
| `M2` | Under the engine, a host function calls `ctx.Adopt` | Refused with `ErrOwnershipUnavailable` |
| `M3` | The same resource is then returned into a variable | Closed once, by the old tracker |
| `MS1` | Three acquisitions, then the scope closes | Released in reverse order |
| `MS2` | The second of three closers returns an error | The error is reported; all three are released |
| `MS3` | The second of three closers panics | Reported as `CleanupPanic`; all three are released |
| `MS4` | A third acquisition under a budget of two | `ErrAcquisitionLimit`. The factory did not run |
| `MS5` | An acquisition through a call context whose call has returned, scope still open | `ErrOwnershipUnavailable`. The factory did not run |
| `MS6` | An acquisition in a new call after the scope closed | Refused. The factory did not run |
| `MS7` | One managed resource adopted twice by the same scope | Accepted twice, closed once |
| `MS8` | The module closes an acquired resource through its handle while the scope is open | `ErrAcquisitionOwned`. The resource stays open until the scope closes, then closes once |
| `MS9` | A factory fails under a budget of one, then another acquisition | The slot is refunded; the next acquisition succeeds |
| `MS10` | A factory panics under a budget of one, then another acquisition | The panic reaches the caller; the slot is refunded |
| `MS11` | A fresh cursor opened through a context derived from the call context, then through the call context itself | Derived: `ErrOwnershipUnavailable`. Direct: accepted, published, released when the scope closes |
| `MS12` | Eight workers acquire concurrently and are joined before the call returns | Eight released, none twice |
| `MS13` | One managed resource adopted by two scopes; the second scope closes first | The second is refused with `ErrAcquisitionOwned`. Closed once, by the first |

Every probe behaves as the code comments say.

### Operations that open or borrow an iterator

These probes were added after reading `main`, which fixes a leak that the
cleanup matrix has no scenario for. They are in
[experiments/matrix/operation_test.go](experiments/matrix/operation_test.go).
"Declared" refers to the December `CursorProvider`; a build without it has no
such probe.

| Probe | Operation | `I0` | `I3` | `P2` |
| --- | --- | --- | --- | --- |
| `OP1` | `ForEach` over a cursor it opened, to the end | Closed once | Closed once | Closed once |
| `OP2` | `ForEach` whose callback returns an error | Closed once | Closed once | Closed once |
| `OP3` | `ForEach` whose callback panics | **Left open** | Closed once | **Left open** |
| `OP4` | `ForEach` over a cursor whose `Close` panics | The panic reaches the caller | An error is returned | The panic reaches the caller |
| `OP5` | `FOR` over an iterator the host keeps, handed out with its `Close` method | **Closed** | **Closed** | **Closed** |
| `OP6` | The same, handed out as a view without `Close` | Left open | Left open | Left open |
| `OP7` | As `OP5`, declared as borrowed | | Left open | |
| `OP8` | `ForEach` over the same, declared as borrowed | | Left open | |
| `OP9` | `ToList` over a cursor it opened | **Left open** | **Left open** | **Left open** |
| `OP11` | The same, declared as fresh | | Closed once | |
| `OP12` | `ForEach` over a cursor declared as fresh, whose callback panics | | Closed once | |
| `OP10` | One closer adopted twice by a live result, which then closes | Closed once | Closed once | **Closed twice** |
| `OP13` | `FOR` over a registered resource that is its own iterator | **Closed twice** | **Closed twice** | **Closed twice** |
| `OP14` | `TO_ARRAY` of the same | Closed once | Closed once | Closed once |
| `OP15` | `COUNT` of the same | **Closed twice** | **Closed twice** | **Closed twice** |
| `OP16` | As `OP13`, behind a handle whose `Close` goes through its registration | | | Closed once |

What they show:

- **`main` fixes `ForEach` for every producer** (`OP3`, `OP4`), and the
  conversions for a producer that declares its cursor as fresh (`OP11`). A
  producer that declares nothing is treated by the conversions as a lender, so
  its cursor is left open as before (`OP9`).
- **The prototype has a regression against the baseline** (`OP10`). The
  baseline's result recognises a closer it has already adopted. `P2`'s
  registers it again.
- **A resource that is its own iterator is closed twice on every build**
  (`OP13`, `OP15`): once by the traversal, once by the execution. A handle
  that closes through its registration is closed once (`OP16`).
- **Lending by declaration works** (`OP7`, `OP8`), and so does lending by
  handing out a view (`OP6`). Without either, every build closes what the
  host kept (`OP5`).

### Cost of the mechanisms

Each design's own benchmark of the same step, on the same machine. The
ledger's are the contemporary revision's, in `pkg/internal/ownership` and
`pkg/runtime`; the scope's are in [experiments/scope](experiments/scope) and
follow their shape. They do not measure the same work: the ledger's include
its budget and reservation, which the scope does not have.

| Step | Ledger, `I3` | Scope, `P2` |
| --- | --- | --- |
| Accept one resource into a new execution | 58 ns, 112 B, 2 allocations | 39 ns, 96 B, 1 allocation |
| Accept one and release it early, steady state | 100 ns, 104 B, 3 allocations | 35 ns, no allocation |
| Eight live at a time, all released early | 810 ns, 832 B, 24 allocations | 266 ns, no allocation |
| Release one early | 42 ns | 16 ns |
| Release 32 at the end of the execution | 1,081 ns, 34 ns each | 187 ns, 6 ns each |
| Hand the list to the result | 23 ns, 48 B, 1 allocation | Nothing: the result holds the scope |
| Admit one host call and revoke the admission when it returns | 35 ns, 72 B, 2 allocations | Nothing: the context is made once per run |

In production today neither column of the last row is paid on `main`: the VM
passes one call context per execution, which cannot acquire.

Raw: [`benchstat-ownership.txt`](experiments/results/contemporary/benchstat-ownership.txt),
[`benchstat-scope.txt`](experiments/results/contemporary/benchstat-scope.txt).

### Workloads

The workloads of [experiments.md](experiments.md#resource-free-executions),
10 interleaved rounds, the baseline measured twice per round. Geometric mean
of the change in time per run; in brackets, how many benchmarks differ
significantly.

| Workloads | Baseline against itself | `I3` against `I0` | `P2` against `I0` | `P2` against `I3` |
| --- | --- | --- | --- | --- |
| Open nothing, 0.2 to 2 ms, 20 | −0.4% (0) | **+1.7%** (8 slower, 0 faster) | **−9.0%** (17 faster, 0 slower) | −10.5% (18 faster) |
| A few instructions, 85 to 520 ns, 12 | +0.5% (0) | +1.6% (3 slower, 0 faster) | −1.3% (3 faster, 0 slower) | −2.8% (4 faster) |
| Open resources, 22 | −0.8% (2) | +1.8% (2 slower, 0 faster) | −28.5% (18 faster, 0 slower) | −29.8% (19 faster) |
| All 54 | −0.4% (2) | +1.7% (13 slower, 0 faster) | −16.0% (38 faster, 0 slower) | −17.4% (41 faster) |

- **`main` is slower than the baseline wherever it differs.** No workload got
  faster. The largest changes are a three-iteration loop, 482 to 518 ns
  (+7.4%); one host call, 132 to 141 ns (+6.5%); and 1,000 resources opened in
  a loop on the engine (+4.9%).
- **Per host call the difference is 1.4 ns** on the low-level API and 2.5 ns
  on the engine: 10,000 calls of a function that does nothing take 665 µs on
  the baseline and 679 µs on `main`.
- **`P2`'s gain over the baseline is the one reported before**: 9.0% here,
  9.3% in the first commit.
- **A second session agrees on the direction.** The run for
  [reconstruction.md](reconstruction.md#matched-measurements), with five
  builds, gave +1.2% for `main` over the 54 workloads: ten significantly
  slower, none faster.

Raw: [`benchstat-workloads.txt`](experiments/results/contemporary/benchstat-workloads.txt),
[`benchstat-workloads-aa.txt`](experiments/results/contemporary/benchstat-workloads-aa.txt).

### Ferret's own benchmarks

Seven interleaved rounds of the four benchmark packages. The 300 benchmarks
that exist on the baseline all exist on `main`. 275 of them run on `P2`, and
ten of those are set apart as in
[experiments.md](experiments.md#ferrets-own-benchmarks), because `P2` does not
do the work they measure; that leaves 265. The 29 benchmarks that exist only
on `main` are not in the comparison.

| | Baseline against itself | `I3` against `I0` | `P2` against `I0` | `P2` against `I3` |
| --- | --- | --- | --- | --- |
| Benchmarks compared | 300 | 300 | 265 | 265 |
| Geometric mean of the change | +0.8% | **+3.5%** | **−6.7%** | −9.9% |
| Significantly slower | 5 | 94 | 0 | 2 |
| Significantly faster | 0 | 3 | 187 | 209 |
| `test/benchmarks`, 190 | +0.6% | +4.2%, 78 slower | −8.2%, 165 faster | −11.9%, 183 faster |
| `pkg/vm`, 54; 42 on `P2` | +0.4% | +2.2%, 10 slower | −5.1%, 22 faster | −7.4%, 24 faster |
| `pkg/engine`, 44; 33 on `P2` | +1.4% | +0.9%, none significant | +0.1%, none significant | −0.7%, 2 faster |
| `pkg/engine/internal/session`, 12 | +1.6% | +7.9%, 6 slower | Not run: they measure encoder discovery | |
| Programs under 200 ns, 93 | +0.4% | +6.2%, 54 slower | −4.6%, 77 faster | −10.2%, 82 faster of 90 |

The first commit reported −7.2% for `P2` against the baseline on the same 265
benchmarks, from eight rounds.

A second session of eight rounds, run for
[reconstruction.md](reconstruction.md#matched-measurements) with five builds,
gave +4.7% for `I3`, with 151 benchmarks significantly slower and one faster,
and −6.2% for `P2`, with 171 faster and two slower. It was the quieter
session: the two series of the baseline differ on one benchmark there and on
five here. The table above and the one below are from the first session.

Where `main` is slower, and why as far as it was established:

| Benchmarks | Change | Cause |
| --- | --- | --- |
| Programs under 300 ns that call a host function: `FunctionCall`, `UdfCalls_HostBaseline`, `SuppressedHostCall`, the `Stdlib` calls; 34 | +10% to +19%; for example 146 to 172 ns | Read from the code and confirmed by the allocation counts: the VM allocates one call context, 16 bytes, in every execution that calls a host function. 65 benchmarks allocate exactly one object more, and these 34 are the short ones among them |
| Results that contain resources, through the session's encoders: `CodecAdoption/…/resources`, 6 | +5% to +23%; for example 45 to 56 µs | Not profiled. The changed code on this path is the encoders' traversal, which now asks each iterable for a declaration |
| A present event awaited once: `WaitForEventPresent` | +16%, 934 ns to 1.08 µs, 56 bytes more | The subscription's release handle, which is what fixes `I7` and `I8` |
| Straight-line programs without host calls or allocation: `CancellationSafepoint`, 6 | +11% to +16%; for example 1,024 instructions that load a constant, 2.5 to 2.9 ns each | Not established. That instruction was not changed. The interpreter loop is one function, and the December change adds a variable and a branch to it; an effect of code generation is likely and was not verified |
| User-defined function calls, about 20 | +1% to +3% | Not established; near the noise floor |

One caveat on the workloads above follows from the first row. `main` avoids
that allocation when the execution's context is `context.Background()`, and
the low-level workloads of this research run under exactly that context.
Ferret's own benchmarks use a test context. An embedder's request context
behaves like the latter, so for small programs the +10% to +19% is the more
representative figure, and the workload table understates the difference. In
the second session the same 34 programs are 9% to 22% slower.

The allocation is not inherent in wrapping the context. `P2` hands host
functions a wrapper as well and allocates no more than the baseline, because
the wrapper is part of an object that the run allocates anyway. Whether the
December call context can be placed the same way was not tried.

Raw: [`benchstat-ferret.txt`](experiments/results/contemporary/benchstat-ferret.txt),
[`benchstat-ferret-aa.txt`](experiments/results/contemporary/benchstat-ferret-aa.txt).
An eighth round was abandoned when other work loaded the machine;
[`bench-ferret-gate.txt`](experiments/results/contemporary/bench-ferret-gate.txt)
says what was kept.

### What the measurements do not show

- **The connected ledger.** No execution on `main` uses it, so its cost and
  its behaviour end to end are not in any table above. The mechanism
  benchmarks say what its steps cost in isolation.
- **A permit per host call in a real execution.** If the activation admits
  every host call the way the staged code does, each call gains about 35 ns
  and two allocations, against the 66 ns that one iteration of a loop around
  an empty host call costs today. Whether it will is not known here.
- **Anything about `contrib`.** Its modules were not built against either
  design.

## Where the contemporary implementation is better

These are advantages of the December work over the independent proposal.
Some are fixes the proposal lacks, some are guarantees it does not give.

- **It found a leak that this investigation did not look for.** An operation
  that opens an iterator for its own use has to let go of it. On the baseline
  `runtime.ForEach` does not when its callback panics. The cleanup matrix
  follows resources that host functions return; it has no scenario for an
  iterator that a helper opens. `main` fixes `ForEach` for every producer
  (`OP3`, `OP4`), and the conversions for producers that declare a fresh
  cursor (`OP11`).
- **It fixed the debugger.** The independent assessment recorded that a
  debugging session which fails while converting its last event never closes
  its result, and left it as a defect of the baseline. `main` fixes it in
  three lines (`P11`).
- **A resource created through the SDK cannot be closed twice.** The
  acquisition handle is the identity of the resource. Every alias closes
  through it, it closes once, and it refuses a direct close while an owner
  holds it (`MS7`, `MS8`, `MS13`). The proposal's one failing scenario,
  `C1`, is a module that closes its resource directly and is then closed
  again by the scope. The proposal avoids that only if the module's handle
  closes through its lease (`OP16`).
- **Lending is declared, not implied.** A producer says whether a traversal
  borrows its iterator or gets a fresh one. Under the proposal a lender must
  hand out something without a `Close` method, and nothing checks that it
  did (`OP5` to `OP8`).
- **It has the means to bound an execution.** The ledger enforces a budget on
  live resources before a factory runs (`MS4`), which would stop a query
  from opening an unbounded number of pages. No option of the engine or of a
  session sets a budget at this revision. The proposal has no limit.
- **Nothing can be added to an execution by a call that has returned.** The
  proposal accepts a registration from a worker that outlived its call, until
  the execution settles.
- **The failure path belongs to the SDK.** `sdk.Acquire` refunds, releases
  what a failing factory produced and reports. With `runtime.Own` the author
  writes the two lines that close the resource when registration is refused,
  and can forget them.
- **A panic in a closer keeps its value and its stack.** The proposal's error
  names the panic and nothing more.
- **It landed without changing behaviour for existing modules.** Between the
  baseline and `main` the cleanup matrix shows only improvements (`I7`, `I8`,
  `L3`, `P11`) and no scenario that got worse.
- **It is reviewed and tested production code.** About 11,300 lines of tests
  against the prototype's 462. The prototype's first version had two defects
  that only Ferret's own tests and benchmarks found.

## Where the independent proposal is better

- **It fixes the defects that users of `main` still have.** Resources stored
  in containers or behind host values are released, lent values are left
  alone, release order is fixed, and a pooled VM gives its memory back: 147
  of 149 scenario runs against 88. This compares a prototype with an
  intermediate state, not two finished designs; the staged ledger is built to
  fix the same defects once it is connected.
- **It is small.** 308 lines for the mechanism. The patch removes more than it
  adds (+508 −552) and leaves another 535 lines unused. The December work
  adds 3,333 lines of production code and has removed none of the old
  tracker yet.
- **It changes little of the public API.** 16 identifiers added and no
  existing signature changed, against 83 added and 208 changed.
- **A host call costs nothing more.** The context that carries the scope is
  made once per run. The staged design issues and revokes a permit for every
  host call: 35 ns and two allocations by the revision's own benchmark. That
  cost is not paid yet. What `main` pays today is one allocation per
  execution that calls a host function.
- **A module can release early, and take a resource back.** `Lease.Release`
  and `Lease.Forget`. Without the first, a query over a thousand pages holds
  a thousand pages; with a budget it fails instead.
- **A derived context still works.** A host function that wraps its context
  in a timeout and acquires through it reaches the scope. In the staged
  design that context has lost its authority (`MS11`), and the author has to
  carry the original beside it.
- **Modules change where they acquire, and nowhere else.** In `contrib` that
  is at most 40 types with a `Close` method, against 203 function signatures
  first.
- **Its transition was built and measured**: a fallback build (`PT`), each
  step checked against the cleanup matrix and against Ferret's own tests.
- **Its acquisition is cheaper.** Accepting a resource and releasing it early
  takes 35 ns and no allocation, against 100 ns and three; releasing 32 at
  the end takes 6 ns each, against 34. The two do not do the same work: the
  ledger's figures include its budget and reservation.
- **It is faster than `main` on executions that open nothing**: 10.5% in the
  workloads and 9.9% on Ferret's own benchmarks. Most of that is the removal
  of the old tracker, which `main` intends as well.

## Complexity that appears unnecessary

This section judges from the code and from the modules in `contrib`. It
cannot judge against the specification, which was not read. A part listed here
may answer a requirement that the code does not show.

- **A second mechanism beside the first.** Every execution on `main` pays for
  the baseline's tracking and gets its defects, while about 2,400 lines of
  replacement wait beside it. This is a property of the migration order, not
  of the design, but it is what `main` is today.
- **A type for authority.** `runtime.CallContext` changes the first parameter
  of every host function: 190 in the standard library, 18 in `runtime` and
  `sdk`, and 203 in `contrib` when it follows. Its one method refuses in
  production, and making the value costs one allocation in every execution
  that calls a host function. Three more parts exist because authority is
  tied to the type: a marker that survives in derived contexts, a refusal for
  operations that carry it (`MS11`), and a second entry point that takes the
  authority and the I/O context separately (`OpenScopedCursor`).
- **A budget.** An account, a reservation with a state machine of its own and
  a refund path enforce a limit on live resources and refuse before a factory
  runs. No option of the engine or of a session sets the limit at this
  revision: the only account in production has a capacity of one, for an
  operation that runs outside any execution. Nothing in `contrib` asks for
  one.
- **A permit per host call.** Each call under an owner is issued a permit and
  loses it on return: 35 ns and two allocations by the revision's own
  benchmark, on every call, whether it acquires or not. What it prevents is a
  registration by a worker that outlived its call.
- **Three families of declarations.** Cursors, subscriptions and destinations
  each have a provider interface, a grant type, constructors and a handle,
  and cursors have a forwarding rule for wrappers. They answer one question:
  is this lent or is it mine.
- **A managed variant of the query interface**, with three more default
  functions, for producers that acquire. A `Queryable` already receives a
  context.
- **A linked list for the ledger.** Each acceptance allocates a list node. A
  slice would not, and what is released early is usually the most recent
  entry.

## Mechanisms worth preserving

Whatever route is taken, these are worth keeping. None of them needs the
ledger.

| Mechanism | Why |
| --- | --- |
| The debugger closes its result on every path | Three lines; fixes `P11` |
| `ForEach` releases the iterator it opened when the callback panics | A leak on the baseline that this investigation did not look for |
| A subscription is released once | Fixes `I7`, `I8` |
| A closer's panic becomes an error that keeps the panic value and the stack | The prototype's error names the panic and loses the stack |
| `IsIteratorEOF` as the one test for exhaustion | The baseline's VM and conversions use a weaker test |
| The factory shape of `sdk.Acquire` | The failure path is written once, by the SDK, not by every author |
| `sdk.HostResource`: a value whose `Close` goes through its registration | Makes a second close impossible for resources created through it; this is the proposal's one failing scenario, `C1` |
| A test scope for module authors, `sdktest.ManagedScope` | A module can test its cleanup without an engine |
| The declaration of a borrowed cursor | The explicit form of lending. A convention does the same with less, and is easier to get wrong |
| The December tests of subscriptions, iteration and the debugger | They pin down behaviour that any mechanism must keep |

## What this changes in the independent assessment

The assessment documents are unchanged. Three of them end with a section
headed "Post-comparison" that records what follows:
[recommendation.md](recommendation.md#post-comparison),
[counterexamples.md](counterexamples.md#post-comparison) and
[experiments.md](experiments.md#post-comparison).

**Confirmed.**

- **The lifetime model.** Two derivations that did not know of each other
  arrived at a list per execution, filled where a resource is acquired and
  emptied in reverse order after the result is materialized. The December
  ledger tracks no values, and nothing in the contemporary code argues for
  tracking them.
- **The cost claims.** Measured again in the same session as `main`, `P2` is
  9.0% faster than the baseline on executions that open nothing and 6.7%
  faster on Ferret's own benchmarks, with no benchmark slower. `main` is
  slower than the baseline on both. A second session gave 9.5% and 6.2%, with
  two of 265 benchmarks slower.
- **The defects of the baseline.** `main` still has all of them except three,
  which the December work fixed: the subscription closed twice, the closer
  whose panic escaped, and the debugger's unclosed result.

**Changed.**

| Claim in the assessment | After the comparison |
| --- | --- |
| `P11` is a defect of the baseline's debugger that no build fixes | `main` fixes it in three lines. The recommendation adopts the fix |
| The cleanup matrix covers the ways a resource can leak | It had no scenario for an iterator that a helper opens for its own use. `ForEach` leaks it when its callback panics, and the conversions never release it (`OP3`, `OP9`). `P2` inherits both from the baseline |
| No build breaks a scenario that an earlier one passes | One case was found outside the matrix: a closer adopted twice by a live result is closed twice on `P2` and once on the baseline (`OP10`) |
| `C1`, a module that closes its registered resource directly, cannot be prevented | The December handle closes through its registration and refuses a direct close while owned (`MS8`). A handle over a lease that does the same is closed once (`OP16`) |
| A closer that panics becomes an error naming it | The December error keeps the panic value and the stack, which is better |
| The author writes the lines that release a resource when registration fails | A factory-shaped helper writes them once, which is better |

**New, and solved by no build.** A registered resource that is its own
iterator is closed twice by `FOR` and by `COUNT`: once by the traversal and
once by the execution (`OP13`, `OP15`). This holds on the baseline, on `main`
and on every prototype. A rule that leaves such an iterator to whoever holds
the resource fixes both probes. It was built and then withdrawn, because seven
of Ferret's own tests pin the opposite: a traversal closes a cursor that
returned itself. The second close is harmless for a closer that tolerates it
and does not happen for a handle that closes through its registration
(`OP16`).

**Not changed.** The recommendation. The comparison adds five small
behaviours to it and does not move it toward the ledger: no need for a
budget, for revocation per call or for a typed context was found in the code
or in the modules. That judgment was made without the specification, and
[decisions.md](decisions.md) leaves it to the maintainers.

## Confounders and limits

- **Intent is inferred from code.** The specification and the research
  behind the December work were not read. Where this document says a part
  appears unnecessary, it means that no need for it was found in the code.
- **`main` is an intermediate state.** The cleanup matrix compares two
  revisions, not two designs. The staged design could be exercised only
  through the test scope it ships and through its own benchmarks. How it
  behaves when connected to the VM is not known here.
- **One unrelated commit separates the revisions**, #1187, a fix to JSON
  encoding of non-finite floats. It is in `I3` and not in the baseline builds.
  It adds a check to the JSON encoder.
- **The benchmarks are not all the same code.** Benchmark sources that exist
  in both revisions differ only in the parameter type of their host
  functions. Benchmarks that exist only on `main` are excluded from
  like-for-like comparisons and reported separately.
- **The experiments needed an adapter** for the changed parameter type: one
  type alias, selected by a build tag. It adds no code to any measured path.
- **The two mechanism benchmarks measure different work.** The ledger's
  benchmarks include its budget and reservation; the scope's do not have
  them. The comparison shows what each design charges for an acquisition,
  not that one implementation of the same thing is faster.
- **One machine, shared with other work.** As before: interleaved rounds, the
  baseline measured twice per round, and a load gate that discards a block
  when the load average is too high.
