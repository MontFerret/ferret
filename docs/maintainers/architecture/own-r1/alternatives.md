# Architectural alternatives

These are proposed interfaces for comparison. Each gives every callback the same context and registration path. Existing arity optimizations could remain internal. None requires a purity annotation. The conclusions below are design inferences except where the [measurements](performance.md) identify a specific experiment.

## A · Execution custody with detached results

The run accepts grants from producers. A private operation keeps an acquisition local if it knows the resource cannot escape. On success the raw result takes all remaining grants; on failure the execution drains them. FQL variables and container members are access paths under that owner.

```go
type Call func(RunContext, ...Value) (Value, error)
type RunContext interface { context.Context; Resources() RunResources }
type RunResources interface { Open(factory Factory) (Value, error) }
```

A call to Resources/Open is the opt-in event, including inside a callback that usually returns a scalar. Give each run a stable context view or a small handle to a run account. Preserve the caller's Go context services; allocate ownership storage at the first actual open. Child/debug resume contexts can share the run account while forwarding their own parent. The account contains an optional lock for concurrent resource activity, pending reservations, and an ordered collection of outstanding entries. Each entry has one release action. Unlink early-retired entries and drop oversized storage at drain. An unbounded slice of tombstones fails the long-run case.

For a managed pre-open budget, reserve once for each independently managed open before calling its factory. A slot measures outstanding managed work, including settlement while it runs. On return validate the run is still accepting work, then either commit or roll back. A private cursor uses an ordinary scoped operation with a guard; a view over its source carries no release. A successful UDF return, aggregate update, deleted member or opaque write leaves custody in the account. Transfer its outstanding list and charges into a detached result without scanning values. Cut all run/VM references. Seal and drain independent entries with fault isolation at failure, cancellation or result disposal. Explicit early close consumes the same entry.

**Tradeoff.** This design satisfies the approved native and opaque rules for known grants. It keeps discarded acquisitions alive. An undifferentiated 16,384-entry list can keep 16,384 actual handles live behind a scalar; unlinking tombstones cannot solve that. Private operations bound specific lifetimes; an admission limit may stop the query. Storage is O(outstanding grants + active reservations); dispatch adds at most a shared execution-view cost and an ordinary function call. Resource-free dispatch need not synchronize. Detached results share only any necessary budget account. Resource entries must avoid capturing the VM. Implementation touches producers, owner boundaries and short-lived operators, with few opcode changes.

**Compatibility condition.** A retained straight run capability can open during a later callback in the same run. Sealing at run end protects reuse across runs only. Shortening the capability to one invocation requires distinguishable authority again. Execution-wide authority, even when a canceled child context is retained, therefore needs an explicit contract decision. A design that rejects *all* openings from arbitrary retained invocation contexts while distinguishing the currently active one cannot reuse one identical mutable view for both. The cost lower bound is distinguishable information, not a particular allocation count.

## B · Producer custody with explicit grants at handoff

A producer owns its resources and may return a loan, or name precisely the fresh grants that the receiving boundary must accept. A privately scoped producer releases work that never leaves its operation. A host may deliberately keep the lifetime itself. An independently disposable raw result requires an explicit grant from the relevant owner.

```go
type Call func(context.Context, ...Value) (Produced, error)
type Produced struct { Value Value; Grants []Grant } // nil for loans and scalars
type Grant interface { Release() error }             // single offered obligation
```

No admission authority is reachable from a retained Go context in this sketch. Only the VM consuming that specific synchronous return can accept its offers. A function may obtain an existing value and later decide to open something, exposing its grant on that call. Guard the producer's partial acquisition on error or panic before publication. A compound offer needs all-or-rollback acceptance. A producer that exposes a fresh handle through an external setter and then panics before returning has no reply channel left. It must treat the stored value as an expiring loan and roll it back, or make an explicit earlier accepted handoff. Where the existing contract permits an already-published acquisition to survive protected retry, return-only B cannot reproduce it. If receiver admission can reject after return, the offering protocol must authorize rollback of every fresh offered grant on rejection; it cannot return responsibility to a callback that already ended. Provider-controlled async work and joined callbacks retain their own owner until explicit publication.

At each cooperating operator the owner can dispose scratch promptly and publish a named subset. An owner exporting an opaque wrapper can donate one release closure for that wrapper and keep its private child topology. Results contain just their own grants or external lifetime agreement. Ordinary callbacks carry a larger return representation and a nil check. The isolated dispatch experiment prices a *single optional pointer*, a lower-dimensional sketch of this interface. Each actual crossing adds O(grants) work. Dependencies and rollback live in the producer or receiving operation; complexity shifts to extension authors, UDF/container boundaries and tests.

**Counterexample.** A legacy host returns `[loan, fresh]` behind an opaque interface with no grant. B cannot repair automatic nested ownership. Even with declared grants, an ordinary FQL producer cannot know a later COLLECT drops a member or an opaque sink keeps it. At that boundary B must require explicit escrow/publication metadata, restrict escape, or conservatively retain all such grants. Conservative accumulation is A for those cases. A blanket “host takes care of it” violates the approved automatic raw result obligation. B is a serious option for *known* producer/result boundaries and a poor wholesale replacement under existing compatibility.

**Budget and diagnostics.** A receiver-side limit bounds accepted grants. Bounding in-flight managed factory calls also needs a pre-open reservation provided by an explicit resource operation or by the provider. The minimal return-only sketch lacks that mechanism. A process-wide physical bound additionally requires cooperating providers, accounting for internal fan-out and a policy for physical release failures. A producer can synchronously report rollback failures, join ordinary errors, and forward secondary failures alongside an otherwise successful reply using a separately specified diagnostic field or owner. An error-only return must not cause a protected FQL call to lose its successful value. Adding that channel or a pre-open capability changes the interface and its cost. Preserve Go context optional capabilities by forwarding the parent directly.

## C · Resource-bearing values with explicit leases

A resource value exposes a lease. The underlying authority identifies one acquisition and releases the physical resource when its last legitimate lease ends. A borrow into a callback is a temporary use of a live lease. Only an explicit retained edge creates another lease. A plain scalar still uses the ordinary host function.

```go
type Call func(context.Context, ...Value) (Value, error)
type Leased interface {
    Value
    RetainLease() (Lease, error) // only for authorized retention
}
type Lease interface { Release() error }
```

RetainLease alone cannot distinguish the first lease of a new connection from an echoed borrow of an already leased connection. A cooperating producer must mark the *offer event*, for example by returning an envelope carrying the original Value plus one consumable initial lease. Dispatch unwraps the envelope, preserves the underlying value's identity, and accepts its initial edge once. A plain or echoed value is a loan. A pre-return side effect needs an earlier accepted lease or a sufficiently long-lived lender. The plain (Value, error) shape without this convention leaves provenance unresolved.

Introduce a shared control block holding the release action, terminal status and active lease count. A different open of the same underlying service obtains its own obligation. VM registers, mutable capture cells and supported native containers need defined ownership of stored edges. A write must acquire the new edge before dropping the old one, including self-assignment, partial failure and tail replacement. A raw result holds an independent lease/group of leases. A native array copied by reference must not secretly duplicate releases. Host loans arriving inside resource-bearing wrappers must carry borrowing rights separately from permission to retain.

Unique external resources can retire as soon as all recorded uses end. Charge once per underlying acquisition; creation of independent provider leases may consume separate physical capacity. Synchronize only genuinely shared resource edges when concurrent release is supported. Avoid a callback under the control block lock. Last-release failure belongs to the party dropping the last lease, or to a retained diagnostic owner when no return channel exists. Cancellation revokes work/admission and releases the terminating party's leases; it cannot invalidate other live owners. Acquisition rollback and panic-safe private cursors still need guards.

**Counterexamples.** Native cyclic containers with strong edges can keep a resource forever. To preserve arbitrary supported cycles one must supply a cycle strategy with measurable traversal or an enclosing owner that can settle by construction. An arbitrary Go host can copy a pointer without calling RetainLease. Without cooperation an escaped loan becomes stale or a resource stays permanently live. General interception of copies of a Go interface is unavailable. Multiple concurrent results over a legitimately shared provider resource are tractable, but result detachment must also retain provider dependencies. A borrowed path that must extend a lease is a resource event and can require synchronization.

**Cost and compatibility.** Storage is O(live control blocks + tracked retaining edges); CPU follows retained edge changes as well as opens. Scalar arithmetic needs no tracking, but generic writes may need type/edge checks even if a particular execution acquires nothing. Cycles, opaque mutations, host copy semantics and last-release diagnostics make this the most intrusive candidate. Adapting a legacy ResourceID or changing what shallow Copy means can alter behavior. Restricting C to provider-managed cross-result leases avoids much of the VM-wide protocol at the price of a narrower promise.

## Defect-by-candidate evaluation

All cells below are reasoned dispositions against the same physical observation. No candidate was installed in Ferret. **Local** means a necessary independent operator or boundary repair; merely adopting the candidate would still reproduce the defect. **Gap** identifies unsupported behavior or a dependency on a new contract. The named legacy cases and their applicability are in [replay.tsv](evidence/replay.tsv).

| OW | A · execution | B · explicit handoff | C · leased values |
| --- | --- | --- | --- |
| 01 discarded COLLECT | Account retains all three grants. | Gap without custody for discarded FQL inputs. | Release consumed edge; group must own stored edges. |
| 02 nested and deleted members | Account survives loss of every visible reference. | Gap for undeclared nested/aliased escapes; explicit bundles work. | Native edges can protect children; cycles require additional lifetime rule. |
| 03 opaque write | Custody stays with run after either write outcome. | Loan rule plus active original owner required; long host retention needs grant. | Gap for arbitrary hidden retaining edges. Supplied host lease works. |
| 04 borrowed encoding | Local. Remove inference from codec discovery. | Materializer receives a loan; register only grants it really obtained. | Local. Materializer must borrow root and members without consuming their leases. |
| 05 self-iterator | Local. Fresh cursor vs borrowed source declaration. | Producer can explicitly return a loan; migrate legacy providers. | A shared view must not consume the source lease. Fresh cursor gets its own lease. |
| 06 conversion leak | Local. Guard fresh cursor through traversal. | Local. Consumer releases the accepted grant at exit. | Local. Consumer drops cursor lease on every exit. |
| 07 WAITFOR double close | Local. Stream record owns one read view. | One subscription grant; cursor borrows. | Shared block with a precise, balanced view lease. |
| 08 panicking cleanup | Local. Seal/detach, isolate each release, preserve primary. | Local. Each private owner and bundle needs equivalent fault handling. | Local. Last-release failure must reach a boundary while siblings drain. |
| 09 joined EOF | Local all-causes exhaustion predicate. | Same predicate. | Same predicate. |
| 10 scalar reducer | Acquisition retained despite reducer discarding the operand. | Gap unless a reducer's caller still owns the operand or accepts/drops an explicit grant. | Drop read/owned edges on reducer completion, including fused operations. |
| 11 spread panic | Local unwind guard on fresh cursor. | Local producer/consumer guard. | Local unwind guard for cursor lease. |
| 12 hook panic | Local service and permit teardown independent of query owner. | Same independent service owner. | Same independent service owner. |
| 15 NaN identity | One admission token; legacy duplicate adoption needs an adapter. | Reuse the same explicit grant; raw double offers require validation. | Reuse the control block; constructing two blocks for one acquisition is invalid. |
| 21 factory panic | Local pre-publication guard, disarmed at commit. | Natural producer rollback, still needs panic guard. | Locally release unpublished destination lease on unwind. |
| 22 debug materializer panic | Local result guard armed before conversion. | Local guard on detached grant bundle. | Local result lease guard before calling the marshaler. |

## Additional adversarial cases

| Stimulus and independent oracle | A | B | C |
| --- | --- | --- | --- |
| 512 context-reading calls with zero opens, then one conditional open | One shared view per run can avoid per-call grant state; revoke-on-return is the caveat. | Nil sideband costs a return check; observed scalar probe stayed at zero allocations. | No lease for ordinary values; price generic VM edge checks separately. |
| One acquired handle through 10,000 aliases and a native self-cycle | One entry through result close. | Owner must aggregate surviving grants without duplicating them; arbitrary composition is a gap. | Last release needs balanced edges and a cycle solution. |
| Two results closed in either order, including a provider singleton | Distinct grants detach separately. Singleton needs lender or real provider leases. | Publish two independently valid provider grants or one external lender. | Two leases on one block protect the second result. |
| Opaque sink stores then returns an error; host uses reference next run | Failed-run cleanup invalidates the execution loan. Host retention needs agreement. | Same rule if producer retains custody. Implicit donation is unsafe on partial writes. | Hidden reference cannot extend lifetime. Require explicit retention or fail that use. |
| Callback opens a handle, puts it in a host box, then errors or panics. Protected recovery reads the same handle before one eventual close. | Commit to execution before the store. The failed attempt cannot revoke that accepted grant. | Gap for return-only grants. Preserve access by publishing before the side effect or by giving the producer an independently sufficient lifetime. Invalidating the borrow on unwind changes the promised behavior. | The box needs an explicit lease acquired before the side effect. An opaque unreported edge is a gap. |
| Cancellation between physical open and commitment, including two partially opened objects | Reserve, recheck and roll back outside lock. | Producer rolls back partials; return-only receipt cannot bound concurrent factory starts. | Factory owns unpublished blocks; release rejected leases. |
| Rollback fails and FQL recovery succeeds | Carry a lazy diagnostic to successful result/next owning boundary. | Needs a separate success-plus-diagnostic channel, or producer reporting with specified timing. | Last releaser needs a diagnostic destination; otherwise recovered success loses it. |
| Retained context from call 1 used during call 2; nested host work starts another execution | Same-run admission can succeed under A. Separate runs must have separate accounts. | Return capability belongs only to current reply; retained context affords ordinary Go services. | Handle authority follows leases; retained context alone cannot acquire for a prior call. |
| Concurrent or reentrant disposal of the same result | Serialize supported boundaries, claim once and release outside the lock. | Single acceptance and guarded drain; host retains synchronization responsibility for private grants. | Atomic/locked last-lease transition; concurrent access must still be covered by a live lease. |
| Unbounded producer loop with one logically live resource | General execution custody may grow linearly. Private guards or pre-open caps change the bound. | Private producer work can plateau; unknown FQL escape loses this property. | Prompt release possible for fully recorded acyclic edges. Hidden or cyclic edges defeat the bound. |
| A cursor yields row 1, reuses its buffer for row 2, and FOR stores both rows | Each storable row must own stable bytes or a provider-backed stable snapshot. Keeping the execution alive is insufficient. | Require a detached row or a grant for stable backing before publication. | A lease on the cursor prevents closure but cannot prevent overwrite. Test row 1 after row 2, loop exit and result handoff. |
| Pause, reject resume, resume, then abandon or panic in terminal encoding | Keep run owner until handoff and arm result guard before encoding. | Borrow stop data from producer; cancellation must still close every attached grant. | Stop-scoped references borrow live leases; release independent result leases on abandonment. |

Even a perfect identity mechanism cannot repair OW-09, release a lost permit, or arm rollback around code that panics. Those controls should follow the owning subsystem into any synthesis.
