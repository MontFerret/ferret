# Alternatives

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined.

Eight candidate architectures, measured against the requirements in
[problem.md](problem.md#requirements). Three were built and run
(`I0`, `P1`, `P2` in [experiments.md](experiments.md)), and so was one hybrid
(`PT`); for the others only the underlying mechanism was measured, and the
rest is reasoning. Each section says which.

## The candidates

| | Candidate | One-line description | Status |
| --- | --- | --- | --- |
| A0 | No runtime mechanism | Go collects memory; modules release what they open, using session hooks or explicit FQL functions. | Exists in `contrib` |
| A1 | Execution scope, registered at acquisition | The acquirer records an obligation with the execution; the execution releases all of them when its result is settled. | Built: `P2` |
| A2 | Value tracking | The VM infers obligations from the values it sees. | Built: `I0` (baseline), `P1` |
| A3 | Reference counting | Each handle counts its references; release at zero. | Mechanism measured |
| A4 | Finalization | Release when the collector finds the handle unreachable. | Mechanism measured |
| A5 | Handle table | Values hold an index and a generation into a per-run table; the runtime revokes the table. | Mechanism measured |
| A6 | Lexical scopes | The compiler emits a release where a construct ends. | Exists for `FOR` and `WAITFOR` |
| A7 | Provider-owned leases | Long-lived providers own resources; executions hold leases. | Pattern, used in `contrib` |

## Summary

Against the correctness requirements:

| | A0 | A1 | A2 | A3 | A4 | A5 | A6 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| R1 released on every exit | per module | registered: yes | no | no | no | registered: yes | no |
| R2 never while still needed | yes | yes | yes¹ | no | yes | yes | no² |
| R3 never what is lent | yes | yes | no | yes | yes | yes | yes |
| R4 at most once | per module | yes | yes | yes | yes | yes | yes |
| R5 failures reported | per module | yes | fixable | no owner | no | yes | yes |
| R6 deterministic order | no | yes | fixable | no | no | yes | yes |
| R7 free when unused | yes | yes³ | no | no | yes | no | yes |
| R8 concurrent use | per module | yes | yes | atomics | yes | yes | n/a |

¹ Only because the baseline never releases before the run ends.
² For implicit scopes. Explicit scopes need new syntax.
³ Two atomic operations per execution and no allocation. Not measurable
against the baseline: no workload is slower on the prototype. The first
version of the prototype did not meet this; see
[experiments.md](experiments.md#cost-per-execution).

Against cost and complexity:

| | A0 | A1 | A2 | A3 | A4 | A5 |
| --- | --- | --- | --- | --- | --- | --- |
| Cost on VM operations | none | none | every register write, call, return, container store | every copy and drop | none | every use |
| Cost per resource | module's | one append, one close | map insert, alias count | counter | 180 ns, 2 allocations | one append |
| Retained between runs | none | none measured | 18.6 MB after a 100,000-resource run | none | finalizer queue | table capacity |
| VM integration points | 0 | 5 | 19 store sites, 4 write helpers, call, return, unwind | every value operation | 0 | every host access |
| Module author's work | everything | one call per acquisition | none | count dependencies | none | use handles, not pointers |
| Existing modules | work as they do | must register | work | rewrite | work | rewrite |
| Language change | no | no | no | no | no | no |

The rest of this document justifies each cell.

## A0 — No runtime mechanism

**Idea.** The runtime releases nothing. A module that opens something releases
it: inside the call, in an explicit FQL function such as `CLOSE(conn)`, or in
a session hook.

**Evidence.** This is not hypothetical. The `contrib` LLM module builds its own
per-run scope, with tracking, close and reject-after-close, installs it from a
before-run hook and closes it from an after-run hook. The database modules
expose `OPEN` and `CLOSE` functions and make connections track their own
transactions. Early v2 ran this way too.

**Where it falls short.**

- *Error paths.* `CLOSE(conn)` at the end of a query is not reached when the
  query fails earlier. Every module then needs a per-run backstop, and each
  writes its own. The LLM module's scope is a private copy of A1.
- *Timing.* After-run hooks fire before the result is encoded
  (`pkg/engine/session.go:69-131`). A module that releases there breaks any
  value that reads from the resource while being encoded. Hooks cannot express
  "after materialization".
- *Order.* After-run hooks run in the reverse of the order in which modules
  registered them (`pkg/module/hooks.go`), not in the reverse of the order in
  which resources were acquired. A resource from one module that depends on
  another module's cannot be ordered.
- *The VM's own acquisitions.* An iterator opened for a `FOR` must be released
  when the run fails inside the loop body. The compiler's close instruction is
  not reached on that path. The runtime needs a run-level list for itself.
- *The low-level API.* `vm.Run` has no hooks.

**Verdict.** The premise is half right. Ferret does not need an ownership
system. It does need one run-level list, for its own iterators and streams, and
once that list exists, letting host code append to it is nearly free. Without
it every module re-implements the same thing with worse timing.

## A1 — Execution scope, registered at acquisition

**Idea.** One ordered list per execution. Whoever acquires registers, and gets
back a registration that can release early or take the obligation back. The
runtime empties the list, last in first out, when the result is settled.

```go
conn, err := driver.Open(ctx, dsn)
if err != nil {
    return runtime.None, err
}

lease, err := runtime.Own(ctx, conn) // the execution now owns conn
if err != nil {
    return runtime.None, errors.Join(err, conn.Close())
}
```

**In Ferret.** Five integration points: create the scope when a run starts;
register what the VM itself acquires; release it at the construct's end; on
failure close the scope and join its errors; on success move the scope into the
result, which closes it. No instruction that moves, stores, calls or returns
looks at ownership.

**Evidence (`P2`).**

- 147 of 149 scenario runs clean, against 82 on the baseline. The two that
  remain are one scenario on both paths: a module that registers a handle and
  also calls `Close` on it directly (`C1`).
- 81 of 83 runs clean in debugging sessions, against 49.
- Resource-free workloads are 3% to 16% faster than the baseline (geometric
  mean 9%), because the per-write bookkeeping is gone.
- Programs of a few instructions are no slower than on the baseline. An
  execution that registers nothing pays two atomic operations and no
  allocation for the scope.
- Ferret's own benchmarks agree: 7% faster in the geometric mean over 265 of
  them, 204 significantly faster and 1 slower.
- Cost per resource: one append under a mutex and one `Close`. A loop that
  opens a resource per iteration takes 110 ns per iteration, against 263 ns
  on the baseline.
- Nothing retained by a pooled VM after a 100,000-resource run.
- Release order identical in 200 of 200 runs.

**Where it falls short.**

- An acquirer that does not register is not covered, and the runtime cannot
  tell. This is the price of not guessing. It moves the leak from "sometimes,
  depending on where the value went" to "never, or always", which a single test
  per module function can detect.
- Existing modules that return a closer and rely on the runtime must add the
  call. 38 of Ferret's own tests fail on `P2`, 36 of them because their
  fixtures do exactly that.
- A module that registers a handle and also closes it directly causes a second
  `Close` (`C1`).
- Peak open resources equal the number acquired unless something releases
  early. That is true of every sound candidate.

**Variant: declared ownership.** A function could be registered as "returns a
new resource", and the runtime would call `Own` on its return value. This is a
wrapper around A1, useful as shorthand for the simplest functions. It cannot
replace A1: it does not cover a resource nested in a returned container, a
value returned together with an error, more than one acquisition per call, or a
function that sometimes returns a cached handle.

**Verdict.** The smallest candidate that meets R1 to R8. Recommended.

## A2 — Value tracking

**Idea.** A closer that appears as the result of a host call is new and owned
by the run.

**Three forms.**

| Form | What it does | Built |
| --- | --- | --- |
| Per-frame tracking with alias counts and transfers | The baseline. | `I0` |
| One run-level set, same inference | Registers every closer a host call returns; never retires. | `P1` |
| Deep discovery | Also walk into returned containers. | No |

**Evidence.**

- `I0`: 82 of 149 clean. Leaks whenever a closer is stored in a container,
  double-closes streams, closes lent values.
- `P1`: 104 of 149 clean, by deleting the retire rule and the per-frame state:
  a net removal of 247 lines. It is also 4% to 15% faster on resource-free
  workloads (geometric mean 8%). Of its 45 remaining failures, 23 are ones
  that inference cannot fix: leaks behind host values, and lent values closed.
- Both pay for the inference on every host call that returns a value, and
  both retain memory: 18.6 MB (`I0`) and 7.1 MB (`P1`) stay with a pooled VM
  after one run that opened 100,000 resources.

**Why inference cannot be repaired.**

- A lent closer and a new closer are indistinguishable at the call boundary
  ([problem.md](problem.md#what-the-value-cannot-tell-the-runtime)). Marking
  parameters as lent would need a deep walk of every parameter, cannot see into
  host values, and does nothing for a provider's long-lived handle, which is
  not a parameter.
- Deep discovery costs time proportional to the size of every returned value,
  on executions that hold no resource at all, and still cannot see inside an
  opaque host value.
- Marking by type ("values of this type are run-owned") fails because ownership
  belongs to an acquisition, not to a type: the same page type is run-owned
  when the query opened it and lent when the embedder passed it in.

**Verdict.** `P1` is strictly better than the baseline and needs no API change,
which makes it the natural first step of a migration. It is not a destination:
its remaining failures are closed lent values, which are worse than leaks.

## A3 — Reference counting

**Idea.** Count the references to each handle and release at zero, so that
resources go away as early as possible.

**In Ferret.** The VM would count on every register copy, container store and
removal, closure capture, frame exit and result. Host code would have to count
too, and cannot be made to: a Go function copies an interface value with an
assignment.

**Evidence (mechanism only).** A counted register move costs 50% to 66% more
than a plain one in isolation
([experiments.md](experiments.md#mechanism-costs)), on the most frequent
operation of the VM, for every value, whether or not it is a handle.

**Where it falls short.**

- *Unsound release.* A count of zero means "no counted reference", not "no
  use". An element derived from a page holds no count on the page unless the
  module adds one; a host function that stashed the handle holds none. The
  resource is then released under a live user.
- *Never-release.* Cycles through containers.
- *Dependencies.* To be sound, every derived value must count its parent. That
  pushes a dependency graph onto module authors, which is more work than one
  registration.
- *It answers the wrong question.* The result is materialized after the run.
  The count must include the result until then, so most handles are released at
  the same moment as under A1.

**Verdict.** Rejected. It adds cost to every execution to buy early release in
the one case where an explicit release costs one function call.

## A4 — Finalization

**Idea.** Attach a cleanup to each handle; the collector releases it.

**Evidence (measured).**

- In an idle process, 0 of 1000 unreachable handles were released after
  200 ms. They were released only after a collection, which unrelated
  allocation has to trigger.
- Attaching a cleanup to a new object costs about 180 ns and two extra
  allocations, against less than 4 ns for an append to a list.
- The Go documentation promises neither that a cleanup runs nor any order
  ([prior-art.md](prior-art.md#finalization)).

**Verdict.** Rejected as a mechanism. Acceptable as an optional diagnostic in
tests: a handle collected while still open is a leak worth reporting.

## A5 — Handle table

**Idea.** A value holds an index and a generation instead of a pointer. The
runtime owns the table, revokes entries, and detects every use after release.

**What it adds over A1.** Use-after-release is detected by the runtime instead
of by each handle.

**In Ferret.** Only if every access to a resource goes through the table. Host
functions receive Go values and share a heap with the runtime; after one lookup
they hold the pointer. The check is therefore still a convention, and it costs
the same as a closed flag inside the handle: under 1 ns either way.

**Verdict.** Rejected as architecture. It solves a problem of runtimes that do
not share memory with their native code. A helper type that gives module
authors a checked handle would deliver the same benefit as a library.

## A6 — Lexical scopes

**Idea.** The compiler knows where a construct ends and emits the release
there.

**Where it works.** For what the VM acquires itself. `FOR` and `WAITFOR`
already do this, and it is the right mechanism: both ends are visible to the
compiler, and nothing else can refer to the iterator.

**Where it does not.**

- *Implicit scopes for host resources* ("release when the declaring block
  ends") are unsound. This query returns elements of a page that such a rule
  would already have closed:

  ```fql
  FOR url IN @urls
      LET page = DOCUMENT(url)
      RETURN ELEMENTS(page, "a")
  ```

- *Explicit scopes* would need new syntax. That is a language decision outside
  this investigation, and it would be sugar: the same effect is available
  today as a function call that releases through the registration.
- *Every lexical scheme needs a backstop* for the exits the compiler did not
  emit code for, which is A1.

**Verdict.** Keep for iterators and streams. Do not extend to host resources.

## A7 — Provider-owned leases

**Idea.** A browser, a pool or a client lives as long as the engine or the
session. An execution borrows from it.

**In Ferret.** The engine and session registry already owns such services and
closes them in reverse order (`pkg/engine/internal/resource/manager.go`). What
an execution takes from a provider is a lease; returning the lease is the
obligation that gets registered. The provider itself is never registered.

**Verdict.** Not an alternative to A1 but the way long-lived resources fit
into it. No new mechanism is needed.

## Hybrids

| Hybrid | Composition | Assessment |
| --- | --- | --- |
| A1 + A6 + A7 | Scope for obligations, compiler-emitted release for VM constructs, registry for providers. | The recommendation. Each part handles the case where its information lives. |
| A1 + A2 as a compatibility mode | Scope, plus inference for functions that do not register. | A migration vehicle. Built: `PT`. 112 of 149 clean with modules that do not register, 132 with modules that do. Inference stays unsound while it is on: the 15 runs that separate the migrated state from `P2` are all values closed that the run did not acquire. |
| A1 + A4 as a diagnostic | Scope, plus a cleanup that reports handles collected while open. | Optional test tooling. |
| A1 + A5 as a helper | Scope, plus a checked handle type for module authors. | Optional library convenience. |

## What decides it

The candidates differ in one thing: where they get the fact "this must be
released" from.

| Source of the fact | Candidates | Reliable? |
| --- | --- | --- |
| The acquirer says so | A1, A7 | Yes |
| The compiler sees both ends | A6 | Yes, for VM constructs |
| The shape or type of a value | A2 | No |
| The number of references | A3 | No |
| The collector | A4 | Eventually, unordered |

Only the first two are reliable, and each is cheap, because neither involves
the VM's hot paths. Everything else is an attempt to recover the fact after it
was not recorded.
