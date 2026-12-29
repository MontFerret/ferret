# Migration

> **Status: research.** This document describes how Ferret could move to one
> resource mechanism, what each path costs and what each risks. It implements
> nothing and decides nothing. The decisions are listed in
> [decisions.md](decisions.md).

## Where Ferret is

| State | Revision | What handles resources |
| --- | --- | --- |
| Released | `v2.0.0-alpha.64` | Register tracking and encoder discovery (layer 2 in [reconstruction.md](reconstruction.md#three-layers)) |
| Baseline of this research | `e11ab234`, ten commits later | The same |
| `main` | `6c656a22` | The same, still running every execution, plus a ledger that is built and not connected, plus a new parameter type on every host function |
| Modules in `contrib` | Pin `alpha.64` or `alpha.62` | Return closers and rely on the runtime to find them |

Two mechanisms exist on `main`, and one of them does the work. Every route
below ends with one.

## The destination

The independent assessment and the December work agree on the destination:

- a list per execution, filled where a resource is acquired;
- emptied in reverse order after the result is materialized;
- no inference from values, no discovery while encoding.

They differ in what surrounds the list.
[comparison.md](comparison.md#side-by-side) has the differences, and
[decisions.md](decisions.md#1-which-contract) asks which set Ferret wants.

Whatever is chosen, **one step changes behaviour for every existing module**:
the runtime stops finding closers on its own. A module that returns a closer
and does not register it will leak, silently. This step is the same on every
route, and it is where the risk is.

## Three routes

The routes are compared in
[reconstruction.md](reconstruction.md#reconstruction-or-refactoring). This
section gives the steps.

### Route A: reconstruct from the baseline

| Step | Change | Visible to modules | Measured |
| --- | --- | --- | --- |
| A0 | Start from `e11ab234` and take #1187. On `main` that is the reverse of the December code changes | No | #1187 applies to the baseline unchanged. The reverse of the December series applies to the tip of `main` without conflict; it was checked, not applied or tested |
| A1 | One set of closers per run, fed by the same inference (`P1`). Delete per-frame tracking, the alias tracker and deferred closers | No | Matrix 104 of 149; 3 of Ferret's tests change; 7% faster on Ferret's benchmarks |
| A2 | Add the scope, `runtime.Own`, `Lease`; keep inference and encoder discovery as a fallback (`PT`) | New API, nothing breaks | Matrix 112 with unmigrated modules, 132 with migrated ones; 4 tests change |
| A3 | Fixes that hold under any model (`RC`): a traversal releases the iterator it opened; a result registers an adopted closer once; the debugger closes its result | No | Measured on top of `P2`, not on `PT`: matrix 147 of 149, debugging sessions 82 of 83, no test of Ferret's changes beyond those of A5 |
| A4 | Migrate modules: one line at each acquisition site | Yes, per module | In `contrib`: at most 40 types with a `Close` method, against 203 host functions |
| A5 | Make inference opt-in, then remove it and encoder discovery (`P2`) | Unregistered closers leak | Matrix 147 of 149; 38 of Ferret's tests change, 36 of them fixtures that return a closer |

A1 and A2 can be one release. A1 alone is already an improvement with no API
change, which makes it a safe first step: it can ship while A2 to A5 are
still being discussed.

### Route B: keep the December contract, replace the mechanism

| Step | Change | Visible to modules | Measured |
| --- | --- | --- | --- |
| B1 | On `main`, replace layer 2 with the scope | No, if B2 lands with it | `P2m`: matrix 147 of 149, debugging sessions 82 of 83; 8% to 9% faster than `main` on executions that open nothing. A resource made through the December SDK is then left open (`M3`), because nothing registers it until B2 |
| B2 | Make the VM's call context register with the scope, so that `ctx.Adopt` and `sdk.Acquire` work under the engine | The December API starts to work | Not built |
| B3 | Decide which of budget, revocation and handle identity to keep, and remove the rest of the ledger | Depends | Not built |
| B4 | Migrate modules: every host function signature, then acquisition sites | Yes, every function | Not measured. In `contrib`: 203 signatures |
| B5 | Remove inference | Unregistered closers leak | As A5 |

B1 is steps A1 and A5 of route A applied to `main`. It needs the same
fallback as A2 if it is to ship before modules migrate, and it needs B2 in
the same change if anything already uses the December SDK: probe `M3` shows
such a resource left open after B1 alone.

### Route C: complete the December design

What this route contains is known here only from comments in the code. They
describe a single activation step: the VM issues call contexts that admit,
results take the ledger, loops and waits use the staged cursor and stream
handles, and layer 2 is removed. After it, an iterator that is not declared
is treated as a loan.

Four additions are suggested for this route. Each comes from a measurement
in this research, and the last applies to route B as well:

- **A fallback for modules that have not migrated.** `PT` shows that
  inference can stay on beside acquisition-site registration, that the two
  do not register the same closer twice, and what it costs (9% to 35% more
  bytes per run in the resource workloads while it is on).
- **An early release in the public API.** At this revision a module cannot
  release what it acquired before the execution ends (probe `MS8`), so a query
  that opens and finishes a thousand pages holds a thousand, and with a
  budget it fails.
- **A second look at the permit per host call.** The revision's own benchmark
  puts it at 35 ns and two allocations. One iteration of a loop around a
  host call that does nothing costs 66 ns on the same machine.
- **A call context that does not allocate.** `main` allocates one for every
  execution that calls a host function, which makes programs under 300 ns
  9% to 22% slower than on the baseline. `P2` hands host functions a wrapper
  too and allocates nothing more for it
  ([comparison.md](comparison.md#ferrets-own-benchmarks)).

## Incremental or replacement

Each route can be walked in small steps, and each has one step that cannot be
made small.

| | Incremental part | The part that is a switch |
| --- | --- | --- |
| Route A | A1, A2, A3 are invisible or additive. A4 is per module | A5: inference off. Softened by making it opt-in first |
| Route B | B1 with a fallback; B2 additive | B4 changes every signature in a module at once; B5 as A5 |
| Route C | The staged parts already landed without changing behaviour | The activation, as described in the comments |

A replacement in one change, on any route, would combine the signature
change or the scope with the removal of inference. Nothing measured here
argues for it: the incremental order costs one extra build to maintain for a
while (`PT`), and in exchange each step can be verified on its own.

## Modules

`contrib` is the only body of third-party-style modules that could be
examined. It was read, not changed.

| | Count in `contrib` | Route A | Routes B and C |
| --- | --- | --- | --- |
| Host functions with the baseline signature | 203 | Unchanged | Each changes its first parameter type |
| Types with a `Close` method | 40 | Those that are per-execution resources register where they are created | The same, through `sdk.Acquire` or `AcquireHost` |
| Iterables that open a cursor | Not counted | Register the cursor, or keep relying on the consumer to close it | Declare a fresh or borrowed cursor |

The signature change is mechanical and the compiler finds every site. The
registration is not: nothing tells an author that a function acquires. On
every route the cleanup matrix in
[experiments/matrix](experiments/matrix) can serve as a template for a
module's own test: open, run, assert that nothing is left open.

## Tests

| | Route A | Routes B and C |
| --- | --- | --- |
| Ferret's tests at the baseline | 38 fail on `P2`, and the same 38 on `RC`: 36 are fixtures that return a closer and pass with the fallback, 1 asserts an order of hooks and cleanup, 1 compares contexts by identity | Route B's first step, `P2m`, with no test adapted: 31 fail and two packages do not compile. Route C: not measured |
| Tests of layer 2's internals | Deleted with it: 2,031 lines in the prototype | Deleted at the activation |
| Tests added in December, 11,270 lines | Mostly not reusable: they test the ledger's interfaces. The behaviours they pin down for subscriptions, iteration and the debugger carry over | Kept |
| New tests needed | The scope has 462 lines in the prototype; a production change needs more, in particular for concurrency | The activation's own |

## Checks at each step

The same three checks apply to every step of every route. They are what this
research used.

1. **The cleanup matrix** on the engine, the low-level API and debugging
   sessions. A step must not turn a clean scenario into a failing one.
   `go run ./cmd/ownx1 matrix` in [experiments](experiments) runs it against
   any patch set.
2. **Ferret's own tests**, with every changed expectation listed and
   explained.
3. **Resource-free cost**: Ferret's own benchmarks against the previous step
   with an A/A run beside them. A step that makes executions without
   resources slower needs a reason.

## Risks

| Risk | Route | What limits it |
| --- | --- | --- |
| A module that does not register leaks without any error | All | The fallback during the transition; an optional leak diagnostic for tests; the matrix as a template |
| While inference is on, lent values are still closed | A, B | It is the baseline's behaviour; the step that removes inference ends it |
| Discarding reviewed, tested work | A | It is unreleased; the five behaviours worth keeping are small and listed |
| The prototype is not production code | A, B | It passed Ferret's test suite except for the listed tests, and the matrix; it has had no review and no use |
| Two mechanisms for longer | C | The activation ends it; until then every execution pays for layer 2 and gets its defects |
| A released interface that later changes | B, C | Decide on `CallContext` before the next tag |
| The old tracker is removed on `main` before the December API works | B | Land B1 and B2 together, or keep inference as a fallback until B2 |
| A traversal rule changes under a module | A | `RC` makes the conversions release a cursor they opened; `main` leaves an undeclared one open. Decide which, and say so in the contract |
| This research did not read the specification | All | The maintainers know what it requires |
