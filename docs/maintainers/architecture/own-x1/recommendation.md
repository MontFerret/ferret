# Recommendation

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined. Sections added
> after the comparison are marked "Post-comparison".

Every choice here is a recommendation to the maintainer, not a decision. The
names (`Own`, `Lease`, `Scope`) are the prototype's and are placeholders.

## The answer

Ferret does not need an ownership system. It needs a **cleanup list per
execution**:

1. Whoever acquires an external resource records it with the execution.
2. The execution releases everything recorded, in reverse order, once its
   result has been materialized, on every exit path.
3. A recorded entry can be released early or taken back by whoever holds its
   registration.

Values carry no lifetime. The VM does not track where they go.

This is candidate A1 in [alternatives.md](alternatives.md), combined with what
Ferret already has for the two cases where other information is available:
compiler-emitted release for the VM's own iterators and streams, and the
engine and session registry for long-lived services.

## Lifetime model

Every releasable thing has exactly one owner, and there are three kinds of
owner:

| Owner | Owns | Released | Mechanism |
| --- | --- | --- | --- |
| Engine, plan or session | Services that outlive executions: pools, browsers, clients | When the engine, plan or session closes, reverse order | Exists: close hooks for modules (`pkg/module/hooks.go`), and a registry for the engine's own services (`pkg/engine/internal/resource`) |
| Execution | What was acquired for one run | After the result is materialized, reverse order | The scope proposed here |
| Host | Anything the embedder or a module created on its own account | Never by Ferret | None needed |

A value that stands for a resource is a handle. It is an ordinary Go value,
kept alive by the collector for as long as anything refers to it. It is useful
while its resource is open and must fail cleanly afterwards.

```text
Session.Run
 ├─ before-run hooks
 ├─ VM run ──────────────────── scope open ─────────────────┐
 │    host calls        Own · Release · Forget              │
 │    FOR, WAITFOR      the VM registers and releases       │
 ├─ after-run hooks                                         │
 ├─ encode the result   handles still valid                 │
 ├─ close the result ── scope settles: reverse order, all, ─┘
 │                      errors joined
 └─ return the output (bytes)
```

On the low-level API the last three steps belong to the caller: `vm.Run`
returns a live result, and `Result.Close` settles the scope.

## Abstractions

One type with three operations, and a registration handle with two:

```go
package runtime

// Own records closer as an obligation of the execution that ctx belongs to.
// Ownership moves to the execution only on success. On error the caller
// still owns closer.
func Own(ctx context.Context, closer io.Closer) (Lease, error)

// Lease is one registration. The zero value does nothing.
type Lease struct{ /* scope, slot, sequence: 16 bytes, no allocation */ }

// Release closes the resource now. It closes at most once, however often it
// is called and whether or not the execution has settled.
func (Lease) Release() error

// Forget removes the registration without closing and reports whether the
// caller now owns the resource.
func (Lease) Forget() bool

var (
    ErrNoScope     error // ctx does not belong to an execution
    ErrScopeClosed error // the execution has settled
)
```

Inside the runtime:

```go
type Scope struct {
    list   atomic.Pointer[scopeList] // nil until the first registration
    closed atomic.Bool
}

type scopeList struct {
    mu      sync.Mutex
    entries []entry // registration order
}

func (s *Scope) Own(io.Closer) (Lease, error)
func (s *Scope) Close() error // reverse order, every entry, errors joined, once
```

The scope is two words, and the list behind it is allocated by the first
registration. An execution that registers nothing therefore pays no
allocation and no lock: settlement sets `closed` and finds no list. The order
of those two steps matters. A registration publishes the list and then reads
`closed`; settlement sets `closed` and then reads the list. Whichever comes
second sees the first, so a registration is either refused or released, never
missed. [experiments.md](experiments.md#cost-per-execution) has the
measurements that led to this shape.

The prototype's version is 308 lines including comments
([`patches/p2-core.patch`](experiments/patches/p2-core.patch)).

The scope type is exported together with a function that puts one into a
context. A module's unit test, or any code that calls a host function outside
a run, creates a scope, passes the context and closes the scope. Inside a run
nobody does: the VM installs it.

Optional conveniences, none required:

- A wrapper that registers a function's return value, for functions whose only
  acquisition is what they return.
- A checked handle type that refuses use after release, so module authors do
  not write the closed flag themselves.
- `Own` variants that close on failure, to shorten the caller.

## VM integration

Five places. Nothing else in the VM or the encoders refers to lifetimes.

```go
// 1. Run start: the context handed to host functions carries the scope.
//    Host calls are unchanged; a function may call runtime.Own(ctx, c).
//    The context and the scope are fields of the result object, which a
//    run allocates anyway.
run := &result.run
run.Context = ctx

// 2. The VM acquires an iterator or a stream for FOR or WAITFOR.
if c, ok := iterator.(io.Closer); ok {
    lease, _ = run.scope.Own(c)
}

// 3. The construct ends: the compiler-emitted close instruction.
err = lease.Release()

// 4. Run end.
if failed {
    return nil, join(runErr, run.scope.Close())
}
result.scope = &run.scope                   // Result.Close settles it

// 5. Materialization: the encoder's context carries the same scope, so a
//    value that acquires while it is read registers with this execution.
content, err := encode(result.Context(ctx), result.Root())
```

Step 1 has to happen on every way into the VM. The debugger starts its runs
through a separate entry, and the first prototype missed it: host functions
were refused registration in every debugging session, and no test on the
other two paths noticed. See
[experiments.md](experiments.md#debugging-sessions).

What the VM stops doing: tracking closers in registers, counting aliases,
transferring ownership on call and return, retiring ownership at 19 container
store sites, and discovering closers while encoding.

The engine needs no change in structure: it already closes the result after
materialization on every path (`pkg/engine/session.go:104-131`).

## Contract for native functions

| Rule | Why |
| --- | --- |
| Register what you acquire, before you return. If `Own` fails, release it yourself and return the error. | Only the acquirer knows. |
| Arguments are lent. Do not close them. | The runtime cannot tell a lent value from a new one, so nobody guesses. |
| A function whose purpose is to release does it through the registration. | One path to `Close` means one call. |
| A handle refuses use after release, and tolerates a second `Close`. | Go code can keep any pointer; only the handle can say no. |
| Long-lived things belong to the engine or session. Register the return of a lease, never the provider. | Otherwise one execution closes what others use. |
| To pass a resource to an owner that outlives the execution, `Forget` it first. | Transfer is explicit in both directions. |
| Bound your own cleanup, and do not use the run's context for it. | It may already be cancelled. |
| From a goroutine, expect `ErrScopeClosed` and release yourself. | The execution may have settled. |

A typical module function:

```go
func open(ctx context.Context, dsn runtime.Value) (runtime.Value, error) {
    conn, err := driver.Open(ctx, dsn.String())
    if err != nil {
        return runtime.None, err
    }

    lease, err := runtime.Own(ctx, conn)
    if err != nil {
        return runtime.None, errors.Join(err, conn.Close())
    }

    return &Connection{conn: conn, lease: lease}, nil
}

// CLOSE(conn) in FQL.
func closeConn(_ context.Context, arg runtime.Value) (runtime.Value, error) {
    return runtime.None, arg.(*Connection).lease.Release()
}
```

## Creation and cleanup

| Event | Effect |
| --- | --- |
| `Own` succeeds | The execution owns the closer. It will be closed exactly once by the runtime. |
| `Own` fails | Nothing changes. The caller owns the closer. |
| The function then returns an error | The registration stands; the closer is released at settlement, or at once if the function released it. |
| `Lease.Release` | Closed now; the entry is gone. |
| `Lease.Forget` | The entry is gone; the caller owns the closer. |
| Value copied, stored, captured, returned, dropped | Nothing. |
| Construct that the VM opened ends | The VM releases its registration. |
| Settlement | Every remaining entry is closed, last registered first. |
| `Own` after settlement | `ErrScopeClosed`. |

## Result lifetime

| API | Live values are valid | Settlement |
| --- | --- | --- |
| `Session.Run` | During the run and while the output is encoded | Before `Run` returns |
| `vm.Run` | From `Run` until `Result.Close` | `Result.Close` |

A resource may be anywhere in the result: at the root, inside containers,
behind an opaque host value, or not in it at all. It makes no difference.

A value may also acquire only when it is read, for example a lazy list that
opens one resource per element while it is encoded. It registers through the
context the reader passes in. The engine passes a context that carries the
scope; an embedder reading a live result does the same with
`Result.Context(ctx)`.

## Errors, cancellation and panics

| Exit | Scope | The caller receives |
| --- | --- | --- |
| Success | Settled after encoding | Output, and the cleanup error if there is one |
| Encoding fails | Settled | Encoding error |
| Run fails | Settled before `Run` returns | Run error, joined with cleanup errors |
| Error handled inside the query | Stays open | Whatever the query goes on to produce |
| Context cancelled or expired | Settled when the VM regains control | Context error, joined with cleanup errors |
| Host function panics | Settled | An error, or the panic, by the existing policy |
| A closer fails | The others still run | Joined error |
| A closer panics | The others still run | An error naming the panic |

Cleanup errors are joined to the run error only when there are any, so that
existing error comparisons keep working.

## Walkthroughs

### A page and values derived from it

```fql
LET page = DOCUMENT(@url)
RETURN ELEMENTS(page, "a")
```

1. The run starts with an empty scope.
2. `DOCUMENT` opens a tab and registers it. Scope: `[page]`.
3. `ELEMENTS` returns handles that read from the page. If they hold remote
   references of their own they register too; otherwise nothing changes.
4. The run ends. The scope moves into the result. Nothing is released.
5. The encoder serializes the elements, reading from the page.
6. The result is closed. The scope releases the elements, then the page.
7. `Run` returns the bytes.

No rule based on the last use of `page` could have produced this order.
Scenarios `E5` and `E6`.

### A loop that would hold one resource per iteration

```fql
FOR i IN 1..@n
    LET r = OPEN(i)
    LET u = USE(r)
    LET x = RELEASE(r)
    RETURN u
```

Each iteration registers `r` and releases it through its registration. The
scope never holds more than one entry. Without the `RELEASE` line it holds
`@n` entries until settlement, and the result is the same. The query chooses.
Scenarios `I10` and `I11`.

### A failure inside a loop, and a closer that fails

```fql
LET a = OPEN_FAILC("a")
RETURN FOR row IN CURSOR("c", 10)
    RETURN BOOM()
```

1. `OPEN_FAILC` registers `a`. Scope: `[a]`.
2. `FOR` obtains the cursor's iterator; the VM registers it. Scope: `[a, it]`.
3. `BOOM` fails. Nothing handles it. The compiler's close instruction for the
   iterator is never reached.
4. The VM settles the scope: `it` is closed, then `a`, whose `Close` fails.
5. `Run` returns an error for which both `errors.Is(err, boom)` and
   `errors.Is(err, closeFailure)` hold.

Scenarios `I6` and `L2`.

### A value the host lent

```fql
RETURN FIRST([@page])
```

Nothing registers. Settlement releases nothing. The embedder's page is intact.
On the baseline, `FIRST` returns a closer, the VM takes it for a new one, and
closes it. Scenarios `X7` to `X9`.

### A provider

A pool is owned by the engine. `OPEN` takes a connection from it and registers
a closer that puts the connection back. At settlement the connection returns to
the pool. The pool is closed when the engine is. Scenario `V3`.

### A resource the host keeps

A host function calls `Forget` on a handle's registration and stores the
handle. The execution settles without touching it. Scenario `X10`.

## API changes

| Change | Kind |
| --- | --- |
| `runtime.Own`, `runtime.Lease`, `runtime.Scope` with a function that puts one into a context, two errors | Added |
| A closer returned by a host function is no longer closed automatically | Behaviour; needs a transition |
| The context a host function receives is derived from the caller's, not identical to it | Behaviour; values, deadline and cancellation are preserved |
| `vm.Result.AdoptValue`, `AdoptCloser` | Keep; they register with the result |
| `runtime.Resource` | Keep; `ResourceID` is no longer needed for tracking |
| Per-frame tracking, alias tracker, deferred closers, encoder discovery | Removed; all internal |

No change to FQL.

## Expected performance

Measured on the prototype against the baseline, on one machine. A production
implementation will differ in detail. Method, tables and raw output are in
[experiments.md](experiments.md).

| Execution | `P2` against the baseline |
| --- | --- |
| Opens nothing, 0.2 to 2 ms per run | 3% to 16% faster; geometric mean 9% over 20 benchmarks, all 20 significant |
| Opens nothing, 85 to 460 ns per run | From no difference to 11% faster; none slower |
| Opens resources, low-level API | 21% to 64% faster; about 150 ns less per resource |
| Opens 1,000 resources, public API | 18% to 32% faster |
| Allocations of a run that opens nothing | Unchanged on the low-level API; three fewer per session on the public API |
| Allocation for the scope | None until the first registration, then one of 96 bytes per run |
| Heap retained by a pooled VM after one run with 100,000 resources | Nothing; the baseline retains 18.6 MB |
| Ferret's own benchmarks, the 265 that run on both and are like for like | Geometric mean 7% faster; 204 significantly faster, 1 slower |

Where it comes from:

- **Nearly all of the gain for executions that open nothing is the removal of
  the baseline's tracking**, not anything the scope does. `P1` removes the
  same tracking and gains 8.0% where `P2` gains 9.3%.
- **The scope's own cost per execution is small but not zero.** On programs
  of a few instructions `P2` is 2 to 7 ns slower than `P1`. Getting it that
  low took three corrections to the prototype, and each is a property a
  production version has to keep: no allocation for the scope, no lock or
  compare-and-swap when nothing was registered, and no growth of the result
  object.
- **Per resource the list costs about 12 ns** to register and to release at
  settlement, under its mutex; 23 ns when the resource is released early; and
  4 to 14 ns to find through the context. With a real resource behind it
  that is not measurable.
- **Differences of a few percent can come from code layout.** Two such effects
  were found and are described with the measurements. The size of the gain is
  therefore less certain than its direction.

## Transition

Modules written against the baseline return closers and rely on the runtime.
A transition has to keep them working. The measured path is:

1. Replace the baseline's tracking with one run-level set fed by the same
   inference (`P1`). No API change, fewer lines, faster, and it fixes every
   leak caused by container stores. Three of Ferret's tests change.
2. Add `Own` and `Lease`, and keep inference as a fallback (`PT`). Modules
   adopt them one function at a time; a registered closer is not registered
   again by inference. Four of Ferret's tests change.
3. Make inference opt-in, then remove it together with encoder discovery
   (`P2`).

Steps 1 and 2 can be one release. They are separate here because they were
measured separately.

What step 2 was measured to do, in clean runs of the 149 in the cleanup
matrix:

| Modules | Clean | What remains |
| --- | --- | --- |
| Baseline | 82 | |
| Step 2, nothing migrated | 112 | Leaks behind host values; lent values closed; second `Close` after an early release |
| Step 2, everything migrated | 132 | Lent values closed (13 runs), a nested run closing its outer run's resource (2), `C1` (2) |
| Step 3 | 147 | `C1` (2) |

- **Nothing gets worse for a module that does not migrate.** It gets what
  `P1` gives.
- **While inference is on, it still closes lent values**, whatever the
  modules do. That is the baseline's behaviour and the reason to finish the
  transition.
- **Step 2 costs memory per resource.** To register each closer once,
  inference remembers every identity it has seen during the run: 9% to 35%
  more bytes per run than the baseline in the resource workloads. Step 3
  gives it back.
- **A run that mixes migrated and unmigrated modules was not measured.** The
  two were measured separately, and nothing in the mechanism couples them.
- **Not prototyped:** a way for a host to mark a value as lent while
  inference is on. It would remove most of what remains in the third row
  before step 3.

## What Ferret should not build

- Tracking of values through registers, frames, aliases or containers.
- Ownership transfer on call, return or tail call.
- Discovery of resources inside containers, at run time or while encoding.
- Reference counting.
- Release driven by the garbage collector, except as an optional test
  diagnostic.
- Handle tables and generation checks as a runtime mechanism.
- Automatic release at the end of a loop iteration, a block or a function.
- A notion of ownership for memory.

Each of these was examined in [alternatives.md](alternatives.md). Each either
cannot be made sound against Go code that the runtime does not control, or
costs something on executions that hold no resource, or both.

## Limits of the recommendation

Stated here so that nobody discovers them later:

- A function that acquires and does not register leaks, silently. The runtime
  cannot know.
- A module that registers a handle and also calls its `Close` directly causes
  a second `Close` at settlement (`C1`).
- Use after release is refused only if the handle refuses it.
- Resources stay open until settlement unless the query or the module releases
  them. A loop over a thousand pages holds a thousand pages.
- A closer that blocks delays everything after it, including the return of
  `Run`.
- A host call that ignores its context delays cancellation and therefore
  cleanup.
- Reverse order is the right order only when dependencies follow acquisition
  order.
- The context a host function receives is the runtime's, wrapped around the
  caller's. Code that compares contexts by identity sees the difference. One
  of Ferret's own tests does.
- A live result keeps the caller's context reachable for as long as the
  result object is.

[counterexamples.md](counterexamples.md) attacks each of these and several
more.

## Confidence

| Claim | Basis |
| --- | --- |
| The scope releases everything registered, once, in order, on every exit path | Demonstrated: cleanup matrix on both API levels, unit tests under the race detector |
| The same holds in debugging sessions | Demonstrated: 81 of 83 runs. The exceptions are `C1` and a defect of the baseline's debugger that no build fixes (`P11`) |
| Resource-free executions get cheaper, not dearer | Measured against the baseline with an A/A noise floor, down to programs of a few instructions |
| The size of that gain | Measured on one machine; a few percent of it may be code layout |
| Inference cannot be repaired | Reasoned, supported by the failures that remain in `P1` and in `PT` with every module migrated |
| The transition path works | Each step measured on its own (`P1`, `PT` in both states, `P2`); a mixture of migrated and unmigrated modules in one run is reasoned |
| Module migration is small | Estimated from reading the `contrib` checkout; not attempted |

## Post-comparison

> Added after the comparison with the contemporary implementation
> ([comparison.md](comparison.md)) and after the study of rebuilding from the
> baseline ([reconstruction.md](reconstruction.md)). Everything above this
> heading is the independent assessment and is unchanged.

### The recommendation after the comparison

It stands. Ferret needs a cleanup list per execution, and no more than that.

The contemporary work was read only after the sections above were committed.
Its staged mechanism is the same model: a ledger per execution, filled where a
resource is acquired, drained in reverse order after the result is
materialized, with no tracking of values. Two derivations that did not know
of each other reached one answer. That is the strongest support this research
can give it.

What differs is the contract around the list. The December design adds a
budget that is enforced before a factory runs, revocation of admission when a
host call returns, identity by handle, declarations for lent iterators, and a
typed call context. This research found no code in Ferret or in `contrib`
that needs them, and recommends the smaller contract. It did not read the
specification. Which contract Ferret wants is the maintainers' decision
([decisions.md](decisions.md#1-which-contract)).

### Where the current architecture is superior

In these respects `main` is better than the proposal above. The final
recommendation takes each of them.

| `main` has | The proposal above | Now |
| --- | --- | --- |
| A traversal that releases the iterator it opened on every exit, including a panic | Left `ForEach` and the conversions as they were, with the baseline's leak | Amendment 1 |
| A debugger that closes its result when its last event cannot be converted | Recorded the defect and did not fix it | Amendment 2 |
| A result that closes an adopted closer once, however often it is adopted | Closes it once per adoption, which is a regression against the baseline | Amendment 3 |
| A resource value in the SDK whose `Close` goes through its registration, so that a second close cannot happen | Left the handle to each module; scenario `C1` | Amendment 4 |
| An acquisition function that takes a factory and writes the failure path once | Asked every author to write it | Amendment 4 |
| A cleanup error that keeps a panic's value and stack | An error that names the panic | Amendment 5 |
| A way for a producer to declare that an iterator is lent | A convention: lend a view that has no `Close` | Optional; [decisions.md](decisions.md#6-lending) |

In three further respects `main` gives a stronger guarantee, which this
research does not recommend adopting without a stated need: a limit on live
resources per execution, refusal of a registration after its host call has
returned, and authority that is carried by the type of the context.

`main` is not superior in what it does today. Its executions still run the
baseline's tracking, with the baseline's defects, and they are slower than
the baseline. The new mechanism refuses under the engine.
[comparison.md](comparison.md#measurements) has the numbers.

### Amendments

1. **A traversal releases what it opened.** `runtime.ForEach` releases its
   iterator on every exit, including a panic in its callback. The conversions
   `ToList`, `ToMap`, `ToInt` and `ToFloat` release an iterator they opened,
   unless it is the source itself. A release that panics becomes an error.
2. **The debugger closes its result on every path**, including a failure to
   convert the final event.
3. **A result registers an adopted closer once.** `Result.AdoptValue` and
   `Result.AdoptCloser` recognise a pointer they already hold.
4. **The SDK offers the two helpers that remove the common mistakes.** One is
   a function that takes a factory, registers what it returns, and releases
   it if registration fails. The other is a resource value whose `Close`
   releases through its lease. The mechanism needs neither. Both were
   optional above and are recommended now.
5. **A panic in a closer is reported with its value and its stack.**

Amendments 1 to 3 are built and measured in `RC`, a patch of 96 added lines
on top of `P2`
([reconstruction.md](reconstruction.md#what-the-prototype-was-missing)).
Amendments 4 and 5 are not built.

### The final specification

The sections above apply as written, with these changes.

| Aspect | Final recommendation |
| --- | --- |
| Lifetime model | Unchanged: three kinds of owner; the execution's scope settles after the result is materialized |
| Abstractions | `Own`, `Lease.Release`, `Lease.Forget`, `Scope`. Added: a registration that recognises a closer it already holds, used by results; the two SDK helpers of amendment 4 |
| VM integration | The five places above, on every way into the VM. Added: the debugger's guard |
| Native contract | The table above. Added: an operation that opens an iterator for its own use releases it. An iterator handed out with `Close` is the consumer's to close; a lender hands out a view without it, or declares the loan if that interface is kept |
| Creation and cleanup | Unchanged |
| Result lifetime | Unchanged. A closer adopted twice is closed once |
| Errors, cancellation, panics | Unchanged. Added: the panic's value and stack in the cleanup error |
| API changes | Additions only; no existing signature changes. If the December `CallContext`, `Adopt` and `sdk.Acquire` are kept, they become front ends of the same scope |
| Expected performance | On executions that open nothing: 9% to 10% less time than the baseline on this research's workloads and 6% to 7% less on Ferret's own benchmarks; against `main`, 10% to 11% less on both. On workloads that open resources: 29% less than the baseline. With amendments 1 to 3 built (`RC`) the figures are the same within half a percent. Measured on one machine in two sessions: [comparison.md](comparison.md#measurements) and [reconstruction.md](reconstruction.md#matched-measurements) |
| Migration | Feasible from the baseline and from `main`; [migration.md](migration.md) |

Amendment 4 as a sketch over the API above. It is not built.

```go
// Acquire runs open, registers what it returns with the execution, and
// releases it if registration fails.
func Acquire[T io.Closer](ctx context.Context, open func() (T, error)) (*Resource[T], error) {
    res, err := open()
    if err != nil {
        return nil, err
    }

    lease, err := runtime.Own(ctx, res)
    if err != nil {
        return nil, errors.Join(err, res.Close())
    }

    return &Resource[T]{Value: res, lease: lease}, nil
}

// Resource stands for an acquired resource. Closing it, from the query or
// from Go, goes through the registration, so the resource is closed once.
type Resource[T io.Closer] struct {
    Value T
    lease runtime.Lease
}

func (r *Resource[T]) Close() error { return r.lease.Release() }
```

### Limits added by the comparison

- **A registered resource that is its own iterator is closed twice** by `FOR`
  and by `COUNT`: once by the traversal and once at settlement. Every build
  does this, including the baseline and `main` (`OP13`, `OP15`). A closer
  that tolerates a second call is unaffected, and so is a handle that closes
  through its lease (`OP16`). A rule that would prevent it contradicts
  behaviour that Ferret's tests pin; it was built and withdrawn.
- **The conversions in `RC` follow a rule that `main` does not.** `main`
  leaves a cursor open when its producer declares nothing. `RC` releases it
  unless it is the source itself. Ferret's tests pass with either. A module
  that relies on a conversion leaving its cursor open would see the
  difference.
- **The proposal has no limit on live resources, and it accepts a
  registration from a worker that outlived its host call** until the
  execution settles. The December design refuses both. Neither was shown to
  matter in the code that was examined.

### What Ferret should not build, after the comparison

The list above stands, and nothing in the December ledger contradicts it: the
ledger follows no values either. The comparison adds four items. Each is a
recommendation and not a finding of fact, because each may answer a
requirement that this research did not read.

- A second mechanism beside the first for longer than a transition needs.
  That is the state of `main` today.
- A permit that is issued and revoked on every host call. By the revision's
  own benchmark it costs 35 ns and two allocations per call. It prevents one
  thing: a registration by a worker that outlived its call.
- A budget enforced through reservations. If a limit is wanted, a counter in
  the scope gives it.
- A new parameter type on every host function, when a value in the context
  can carry the same authority.

### Confidence after the comparison

| Claim | Basis |
| --- | --- |
| The model is right | Independent convergence with the December design |
| The scope fixes the baseline's defects on `main` as well | Demonstrated: `P2m`, 147 of 149 scenario runs |
| The proposal is faster than the baseline and than `main` on executions that open nothing | Measured twice, each time in one session with all of them. Workloads that open nothing: 9.0% and 9.5% less time than the baseline, where `main` takes 1.7% and 1.3% more. Ferret's own benchmarks: 6.7% and 6.2% less, where `main` takes 3.5% and 4.7% more |
| The amendments close the gaps that the comparison found | Demonstrated for 1 to 3 in `RC`; 4 and 5 are reasoned |
| The December extensions are not needed | Not established. No use for them was found in Ferret or in `contrib`, and the specification was not read |
| The connected December design would cost more per host call | Projected from its own benchmark. The step that connects it does not exist at the contemporary revision |
