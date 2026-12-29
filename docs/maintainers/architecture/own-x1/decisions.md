# Decisions for the maintainers

> **Status: research.** Nothing here has been decided. Each entry states a
> question, the options, what this investigation found, and what it would
> choose and why. The choice in every case is the maintainers'.

The entries are ordered by how much depends on them. The first three decide
most of the rest, and they are cheapest to take before a release contains the
December interfaces.

## 1. Which contract

**Question.** What does Ferret promise about resources that a host function
acquires?

| Option | Promise |
| --- | --- |
| Minimal | What is registered where it is acquired is released once, in reverse order, after the result is materialized, on every exit path. Nothing else is tracked |
| Extended | The same, and: a limit on live resources per execution, enforced before a factory runs; no admission after a host call has returned; one identity per resource across aliases and owners; producers declare whether an iterator or subscription is borrowed |

**Found.** Both are feasible. The minimal contract is what
[recommendation.md](recommendation.md) proposes and prototype `P2`
implements. The extended contract is what the December ledger implements
([comparison.md](comparison.md#the-staged-mechanism)). No code in Ferret or
in `contrib` was found that depends on the extensions. The extensions account
for most of the ledger's size and for a cost on every host call.

**This investigation would choose** the minimal contract, and add an
extension when a use for it appears. It did not read the specification, which
may state a requirement that the code does not show.

## 2. Which route

**Question.** How does Ferret get from two mechanisms to one?

| Option | In short |
| --- | --- |
| A. Reconstruct from `e11ab234` | Branch from the baseline, build the scope there, carry over five small December fixes |
| B. Keep the December contract, replace the mechanism | Stay on `main`, put the scope behind the December interfaces, remove the ledger or most of it |
| C. Complete the December design | Stay on `main`, connect the ledger, remove the old tracker |

**Found.** [reconstruction.md](reconstruction.md#reconstruction-or-refactoring)
compares them and [migration.md](migration.md#three-routes) gives the steps.
Route A was measured end to end. Route B was measured for its first step.
Route C cannot be measured at this revision because the step that connects
the ledger does not exist yet. Routes A and B end in nearly the same code;
they differ in whether the December interfaces stay and in their history.
Route A reaches `main` as a forward change: the reverse of the December code
applies to its tip without conflict.

**This investigation would choose** A if decision 1 is "minimal" and decision
3 is "context value"; B if decision 1 is "minimal" and decision 3 is "typed";
C if decision 1 is "extended".

## 3. How a host function reaches its execution

**Question.** Is the authority to register carried by the type of the context
or by a value in it?

| Option | Consequence |
| --- | --- |
| Typed: `runtime.CallContext` with `Adopt`, as on `main` | Every host function changes its first parameter: 190 in the standard library, done; 203 in `contrib`, not done. A context derived with `context.WithTimeout` can no longer acquire |
| Value: `runtime.Own(ctx, closer)` finds the scope in any context derived from the run's | No signature changes. Authority is not visible in a signature |

**Found.** The typed form costs one mechanical change per function. It need
not cost anything at run time. As built on `main` it allocates once per
execution that calls a host function, which makes programs under 300 ns 9% to
22% slower than on the baseline
([comparison.md](comparison.md#ferrets-own-benchmarks)). Its benefit is a
compile-time statement. On `main` today the method it adds always refuses. No
release contains it.

**This investigation would choose** the value form, because the change it
avoids touches every module and the guarantee it gives up has no measured
effect. If the typed form is kept, deciding so before the next tag avoids a
second breaking change.

## 4. How modules that do not change keep working

**Question.** Is there a period in which the runtime still finds closers by
inference?

| Option | Consequence |
| --- | --- |
| A fallback, then opt-in, then removal | One more build to maintain for a while. While it is on, lent values are still closed, as today |
| One switch | Every module must be ready on the same day; one that is not leaks silently |

**Found.** The fallback was built (`PT`) and measured: 112 of 149 scenario
runs clean with unmigrated modules, 132 with migrated ones, 147 after
removal. It costs 9% to 35% more bytes per run in resource-heavy workloads
while it is on.

**This investigation would choose** the fallback, on any route.

## 5. Early release

**Question.** Can a module or a query release a resource before the
execution ends?

**Found.** Without it, a query that visits a thousand pages holds a thousand
until it ends. The proposal has `Lease.Release`. The December public API has
no equivalent at this revision: closing an acquired handle is refused while
its owner holds it (probe `MS8`); the ledger has the operation internally.

**This investigation would choose** to offer it on every route. Automatic
release at the end of a loop iteration or a block is not recommended:
[alternatives.md](alternatives.md) explains why nothing sound can do it
without the module's knowledge.

## 6. Lending

**Question.** How does a producer say that an iterator or subscription it
hands out is not the consumer's to close?

| Option | Consequence |
| --- | --- |
| Convention: hand out a view that has no `Close` | No new interface. Easy to get wrong without noticing |
| Declaration: `CursorProvider`, as on `main` | Explicit. Two interfaces and a forwarding rule for wrappers |
| A marker on values during the transition | Stops the fallback's inference from closing a lent value. Not prototyped |

**Found.** On every build a `FOR` loop closes a host iterator that is handed
out with its `Close` method and leaves a view alone (probes `OP5`, `OP6`).
With the December declaration it leaves the original alone as well (`OP7`,
`OP8`).

**This investigation has no strong preference.** The declaration is the more
careful design; the convention is free. If the declaration is kept, it does
not need the ledger.

## 7. Fixes that do not depend on any of the above

Each of these is a defect on the baseline. The table says whether `main`
still has it.

| Defect | On `main` | In `P2` |
| --- | --- | --- |
| A resource stored in an array or object, or behind a host value, is never released | Present | Fixed |
| A value the host only lent is closed | Present | Fixed once inference is off |
| Release order differs from run to run | Present | Fixed |
| A pooled VM keeps the capacity of its largest run | Present | Fixed |
| A subscription shared by several values is closed twice | Fixed | Fixed |
| A closer that panics while a result closes escapes and stops the others | Fixed | Fixed |
| A debugging session that fails on its last event leaves its result open | Fixed | Missing; in `RC` |
| `ForEach` leaves the iterator it opened unreleased when its callback panics | Fixed | Missing; in `RC` |
| The conversions never release an iterator they opened | Fixed for producers that declare a fresh cursor | Missing; in `RC` for every cursor that is not the source itself |
| A cleanup error is dropped when the run itself failed | Present | Fixed |
| A registered resource that is its own iterator is closed twice by `FOR` and `COUNT` | Present | Present, also in `RC` |

One defect is the prototype's own: a closer adopted twice by a live result is
closed twice on `P2`, and once on the baseline and on `main`. `RC` fixes it.

**This investigation would choose** to keep the fixes that `main` has on any
route, and notes that the first four rows are the reason for the whole
exercise: they are what users of `main` still get.

## 8. Smaller questions

| Question | Found | Would choose |
| --- | --- | --- |
| A budget on live resources | Not needed by anything examined, and no option of the engine or a session sets one on `main`. A counter in the scope gives a limit; refusal before a factory runs needs a reservation call | Leave out until asked for; then an engine or session option |
| Whether a conversion closes a cursor whose producer declares nothing | `main` treats it as a loan and leaves it open. `RC` closes it unless it is the source itself. Ferret's tests pass with either | The maintainers know which modules exist; this research has no preference beyond having one rule |
| Who closes a cursor that returned itself from `Iterate` | The traversal does, on every build, and seven of Ferret's tests pin it. If the same object is also registered it is closed again at settlement | Keep the rule; say in the contract that such a resource needs a `Close` that tolerates a second call, or a handle that closes through its registration |
| Names: `Own`, `Lease`, `Scope` | The prototype's | The maintainers' |
| Registration after the host call returned | The ledger refuses it; the scope accepts it until settlement and refuses afterwards, without a race | Accept: it is what a worker needs, and settlement stays safe |
| `vm.Result.AdoptValue`, `AdoptCloser` | Used by embedders of the low-level API | Keep; they register with the result |
| `runtime.Resource` and `ResourceID` | Needed only by inference | Keep the type; stop requiring the ID when inference goes |
| The context a host function receives | Under the proposal it wraps the caller's; values, deadline and cancellation are preserved, identity is not. One of Ferret's tests compares identity. `main` wraps it as well, and allocates the wrapper once per execution that calls a host function | Document it |
| A factory-shaped helper, `Acquire(ctx, func() (T, error))` | The December SDK has it; it handles the failure path for the author | Offer it on any route |
| A handle type in the SDK that closes through its registration | The December `HostResource` does this; it makes a second `Close` impossible for resources created through it | Offer it on any route |
| A leak diagnostic for tests | `runtime.AddCleanup` reports an unregistered closer when the collector finds it: 194 ns and 3 allocations per resource | Optional, off by default, for tests only |
| Syntax in FQL for scoped resources | Not needed by anything examined | Not now |
| What a stopped debugging session passes to values it inspects | The debugger caller's context, not the execution's. A value that acquires when it is read finds no scope there. The baseline does not track such an acquisition either | Pass a context that carries the execution's scope. Not prototyped |
| The VM's benchmark-only mode | Reuses one result and therefore one scope | Leave as is; it is a testing option |

## 9. About this research itself

| Question | Note |
| --- | --- |
| Is the specification to be reconciled with this research? | This research did not read it, by design. Someone who knows both should check the tables in [reconstruction.md](reconstruction.md#the-december-changes-one-by-one) against it |
| Should hosted benchmarks be run? | All measurements here are from one shared machine. No hosted run was started. The finding that `main` is slower than the baseline on executions that open nothing is the one most worth confirming there: two sessions gave 1.2% and 1.7% on the workloads, and 3.5% and 4.7% on Ferret's own benchmarks |
| Should `contrib` be migrated on a branch as a trial? | It was read, not changed. A trial migration of one module with a browser and one with a database would test the contract better than any fixture here |
| Should this directory be linked from the maintainer index? | It is not. No file outside this directory was changed |
| Does any of this interfere with work in progress? | Branches other than `main` were not examined, so this research cannot say |
