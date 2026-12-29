# Decisions

OWN.X2 is
[`281c49c9`](https://github.com/MontFerret/ferret/tree/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2).
The Fable OWN.X2c study proposed five amendments to it
([amendments](https://github.com/MontFerret/ferret/blob/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c/amendments.md)).
This document states what OWN.X2d confirms, changes and adds, and what is left
for the maintainer. Nothing here is decided.

## Working decisions of the brief

| # | Working decision | Outcome |
| --- | --- | --- |
| D1 | Execution-scoped authority with enforced expiry | Implemented and tested at all four expiry points. A stale context cannot acquire against a later execution or a reused VM |
| D2 | Management begins at a boundary covering engine and direct VM execution | Begun inside `vm.Run`. Context identity with the caller is lost. One baseline fixture asserts that identity |
| D3 | No acceptance-sequence capture | Removed from the protocol. Attribution is by context only |
| D4 | Seal before settlement, wait for admitted dependents, no dependency graph | Implemented as a pending count per account and per scope. Eight blocked scenarios and a negative control |
| D5 | Explicit publication | One rule: a duty lands in the innermost authority of the context the producer used. `Grant.Publish` moves a private duty out |
| D6 | Refuse without authority, explicit standalone, numeric limits undecided | Implemented. The limit mechanism exists and its values are open |

None of the working decisions had to be exceeded.

## Proposed amendments to OWN.X2

Amendments 1 to 5 are the OWN.X2c amendments. OWN.X2d keeps 1, 2, 3 and 5 as
proposed there and changes 4. Amendments 6 to 9 are new.

| # | OWN.X2 text | Proposed text | Evidence | What becomes contractual |
| --- | --- | --- | --- | --- |
| 1 | Row 14: authority limited to the actual operation | Authority to publish lasts for the execution. Operation scopes bound private work | `qual/TestCX01RetainedContextWithinExecution` | Attribution to the callback inside one execution |
| 2 | Row 13: a plain Go context carries no rights | The execution context is a standard `context.Context` that carries the right to acquire against its own execution | `qual/TestCX03…`, `qual/TestCX12…` | Nothing |
| 3 | Rows 12 and 16, decision X2.2: typed producers and narrow typed methods | Every producer participates by calling `sdk.Acquire` with the context it receives | [API oracle](experiments/evidence/apidiff.txt), `qual/TestCX12ThirdPartyInterface` | Producers forward the context they were given |
| 4 | Row 24, decision X2.5: declarations for fresh and borrowed iterators | Acquisition through the context of `Iterate` is the declaration. **Every Ferret consumer scopes the traversal exactly, and the scope lasts for the whole loop.** No consumer closes a value because it implements `io.Closer`. The prototype does this on the migrated paths | `qual/TestTraversalPrivateLifetime`, `qual/TestSingleReleaseAuthority` | Existing cursors that rely on being closed by inference must register |
| 5 | Row 41: release stale roots | Unchanged. A retained expired context keeps its 48-byte authority, or the 96-byte wrapper of an embedded scope, and its Go parent, never the ledger or a resource | `own/retention_test.go` | Modules should not retain contexts |
| 6 | Release is `Close` on an `io.Closer` resource | A release duty is an explicit action supplied by the producer, independent of the resource's type | `own/TestFactoryOutcomes`, [contract](contract.md#authoring) | Nothing. `sdk.AcquireCloser` remains for closers |
| 7 | Terminal settlement | A terminal seals, waits for every admitted action in its range, then releases private work before publications, each lifetime in the reverse of the order in which duties entered it. Custody moves to a result only after the wait | `own/TestSettlementBarrier` | A factory that never returns blocks its terminal |
| 8 | Destination ownership of compound operations | A destination built by a factory is private until the operation commits it. Failure and panic release it at once | `qual/TestExternalDestination` | Nothing |
| 9 | Result admission policy | A result carries the admission policy of its execution by value, whether or not the execution acquired | `qual/TestResultConversionKeepsOriginalPolicy` | Nothing |

Amendment 4 differs from OWN.X2c in two ways. The scope is no longer ended
early when `Iterate` acquired nothing, so lazy cursors are private too. And
the consumer's own close by inference is gone, which is what removes the
duplicate release.

## Outstanding decisions

| # | Decision | Recommendation | Alternative and its cost |
| --- | --- | --- | --- |
| E1 | Accept the recurring cost of an exact scope over a **host** collection that acquires nothing. Through a runtime helper, an SDK decode or a stdlib construction: one 48-byte allocation per operation. In a VM `FOR` loop: 48 bytes more in an existing allocation, and no allocation. Loops and helpers over Ferret-owned values pay nothing. The brief assumes no exception for a recurring traversal or construction cost | Accept. It is the minimum found for an exact scope where the consumer has no allocation of its own to embed it in | Embed the scope in a caller-provided carrier by changing helper signatures, which the API constraint excludes. Or skip scoping in helpers, which makes those traversals release late. See [scopes](scopes.md#the-residual-cost) and [performance](performance.md#what-needs-a-decision) |
| E2 | Treat the list of Ferret-owned types that receive no scope as a contract of those types: three runtime collections and ten VM-internal values | Accept, and add a test that pins the list to types whose `Iterate` and `New` do not acquire. The prototype has none | Scope every traversal (S2): no list, and the measured cost on native loops in [performance](performance.md#scope-representations) |
| E3 | Context identity: host code receives a context that is not `==` the caller's | Accept and change the one fixture | Begin the execution in the engine session and an explicit low-level entry. Direct `vm.Run` callers are then unmanaged by default |
| E4 | Cleanup failure during a caught unwind | Fail the execution with both errors joined, as prototyped | Attach it to the caught error and continue. A leaked or half-released resource is then invisible unless the program inspects the error |
| E5 | Terminal wait for in-flight factories | Wait, as decided in D4. Document that a non-returning factory blocks disposal | A bounded wait with forced abandonment, which can release a parent under a running dependent |
| E6 | Migration of existing producers | Required before reconstruction: every cursor, destination and stream that relied on closer inference or the tracker registers through `sdk.Acquire` or `sdk.AcquireCloser`. The [manifest](experiments/MANIFEST.md) lists the baseline fixtures that show the need | A compatibility adapter that registers closers by inference. It restores the dual authority that finding F4 removes |
| E7 | Paths the prototype did not migrate: stream subscriptions, collectors and sorters, engine output and materialization, debugger sessions, benchmark-result mode | Decide their ownership form as part of OWN.X3 scoping. Streams fit `sdk.Transfer` at subscription | Leave them on bespoke cleanup paths |
| E8 | Numeric limits and the default limit | Not investigated | n/a |
| E9 | Research-only surface in the patch: the protocol as an importable `pkg/own`, `Result.OwnStats`, `OWNX2D_SCOPE` with `own.ScopeMode` and `own.OpenOperationScope`, `own.DefaultLimit` as a variable, the barrier bypass used by the negative control, and the counters | Do not carry into reconstruction. The protocol package belongs under `internal` | n/a |
| E10 | Release order of a duty that `Publish` or `Commit` moved | By the time it entered the enclosing lifetime, as prototyped. It needs no per-duty sequence | By original acceptance. Each duty then carries a sequence, and promotion becomes an ordered insertion |
| E11 | Fixed execution cost: one 48-byte allocation, 64 B in total and about 32 ns per execution, visible as a large relative change only on raw-VM programs of about 100 ns | Grant the explicit exception the brief allows for a bounded fixed cost | Begin the execution in the engine only. Direct VM use is then unmanaged, against D2 |
| E12 | Context forwarding: a native that polls its context pays about 1 ns more per poll | Accept. It is the cost of the context being the carrier, and smaller than one `context.WithValue` layer | None that keeps the context as the only channel |

## Stop conditions

None of the stop conditions of the brief was met.

| Condition | Status |
| --- | --- |
| Correct attribution requires violating the API constraints | No. Zero removed or changed declarations |
| An optimization cannot preserve concurrent correctness | No. Every representation is exact. The one inexact mechanism of OWN.X2c was removed |
| The exact mechanism needs substantial unexplained complexity | No. One state word, one compare-and-swap, one embedded value, one static type list |
| Confirmed regressions cannot be attributed | No. Every regression of the candidate above the 5% trigger has a source ([performance](performance.md#attribution)). A few deltas of 2% to 3%, most of them on control builds, are listed there as unattributed. The split of one 4 ns delta between two sources rests on a scratch build |
| Evidence cannot separate legacy tracking from the replacement | No. B3 isolates the tracker and B2 against B4 isolates the interaction |
| A contract change exceeds the working decisions | No |

OWN.X3 has not been started.
