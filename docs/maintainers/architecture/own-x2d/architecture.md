# Architecture

The candidate is one small context type and one ledger. It combines the
compact execution context of the Fable OWN.X2c study
([`83f60f7c`](https://github.com/MontFerret/ferret/tree/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c))
with the stronger lifecycle semantics of the Astra OWN.X2c study
([`28b435d2`](https://github.com/MontFerret/ferret/tree/28b435d20e949083ca788b8cbdfd6c7b8ae15e5c/docs/maintainers/architecture/own-x2c)).
Neither prototype is reused as code. The protocol is
[`experiments/own`](experiments/own), which depends on the standard library
only. The integration is [`experiments/patches/b4.patch`](experiments/patches/b4.patch)
against the baseline `e11ab234`.

## One authority type

```go
type authority struct {
    parent context.Context            // the Go parent
    up     *authority                 // enclosing authority, nil for a root
    acct   atomic.Pointer[account]    // roots only, created by the first reservation
    set    atomic.Pointer[privateSet] // scopes only, created by the first reservation
    state  atomic.Uint32              // idle, used, sealed
    meta   uint32                     // kind and limit
}
```

It is 48 bytes and plays four roles.

| Role | Created by | Ends at | Acquisitions made through it |
| --- | --- | --- | --- |
| Execution | `vm.Run`, once per run | Success handoff or failure abort | Published to the execution |
| Scope | A consumer around one traversal, construction or temporary operation | `End` or `Commit` | Private to that operation |
| Conversion | `Result.ConversionContext`, once per result | The returned `end` function | Published to the result |
| Standalone | `sdk.Standalone` | The returned dispose function | Published to the caller-owned account |

The authority is a standard `context.Context`. Deadlines, cancellation, causes,
`AfterFunc` and values behave as on the parent: `Deadline`, `Done` and `Err`
forward to it, and `Value` answers one private key before forwarding. The
three forwarding methods are written out and not promoted from an embedded
interface, which measured five times slower per call
([performance](performance.md#attribution)). No signature, capability
interface, registration form or runtime method set changes
([API oracle](experiments/evidence/apidiff.txt)).

## Where authority begins and ends

`vm.Run` begins the execution inside itself and passes the execution context to
every native function and capability method, in the parameter they already
have. The engine path and direct VM use are therefore both managed, with no
change to either caller. The context a host function receives is no longer
identical to the caller's context. One baseline fixture depends on that
identity ([qualification](qualification.md#baseline-regression-suites)).

```text
vm.Run(ctx, env)
  ctx, exec := own.Begin(ctx)          one 48-byte allocation
  root, err := run(ctx, env)           natives and capabilities receive ctx
  failure or panic:  exec.Abort()      seal, wait, release everything
  success:           exec.HandoffInto(&result.own)
                                       seal, wait, end private work,
                                       move publications and policy to the result
```

A sealed authority never admits again. A context retained from one execution
cannot acquire against a later execution of the same VM, because each run has
its own authority object and the retained one is sealed.

## One ledger

An account is created by the first reservation of a root and holds every
charge of that execution, result or standalone owner. An execution that
acquires nothing never has one.

| Record | Size | Created | Holds |
| --- | --- | --- | --- |
| `account` | 128 B | First reservation of a root | Limit, published duties, private sets, pending count |
| `privateSet` | 64 B | First reservation through a scope | That scope's unpublished duties and pending count |
| `grant` | 56 B, a 64 B allocation | Each accepted duty | The release action and list links |

A release action is an explicit `func() error` supplied by the producer. It is
stored in the grant's one interface slot without a second allocation. The
type of the resource view is irrelevant, and nothing is inferred from it.

## Acquisition

`sdk.Acquire(ctx, open)` runs in three steps.

1. **Admit and reserve.** Find the innermost authority in `ctx`. Refuse with
   `ErrUnmanaged` when there is none. Walk the authority chain and refuse with
   `ErrExpired` when any authority is sealed, and with the cancellation cause
   when any authority's own parent context or the caller's context is done.
   Refuse with `ErrResourceLimit` when the account is full. Otherwise charge
   one slot and count one pending action. The factory has not run.
2. **Open.** Run `open` outside every lock.
3. **Commit or roll back.** Recheck cancellation, then the seal under the lock. On
   success link the grant to the innermost authority's custodian. Otherwise run
   the release action as a rollback. The slot and the pending count return
   only after the rollback returns.

Checking each enclosing authority's own parent is what closes review finding
F2. A context derived with `context.WithoutCancel` still carries the authority
chain, and the chain's parents are not affected by the derivation.

## Private scopes

`own.Scope` is a value type that holds one authority. A consumer embeds it in
state it already allocates, or allocates it alone. `Open(ctx)` returns the
scope context. `End` releases what was acquired through it. `Commit` promotes
those duties to the enclosing authority instead.

A scope has one state word. `End` on a scope that was never used is one
compare-and-swap from idle to sealed. The first reservation through the scope
performs the competing compare-and-swap from idle to used, under the account
lock. Exactly one of the two wins, so an `End` that took the fast path cannot
have missed a reservation, and a reservation that lost is refused as expired
before its factory runs. This closes a window in the OWN.X2c reference scope,
whose end could return while a reservation was still binding.

Attribution is by context only. A producer acquires privately exactly when it
uses the context the consumer gave it. An acquisition made concurrently
elsewhere in the execution uses a different context and cannot be captured.
[Scopes](scopes.md) covers the representations and their costs.

## Settlement barrier

Every admitted action is counted as pending on its account and on its
custodian set until it has fully completed: an in-flight factory, a rollback
after a lost commit, an early `Grant.Release`, the end of a nested scope. A
terminal seals first, so nothing new is admitted, then waits, then releases.

| Terminal | Waits for | Then |
| --- | --- | --- |
| `Scope.End`, `Scope.Commit` | Pending actions of the scope and of scopes nested in it | Ends nested scopes, then releases or promotes its own duties |
| Execution handoff | Every pending action of the account | Ends remaining private scopes, moves publications to the result |
| Execution abort, result close, standalone dispose | Every pending action of the account | Ends private scopes, then releases publications |

Private work ends before publications, newest scope first. Within one
lifetime duties are released in the reverse of the order in which they entered
it. A duty that `Publish` or `Commit` moved enters the enclosing lifetime at
that moment, not when it was first accepted. Before each release the drain waits again, so a dependent action that is still
running finishes before the resource it depends on is released. Each release
action is claimed under the lock, runs outside it, is attempted exactly once
and has its panic isolated. There is no dependency graph. The barrier and the
ordering are the whole mechanism.

## Result

`vm.Result` embeds the 24-byte `own.Result` by value. The handoff copies the execution's
policy word into it, so a result knows its admission limit even when the
execution acquired nothing and allocated no account. A later conversion
admits against that inherited policy and never reads a mutable default or the
VM, which may already be running something else. Conversion authority is
one-shot. Results are independent and close in any order.

## What the VM itself keeps

The VM keeps one thing of its own: a stack of the scoped traversals that are
currently open, each with the instruction that opened it and its frame depth.
A loop that ends normally pops its entry. A caught failure ends the entries
opened inside the protected range of the current frame. A protected unwind
ends the entries of the frames it pops. An uncaught failure needs no stack
walk, because the abort ends every private scope. Traversals of Ferret-owned
values have no scope and no entry: the runtime's arrays, objects and ranges,
and what the VM builds itself for object literals, loop results, `SORT` and
`COLLECT`.

This replaces the legacy tracker's per-register bookkeeping for the one fact
the VM must know about a private lifetime, namely which ones a non-local exit
left behind.

## What the candidate removes

| Removed from the baseline | Replaced by |
| --- | --- |
| `mem.OwnedResources`, `mem.AliasTracker`, `mem.DeferredClosers` | The ledger |
| Register write discipline, alias counting, sink retirement at 13 opcodes, tracked moves | Nothing. Registers hold plain values |
| Ownership save, restore and transfer across UDF frames and tail calls | The traversal guard stack |
| Result adoption of tracked and deferred closers | Handoff |
| Closing a cursor or destination because it implements `io.Closer`, in `OpClose`, `runtime.ForEach`, SDK decode, `REVERSE`, `MERGE`, `SHUFFLE` | The producer's registered release action. `OpClose` still closes the VM's own stream wrappers, by concrete type |

Non-test source in `pkg/runtime`, `pkg/sdk`, `pkg/stdlib`, `pkg/vm` and
`pkg/internal` changes by +760 and −998 lines. The protocol package adds 1,659
lines, of which the research switches and counters are about 130.

## What the candidate does not build

The prototype is bounded to the context architecture and the private lifetime
problem. Stream subscriptions, collectors and sorters, engine output and
materialization, the debugger and benchmark-result mode still use their
baseline code, which in the candidate build no longer has a tracker behind
it. A debug run does not begin an execution at all. The codec iterator and
`Result.AdoptValue` still close by type.
[Qualification](qualification.md#limitations) lists the consequences.
