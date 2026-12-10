# Resource ownership migration and Beta qualification

This is the implementation and verification companion to the [Beta ownership contract](resource-ownership.md). The current-side inventory is based on the [integrated audit](resource-ownership-review.md). Preserve the audit and its overlays. Add permanent, contract-derived tests in the owning packages when changing production behavior.

## Migration matrix

| Interface and owners | Alpha behavior | Beta migration and compatibility impact | Task and required coverage |
| --- | --- | --- | --- |
| runtime.Function, Function0–4, constraints, registries, SDK Func/Bind/registrars, VM environment and invocation | Callbacks take context.Context. Direct successful returns can be inferred as owned. | Source-breaking CallContext across definitions, adapters and dispatch. Preserve arity, namespace resolution, errors and ordinary returns. Renew authority on each invocation including retries. | 2.7d/e/f. Register all arities plus variadic, echo a borrowed handle, return value with error, recover after publishing. Check direct calls and stale contexts. |
| Resource, sdk.IDGenerator, VM identity, host wrappers | Live IDs or comparable closers key tables. HostValue has independent wrapper identity. | Keep Resource capability. A valid canonical handle is required for explicit adoption. A plain closer remains borrowable or can be freshly wrapped. A numeric ID generator supplies no authority. | 2.7c/f. Duplicate, typed nil, NaN, copied wrapper, two leases on one backend, stale adoption and collision. |
| VM frames, cells, storage opcodes, result, pool | Moves, writes, aggregates and frame exit alter ownership. Raw and encoded returns can differ. | Cut over to execution registration, detached result ownership, authority-checked explicit close and independent borrows. Remove internal and caller-side compensating adoptions. Result.AdoptValue/AdoptCloser's unchecked API is replaced by checked canonical adoption on an open result with transfer authority. Preserve materialization's one-shot state. | 2.7c/e/j. Raw no-test-adoption, recursion, tail calls, mixed graphs, discarded projections and overlapping results. |
| stdlib host functions and collection operations | Mutators return their inputs. Fresh destinations, borrowing and rollback vary by operation. | Migrate callback signatures. Borrow identity/mutation outputs. Explicitly acquire fresh backing or use the producer's private grant and publish once. | 2.7d/e/h. Scalar, borrowed input and partial publication. Reverse/Shuffle/Merge failure and panic pairs. |
| runtime.Queryable, QueryFunc, Iterable, Observable, collection factories, storage and conversions | context.Context and return shapes may describe either a loan or a new resource. Some consumers close every closer. | Source-breaking producer capabilities for fresh and mixed outputs. Pure readers keep Go contexts. Cursor providers select borrow or reserved private open before acquisition. Subscribe returns an explicit grant. Factory-created private storage owns its backing, while inserted members retain their owners. | 2.7d/h/e. Query one/count/exists, borrowed self, distinct cursors with stable versus reused row buffers, shared wrappers, stream groups, failed opens and conversion faults. |
| SDK host wrappers, sdktest and custom factories | HostValue.Copy preserves wrapper identity. Direct test or callback calls may lack a VM. | Extend HostValue with HostResource, Acquire and AcquireHost. Preserve Target, Copy and existing function-registration conventions. Explicitly scope test acquisitions, reject unavailable scope before factory invocation. | 2.7f. Target and copy identity, reject-only direct context and scoped harness competing with a VM, fresh vs borrowed singleton, AcquireHost with a genuinely fresh managed output versus a foreign one, nested helper admission and rollback. |
| encoding, JSON/MsgPack, decorators, vm.Materialize, engine session output | Discovery can adopt roots, yields, list reads and map keys/values. Materialized.Closers is success-only. | Remove ownership side effects from observation hooks. Replace arbitrary closer lists with a scoped materializer capability that can register fresh work before a later failure. Existing manual closure of adopted children must migrate. | 2.7g/e. Missing codec, decorated codec, cancellation, borrowed/fresh mixtures, failing marshaler and partial output. |
| Native engine/plan/session, root embedding, vm.Pool | Named service owners, session permit and pooled instance have independent lifetimes. Disposal can discard errors. | Keep engine/service ownership separate. Introduce positive resource-limit configuration at VM construction, forwarded by engine/plan to runs and debug sessions. Preserve detached output/error timing. Surface cleanup faults on the appropriate return or diagnostic channel. | 2.7i/k. Capacity readmission, bootstrap rollback, pool eviction, reverse result closure and pending diagnostics. |
| Universal API adapter and retained debugger | Universal delegates encoded output. Debug inspection is stop-scoped. Terminal materialization can escape result cleanup on panic. | Preserve portable value/output and stop-reference shapes. Apply native lifecycle rules beneath the adapter. Forward configurable limit at supported embedding boundaries and specify unsupported options explicitly. | 2.7g/i/l. Cross-boundary borrowing, missing codec, read after VM shutdown, stop/resume, failed and panicking materialization. |
| Official extensions and plugin bridges | contrib has independent resource producers and ID generators, e.g. database connections/transactions, PDF document/page views and REST clients. The pinned plugin prototype imports releasable server handles and server dispatch resolves fixed/variadic functions. | Migrate registration and identify whether a page/transaction/remote reference is borrowed, a distinct lease or an alias of the same grant. Preserve server-side release authority for owned remote acquisitions and scope IDs to the connection. On import failure roll back only unpublished remote grants. Audit any raw closer offered by two wrappers. | 2.7l with e/f/h. Build pinned consumers. Exercise remote handle return, parameter echo, partial multi-handle response, two plugins with equal numeric IDs, session shutdown and RPC release count. [contrib PDF](https://github.com/MontFerret/contrib/tree/9b7ca32516407914dd723dbfde554a738c60e4bb/modules/document/pdf/core) · [plugin client](https://github.com/MontFerret/plugin/blob/0ae32fd24e88916b10e7e35f3a696a007794c5ee/pkg/client/handle.go) · [server dispatch](https://github.com/MontFerret/plugin/blob/0ae32fd24e88916b10e7e35f3a696a007794c5ee/pkg/server/invoke.go) |

Track embedding and extension migration under [#1079](https://github.com/MontFerret/ferret/issues/1079), consumption and cleanup reporting under [#1081](https://github.com/MontFerret/ferret/issues/1081), and independent test admission under [#1117](https://github.com/MontFerret/ferret/issues/1117). When the implementation lands, update public SDK examples, runtime, stdlib, codec and debugger guides alongside the behavior they describe. An unported official extension must remain pinned to a compatible alpha until its releases can move together.

## Implementation sequence

| Task | Prerequisites and atomic boundary | Exit evidence |
| --- | --- | --- |
| 2.7c · Identity and ledger | Build canonical handles, owner transitions, isolated accounting, unlinking and ordered drain in isolation. Allow the legacy VM and codec iterator checks to resolve managed identity. Keep legacy execution authoritative. | Competing claims, canonical copies, stale and zero handles, transfer and single settlement. |
| 2.7d · Runtime API | After c's handle contract. Stage CallContext, arities, callback adapters, revocation, direct invocation and the internal reservation operation. Update all in-tree registration consumers together when changing function types. | Build all arities and exercise concurrent admissions and revocation. No live acquisition through both systems. |
| 2.7f · SDK | Develop on c/d in a stack. Combine reserved admission and rollback for native/host factories. Test SDK examples and wrappers against an isolated scope. | Failed factory, adopted-then-failed callback, conflicting claim, duplicate lease, typed nil and stale context. |
| 2.7g · Materialization/debug | Prepare on c/d in parallel with f. Switch discovery, custom hooks, terminal-result cleanup and materializer admission together with e wherever they observe the same acquisitions. | Raw/native/Universal and debug terminal paths agree about external and owned handles on success and failure. |
| 2.7h · Private operations | Specify provider/caller pairs together. Atomic local fixes such as all-causes EOF can land independently. Stack cursor, stream and factory changes with e when legacy VM wrappers still close those resources. See the [2.7h record](#task-27h--operation-local-resource-management). | Producer-declared borrow/fresh paths, partial group setup, protected failure, early exit and fault injection. |
| 2.7i · Fault-isolated teardown | Can stage per-callback drain, reporting and session/permit safeguards independently. Basic fault isolation and error reporting are prerequisites for activating e. See the [2.7i record](#task-27i--fault-isolated-teardown-and-secondary-diagnostics). | All attempts finish, primary error/panic survives, reporter receives secondary errors, session and pool capacity returns. |
| 2.7e · VM activation | Integrate c/d and the necessary f/g/h/i producer/consumer slices. In one cutover enable explicit producers, remove produced-value/adoption inference and frame/storage retirement, detach result ownership and disable legacy cleanup of those resources. Ship admission enforcement with activation, using an explicit test configuration in pre-Beta qualification. | At every shippable revision one engine is authoritative per acquisition. Check supported producer paths end to end, including old manual result adoption and private cursors. Never dual-write a live obligation as a migration strategy. |
| 2.7j · Safe early release | After e/h. Keep proven private release and add other early release only with an explicit escape argument. Compare against conservative retention with a sufficiently high budget. | Same visible values and access lifetimes, prompt private release and bounded bookkeeping. |
| 2.7k · Budget and performance | Stage the reserve/charge primitive with c/d before e. Qualify configuration, contention, error classification and measured default after e/j. Keep Beta activation gated until a finite production default is approved. | Independent slot/physical-handle measurements, repeatable benchmark comparisons and documented default. |
| 2.7l · Ecosystem | Inventory can start immediately. Stage consumer source changes against d/f. Publish compatible versions in dependency order after e/g/h/i. Include the [public Go documentation migration](#task-27l--public-go-documentation-migration). | Pinned downstream builds and native/remote lease lifecycle tests. |
| 2.7m · Independent Beta qualification | After c–l, including the numeric limit decision. A fresh verifier derives expected events from this contract, examines changed historical assertions and runs the matrix on a clean candidate. | 275 historical leaves accounted for, all 15 defect regressions permanent, new matrix and performance gates below satisfied. |

## Task 2.7c — Canonical handles and isolated ledger

The [runtime declarations](../../../pkg/runtime/resource.go) expose a copyable handle for a single release action. The [ownership package](../../../pkg/internal/ownership) holds the account, ledger, revocable permits and reservation tickets. An account has a caller-supplied positive limit. Only the dedicated tests create execution owners.

Task 2.7c makes one exception to ledger isolation. The legacy VM and the codec iterator borrow check use the [read-only identity resolver](../../../pkg/internal/ownership/identity.go). A managed resource uses its canonical acquisition state, while an ID-only resource uses its numeric ID. Both can therefore coexist in a result even when their numeric IDs coincide. VM register, frame and result tracking retain cleanup authority until the atomic cutover in Task 2.7e.

An operation opens a private scope against its enclosing account and drains that scope on exit. Publication inserts a grant at the enclosing owner's current acceptance position. Handoff moves the execution ledger to the result. Existing private grants remain the operation's responsibility. Handoff revokes publication through the old root and its private scopes. The caller of an individual settlement receives its error. The first drain seals the ledger and waits for individual releases already in progress before invoking any remaining callback. This keeps older resources usable by a child whose release is still running, including across handoff. The drain returns its own release failures in attempt order.

The account mutex serializes admissions, transfers, refunds and list mutations. Operations that also need the canonical state mutex acquire it second. Producer close needs only the state mutex. Both host accessors run between the initial authority check and the locked commit. Cleanup consumes the callback and removes the list entry under lock, then executes the release with the slot charged. Unused reservations refund on revocation. A running ticket retains its slot until commit or completion of rollback.

Registration, duplicate checks, reserve, commit, individual unlinking and private publication take constant time. Handoff moves all accepted entries in constant time. Sealing or revoking scans the pending publication rights of the enclosing execution or result. A revoked running ticket keeps a reference to the budget counter through rollback. The counter has no references back to scopes or ledgers. Drain additionally takes time proportional to the number of outstanding entries and their callbacks. List nodes exist only while grants or reservations are outstanding. Settled aliases retain a diagnostic ID and terminal state. The empty ledger allocates on first admission.

| Issue | Permanent primitive evidence |
| --- | --- |
| [#1142](https://github.com/MontFerret/ferret/issues/1142) | `TestCanonicalViewsAndIndependentLeases`, `TestCollidingDiagnosticIDsKeepBothGrants` and `TestConcurrentAdmissionClaims` count releases across copies, unusual Go representations, collisions and conflicting claims. `TestResultClosesMixedResourceIdentities` and `TestIteratorManagedResourceIdentity` exercise the legacy VM and codec boundaries. |
| [#1137](https://github.com/MontFerret/ferret/issues/1137) | `TestDrainAttemptsEveryReleaseInOrder` records each physical attempt around returns, panic and reentry. `TestHandoffDuringIndividualSettlement` observes the release barrier across transfer. `TestDrainWaitsBeforeReleasingParent` checks child completion and error delivery during execution and after handoff. |
| [#1079](https://github.com/MontFerret/ferret/issues/1079) | `TestAcquisitionPublicGuard`, `TestInvalidAdmissionAndRevocationPrecedence`, `TestReservedCommitRequiresFreshOutput` and `TestPrivatePublicationAndDetachedResult` exercise the extension boundary and authority after transfer. |
| [#1081](https://github.com/MontFerret/ferret/issues/1081) | `TestCapacityReservationAndConversion`, `TestFinalReservationContention`, `TestRevokeFactoryAndHoldChargeThroughRollback` and `TestStorageAtFixedPeak` check available slots, blocked physical releases and storage at constant peak. |

Production regression evidence, VM panic policy, reporting and the default capacity belong to the later activation and qualification tasks.

## Task 2.7d — Ownership-aware runtime functions

`runtime.Function` and `Function0`–`Function4` accept `runtime.CallContext`.
The context embeds `context.Context` and exposes `Adopt(ManagedResource) error`.
This breaks source compatibility for registered Go functions and typed SDK
binders. The v1 compatibility adapter translates at its existing boundary.
The [module guide](modules.md#migrating-a-go-function) shows a direct call.

An isolated execution uses a caller-sized `ownership.Owner`. The
[invocation package](../../../pkg/internal/invocation) issues a distinct permit
per callback and defers revocation across returns, errors and panic unwinding.
An earlier attempt's acquisitions stay in the enclosing ledger through recovery
and retry. Its caller drains that ledger explicitly. Parent values, deadline,
done channel, error and cancellation cause remain available after the callback.
Derived contexts can serve I/O. The original invocation capability authorizes
admission by workers joined before return.

Both direct and isolated contexts forward a custom parent's optional Go
`AfterFunc` hook. `TestCallContextAfterFunc` checks registrations, successful
stops, and cancellation cause through both wrappers and through a direct
wrapper around an isolated call. Revoking admission leaves those Go
cancellation registrations attached to their parent.

Admission checks revocation before cancellation and before resource inspection.
The permit samples the parent's done channel under the account lock and rechecks
at commit after both host accessors have run. The final check and owner/charge
transition share the account and acquisition locks. Cancellation that wins
returns the context error and preserves its cause for `errors.Is`. A winning
commit obligates the execution to clean up. Reading a custom parent's error or
cause happens outside those locks. No goroutine watches each invocation.

Direct callers use `runtime.NewDirectCallContext` for scalar and borrowing
functions. A custom implementation may forward to a live delegate. Its own
`Adopt` implementation cannot transfer a canonical handle to Ferret. Only the
private, issued context can reserve capacity through the internal SDK boundary.
An ordinary adoption excludes outstanding reservations. Reserved commit spends
its own running ticket at full capacity. Cancellation at start refunds an unused
ticket. Revocation refunds unused tickets immediately and a running ticket
retains its charge until commit or completed rollback.

**Production boundary.** The interpreter wraps the run or debug-resume parent
on its first host call, even when that parent carries isolated authority. The
VM retains its existing register, frame and result cleanup paths. In particular
the active callback signatures alone do not fix the audited production defects.

**Permanent evidence.** `TestInvocationLifetime`, `TestScopedAdoptionIdentity`,
`TestBorrowedManagedReturn` and `TestCallContextParentAndAuthority` check
physical release counts, canonical validation, retained capabilities, fabricated
contexts and Go I/O propagation. `TestAdmissionDuringResourceInspection`,
`TestConcurrentScopedAdopt`, `TestReservationLifetime` and
`TestReservationCancellation` use worker barriers or independent slot probes
to check commit order, refunds and rollback. `TestProductionCallContextKeepsLegacyOwnership`
runs both VM entry points with an active outer context. `TestIsolatedAcquisitionSurvivesProtectedCall`
uses actual FQL recovery and retry with a separate test-host owner. Only a scalar
or error crosses into the legacy VM.

**Remaining producer work.** 2.7f consumes the internal ticket for `sdk.Acquire`,
`AcquireHost` and the developer test harness. 2.7h must migrate `Queryable`,
`QueryFunc` and the default query modifiers together with the callers that read
or materialize their outputs. Iterable and observable providers, collection
factory destinations, and callbacks that yield potentially fresh values need
their borrow or reserved-open choice at the producer. Materializer and debugger
integration belongs to 2.7g, followed by the shared 2.7e cutover. This change
selects no production budget and leaves the defect issues open.

### Paired performance

The base is `b4c281cd`. Both revisions used Go 1.27.4 on the same Apple M2
Max (darwin/arm64), `GOWORK=off` and `GOFLAGS=-mod=readonly`. Prebuilt test
binaries ran five alternating rounds, two samples per revision per round.
Each binary used `-test.run '^$' -test.benchmem -test.benchtime=200ms
-test.count=2 -test.cpu=4`. The selectors were
`^BenchmarkFunctionCall[0-4]?_Full$`,
`^BenchmarkTailCallEliminationExecution$/^Recursive$/^full$`,
`^BenchmarkCallContextHostLoop$` and `^BenchmarkCallContext$`.

The fixed and variadic workloads use the same existing one-call FQL queries.
The host loop performs 128 calls on a cancellable parent. A Go test overlay
supplied the new loop at base with the old function signature. For the scoped
workloads, the base overlay used the same benchmark body with a plain parent
for Go context reads, an owner permit plus deferred revocation for invocation,
and the 2.7c permit's Adopt and Reserve operations. The publish/settle workload
includes handle creation and settlement. The contention workload holds one
reservation while adopting an independent handle, then cancels and settles.
The table gives medians of ten samples.

| Workload | ns/op, base → candidate | Δ time | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| `FunctionCall_Full` | 152.50 → 173.20 | +13.6% | 24 → 40 | 1 → 2 |
| `FunctionCall0_Full` | 126.75 → 147.90 | +16.7% | 24 → 40 | 1 → 2 |
| `FunctionCall1_Full` | 129.60 → 150.85 | +16.4% | 24 → 40 | 1 → 2 |
| `FunctionCall2_Full` | 132.15 → 153.60 | +16.2% | 24 → 40 | 1 → 2 |
| `FunctionCall3_Full` | 135.55 → 157.00 | +15.8% | 24 → 40 | 1 → 2 |
| `FunctionCall4_Full` | 139.00 → 159.50 | +14.7% | 24 → 40 | 1 → 2 |
| `TailCallEliminationExecution/Recursive/full` | 18,675.50 → 18,912.00 | +1.3% | 4136 → 4136 | 258 → 258 |
| `CallContextHostLoop` | 7,688.50 → 7,672.50 | -0.2% | 2168 → 2184 | 132 → 133 |
| `CallContext/GoContext` | 11.13 → 47.69 | +328.5% | 0 → 0 | 0 → 0 |
| `CallContext/InvokeRevoke` | 21.85 → 38.78 | +77.5% | 16 → 72 | 1 → 2 |
| `CallContext/AdoptSettle` | 103.40 → 107.70 | +4.2% | 104 → 104 | 3 → 3 |
| `CallContext/RejectInvalid` | 31.23 → 36.21 | +15.9% | 0 → 0 | 0 → 0 |
| `CallContext/ConcurrentReserveAdopt` | 613.15 → 617.35 | +0.7% | 200 → 200 | 5 → 5 |

The one-call FQL workloads add a 16-byte allocation per host-calling run with
their value-bearing parent. The same allocation covers the entire 128-call
loop. The interpreter constructs the wrapper lazily and reuses it until the
run or debug resume ends. A background parent uses an immutable shared wrapper.
Pooling a mutable wrapper would let a retained Go context observe a later
parent. Direct callers with a stable parent can construct the adapter once.

Go context reads exercise Value, Err and Done together on a live cancellable
parent. The forwarding path costs an additional 36.56 ns for those three reads
and allocates zero bytes. Caching arbitrary values or a successful Err result
would change the parent contract. Creating and revoking a managed invocation
uses a distinct grant and context object. Its two allocations buy an independent
lifetime for retained contexts. Production scalar calls allocate no managed
grant. Benchstat found no significant timing difference for the loop, recursive
execution or concurrent reserve/adopt in this comparison.

The parallel reservation benchmark creates its owner inside the measured
sub-benchmark, with two slots per worker at the active CPU count. On the
reviewed head `4e270101`, `-cpu=128,1` exhausted the parent fixture's budget.
With the per-run owner, `go test ./pkg/internal/invocation -run '^$'
-bench '^BenchmarkCallContext$/^ConcurrentReserveAdopt$' -benchtime=300ms
-count=3` passed with both `-cpu=128,1` and `-cpu=1,128`.

Against `4e270101`, ten paired samples on Go 1.27.4 (Apple M2 Max,
`-cpu=4 -benchtime=200ms -benchmem`) compared the six single-call workloads
and the 128-call loop. Both revisions used 40 B and 2 allocations per
single-call run, and 2,184 B and 133 allocations for the loop. The geometric
mean for the six single-call timings increased by 0.9%. Benchstat found
no significant timing change for any workload. Timing varied substantially
between samples.

## Task 2.7f — SDK-managed resource acquisition

The SDK exposes `Acquire`, `AcquireHost`, and `HostResource`. The helpers
share one reservation path. After an issued permit reserves a slot, the
factory runs outside the account lock. The SDK validates a native acquisition
once and submits the canonical snapshot to reserved admission. Ordinary Go
closers get a new acquisition. A dynamic managed closer supplies its existing
release obligation even through an `io.Closer` return type.

`HostResource` stores the canonical handle alongside its opaque host value.
Shallow copies share the same wrapper identity and canonical state.
`Acquisition()` returns a copy of the handle that continues to identify the
original resource when the wrapper is moved or overwritten. Public close
delegates to the acquisition guard.

A failed factory owns its partial work and the helper refunds its reservation.
A malformed output confers no cleanup authority. After a failed commit, the
canonical guard claims the release action only if the producer still owns it.
The ticket remains charged through a running release. Rollback failures join
the primary error with their original identity intact, including through
`CleanupPanic`. When rollback observes revocation, the helper reports
`ErrOwnershipUnavailable` alongside the factory or commit error and any
release failure. A worker whose commit observed cancellation can therefore
inspect the cancellation cause and a subsequent revocation independently.

`sdktest.NewManagedScope(t, capacity)` runs callbacks against a separate test
owner. Return and panic unwind revoke the individual permit. The owner retains
accepted resources until explicit close or test cleanup. The explicit boundary
returns cleanup failures and test cleanup reports failures for an open scope.
The [extension examples](resource-ownership-examples.md) are compiled and run
from the external SDK test package.

| Permanent tests | Qualification |
| --- | --- |
| `TestAcquireKeepsNativeType`, `TestAcquireHostPreservesValueAndCanonicalIdentity`, `TestAcquireHostReusesDynamicManagedHandle`, `TestHostResourceNilPresentation`, `TestHostResourceHandleSurvivesReordering` | Typed return and target access, ordinary and dynamic managed output, nil-safe presentation, wrapper identity, a stable handle across wrapper reordering, borrowing, and a single physical release. |
| `TestAcquisitionRequiresIssuedAuthorityAndCapacity`, `TestAcquireRefundsFailedFactoryAndAccessor`, `TestAcquireRejectsMalformedOutputWithoutCleanupAuthority`, `TestAcquireRejectsForeignAndSettledOutput` | Pre-open rejection, factory and accessor panics, refund, malformed and typed-nil rejection, and owned or settled handles. |
| `TestAcquireConcurrentFactories`, `TestAcquireConcurrentAliasedOffers`, `TestAcquireNestedIndependentResources`, `TestAcquireCanceledFactoryRollback`, `TestAcquireRevokedAfterCanceledCommit`, `TestAcquireRevokedWorkerRetainsChargeDuringRollback`, `TestAcquireRevokedWorkerPreservesFactoryError` | Final-slot contention, competing canonical claims, nested tickets, cancellation, revocation observed at rollback, cleanup errors, and late rollback retaining the slot through release. |
| `TestManagedScopeRetainsAcceptedResourcesThroughErrorsAndPanics`, `TestManagedScopeCleanupBoundary`, `TestManagedScopeRejectsInvalidCapacity`, `TestResourceProducingFunction`, `TestResourceAuthoringExamples` | Explicit and automatic teardown, exhaustive draining, revocation, and external examples using real files and leases. |
| `TestProductionCallContextKeepsLegacyOwnership` | Normal and debug VM reject both public helpers before invoking a factory. Legacy result cleanup remains authoritative. |

On Go 1.26.9, the focused package command passed.

```sh
go test ./pkg/internal/ownership ./pkg/internal/invocation ./pkg/sdk/... ./pkg/vm
```

The focused race cases passed in ten repetitions.

```sh
go test -race -count=10 -json ./pkg/sdk/... ./pkg/internal/ownership ./pkg/internal/invocation ./pkg/vm \
  -run '^Test(Acqui|HostResource|ManagedScope|Resource(ProducingFunction|AuthoringExamples)|ProductionCallContextKeepsLegacyOwnership|Reservation|ReservedCommit|AdmissionDuringResourceInspection)'
```

Pinned `make fmt` completed with an empty formatting diff. `git diff --check`
passed and all four Go excerpts were checked against the compiled examples.
`make verify-full` passed on the reviewed source in 27.23 s with a warm cache.
It ran the package and integration race suites, security tests, specification
harness, static analysis, and CLI build.

A fresh reviewer checked the complete diff against base policy `93541bfb`.
The first review found that promoted host methods could panic on typed-nil
wrappers and that a late factory error could hide revocation. Nil-safe
delegation now matches `HostValue`, and failed-factory rollback reports
revocation while preserving the factory error. Permanent regressions cover
both paths. A subsequent review of `501578be` reproduced two more failures.
Reversing a slice of host resource values redirected a saved handle to the
second resource. Revoking a permit after a canceled commit hid revocation
from the worker. Both regression tests failed on that revision and each passed
ten times under `-race` with the fixes. The focused race command above passed
all 400 named outcomes. Pinned `make fmt` and `git diff --check` passed.
The sandbox blocked the public engine HTTP test's loopback listener on the
first `make verify-full` run. The full rerun with loopback access passed in
15.70 s on Go 1.26.9 with a warm cache.

The benchmarks at `501578be` used five 300 ms samples with `-benchmem` on Apple M2 Max,
darwin/arm64, Go 1.26.9 and 12 active CPUs. Admission timings include the
synthetic factory and exclude settlement. Cycle timings include both.

| SDK workload | Median ns/op | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Native acquisition | 166.4 | 200 | 5 |
| Ordinary host acquisition | 192.5 | 264 | 6 |
| Managed target through the host helper | 189.6 | 248 | 6 |
| HostValue construction | 15.58 | 32 | 1 |
| HostResource construction | 17.47 | 48 | 1 |
| HostValue copy | 15.69 | 32 | 1 |
| HostResource copy | 17.53 | 48 | 1 |
| Reject an already owned handle | 142.0 | 96 | 2 |
| Acquire and settle | 174.6 | 200 | 5 |
| Acquire and settle concurrently | 875.4 | 200 | 5 |

Run the SDK benchmark with `go test ./pkg/sdk -run '^$' -bench
'^BenchmarkManagedAcquisition$' -benchmem -benchtime=300ms -count=5`.
The inlined host representation keeps construction and copy to one wrapper
allocation each. The extra 16 B for an ordinary closer in the full helper
comes from the bound release action. Rejection spends two allocations on
the existing ticket and its pending-list node. Review of the first
implementation found a duplicate canonical validation step. Submitting the
validated snapshot directly through the same reserved commit removed one
allocation and 8 B per SDK admission or rejection.

A paired run of the SDK benchmark above compared `501578be` with the two
review fixes on the same machine and Go version. The host admission cases
retain the extracted `*runtime.Acquisition` until the batch settles. Giving
that handle independent storage added one 8-byte allocation per extraction.

| Workload | Median ns/op, before → after | B/op, before → after | Allocations/op, before → after |
| --- | ---: | ---: | ---: |
| Ordinary host acquisition with retained handle | 196.4 → 214.5 | 264 → 272 | 6 → 7 |
| Managed host acquisition with retained handle | 200.8 → 209.0 | 248 → 256 | 6 → 7 |
| HostResource construction | 17.77 → 17.92 | 48 → 48 | 1 → 1 |
| HostResource copy | 17.38 → 17.51 | 48 → 48 | 1 → 1 |

Native acquisition measured 168.5 → 174.6 ns/op at 200 B and five
allocations per operation. All eight workloads outside the two retained-handle
cases preserved their allocation counts.

The base controls at `93541bfb` used the following command.

```sh
go test ./pkg/internal/ownership ./pkg/internal/invocation ./pkg/sdk -run '^$' \
  -bench '^(BenchmarkOwnership|BenchmarkCallContext|BenchmarkHostValueMarshalJSON)$/(ReservedCommit|ReserveCancel|Rejected|InvokeRevoke|ConcurrentReserveAdopt)$' \
  -benchmem -benchtime=300ms -count=5
```

The SDK package produced no match under that selector. The final candidate
replayed the matched controls and measured prepared canonical commit.

```sh
go test ./pkg/internal/ownership ./pkg/internal/invocation -run '^$' \
  -bench '^(BenchmarkOwnership|BenchmarkCallContext)$/^(ReservedCommit|ReserveCancel|Rejected|InvokeRevoke|ConcurrentReserveAdopt|ContendedReserveCancel|CommitAcquisition)$' \
  -benchmem -benchtime=300ms -count=5
```

| Primitive | Median ns/op, base → candidate | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Reject over-budget adoption | 45.60 → 38.95 | 0 | 0 |
| Reserve and cancel | 52.74 → 49.48 | 96 | 2 |
| Reserved commit | 102.30 → 79.94 | 112 | 2 |
| Contended reserve and cancel | 130.2 → 124.7 | 7 | 0 |
| Invoke and revoke | 46.01 → 49.90 | 72 | 2 |
| Concurrent reserve and adopt | 902.4 → 837.6 | 200 | 5 |
| Prepared canonical commit | 65.41 on candidate | 112 | 2 |

Existing allocation counts were unchanged. These short local runs characterize
the primitives. Production comparisons are part of 2.7e and 2.7k.

Production VM activation remains in 2.7e together with the applicable
materialization, private producer and teardown work in 2.7g–i. The production
budget default remains a 2.7k decision. The isolated tests add evidence for
the production ownership issues, whose end-to-end qualification is still
pending.

## Task 2.7g — Materialization and retained debugger completion

### Production boundaries

| Boundary | Authority and observable outcome on this revision |
| --- | --- |
| Raw VM success | `finishRunInto` extracts the owned root and detaches pending closers. `Root` lends the value. `vm.Materialize` marks the attempt used before invoking the callback. A successful `Materialized.Closers` list and manual `AdoptValue` or `AdoptCloser` add legacy obligations. A failed conversion discards its returned list. Raw callers own `Close`. |
| Native run and Universal output | Native arms rollback immediately after VM return, runs after-run hooks, then resolves the codec and materializes. Missing codecs can fail before discovery. The raw result closes before detached bytes reach the output. A written prefix survives an encoding failure with unknown length. Collect and Consume deliver terminal causes. Output.Close reports its cleanup component. Universal delegates these operations. |
| JSON, MessagePack, and decorators | The legacy operation caches a value-adoption callback once. It registers roots, list reads, map keys and values, and iterator yields at traversal and abandonment checkpoints. The native visitor also walks stored arrays and objects with cycle protection. Custom codec configuration adds a pre-hook that adopts the visited value. All of these can encounter an external loan. Production still depends on discovery to recover some untracked nested acquisitions. |
| Encoder-private cursor | Both codecs defer cleanup around iteration. The legacy adapter uses source/iterator identity to distinguish self from a distinct closer. A cleanup panic now becomes a structured cleanup error and cannot replace an unwinding read panic. These consumers require the explicit 2.7h grant for budgeted opens and wrappers. |
| Retained debug | Start and admitted resume return VM events through the same completion path. A completed event arms cleanup before terminal bookkeeping, location conversion, reference invalidation, and materialization. Ordinary completion closes the result before after-run hooks. A propagated panic drains the result during unwinding. Failed execution, close while paused, and cancellation use existing execution teardown. Inspection borrows within the stop. Rejected resume preserves handles, admitted resume and termination invalidate them. |
| Result release | The legacy result still owns its ordered closer set. Each release attempt uses the foundation's panic capture, preserving insertion order, stack, payload, and other errors. The result is already closed when callbacks run. Repeated or reentrant result close returns nil. Legacy frame and register teardown still belongs to 2.7i/e. |

### Isolated materializer and activation

[The staged result](../../../pkg/internal/materialization) receives the existing
ledger and budget through `Detach(root, execution)`, which calls `Owner.Handoff`.
Only isolated tests and benchmarks construct it. The typed API destined for
`vm` at activation is:

```go
type Materializer[T any] func(runtime.CallContext, runtime.Value) (T, error)
func Materialize[T any](ctx context.Context, result *Result, fn Materializer[T]) (T, error)
func (result *Result) Adopt(resource runtime.ManagedResource) error
```

The callback borrows the root and receives one invocation permit. It can admit
a producer-owned handle or reserve a factory using `sdk.Acquire` or
`sdk.AcquireHost`. A repeated same-owner admission costs zero. Cancellation,
invalid handles, conflicting owners, and exhausted capacity use the existing
invocation errors. The typed return conveys data. Accepted obligations survive
an error or panic. Returning or unwinding revokes the capability. The result
drains in reverse acceptance order. Direct adoption requires the raw result
and transfer authority. The owner credential stays private.

[The staged encoder](../../../pkg/engine/internal/session/detached_output.go)
masks inherited legacy discovery once, keeps configured codec hooks and shares
the native detached-byte and partial-error path. A host map may replace its
visitor context. Nested hooks keep that context's presentation values and
cancellation lifetime. A replaced Go context has no admission capability.
A codec creating resources keeps the originally issued call context for
admission, as it would when deriving a context for I/O. A visit, alias, custom
marshaler input, or opaque host reference supplies no ownership. The isolated
built-ins stop before calling a legacy iterable's factory, even if a host map
substitutes the visitor context. An independent cursor could already be open
by the time `Iterate` returns.

* **2.7h** replaced this cursor-open gate with the producer's explicit loan or
  reserved private open (`TestDetachedEncodingHonorsCursorGrants`,
  `TestExplicitOpenIteratorHonorsCursorGrants`). The private grant settles at
  encoder exit, including errors, cancellation, and panic.
* **2.7i** supplies secondary cleanup reporting when a primary panic propagates,
  plus general session, VM, and pool fault isolation. The result-specific fixes
  preserve the primary payload. The unwinding boundary currently has no channel
  for a secondary cleanup failure.
* **2.7e** registers producers before publication, hands the execution owner to
  the detached result, and switches native and debugger services to this encoder.
  In the same change remove the legacy result closer set and compensating
  adoptions, promote the staged signatures, migrate callers and test harnesses,
  and remove the codec adoption context, visitor, checkpoints and custom pre-hook.
  Retain presentation hooks, writer checks, traversal cancellation and cycle
  handling. An isolated scope cannot be attached to a legacy production result.

[OW-22 / #1144](https://github.com/MontFerret/ferret/issues/1144) has a production
regression using a real compiled program and a panicking marshaler. The base
recorded one open, one read and zero releases before debugger close. Native
and debug now record one of each before session teardown across success,
returned errors and propagated panics, including faulting releases.
[OW-04 / #1133](https://github.com/MontFerret/ferret/issues/1133) remains open
until the production switch. Track embedding and release migration in
[#1079](https://github.com/MontFerret/ferret/issues/1079) and cleanup reporting
in [#1081](https://github.com/MontFerret/ferret/issues/1081). Keep the original
audit replays pinned to their historical revision. Public website migration
belongs to 2.7l.

### Regression and performance evidence

* [Public debugger and native replay](../../../materialization_lifecycle_test.go) covers the nine marshaler/closer success, error, and panic pairs per embedding. [Boundary controls](../../../materialization_boundaries_test.go) compare borrowed and fresh origins at None, Basic and Full for raw/native/Universal, and effective None for debug. The missing-codec control bypasses legacy discovery. Two overlapping real VM results remain independently readable after VM reuse and shutdown.
* [Isolated result regressions](../../../pkg/internal/materialization/result_test.go) track physical opens and releases, reverse order, alias charges, late factory rollback and budget readmission. [Encoder regressions](../../../pkg/engine/internal/session/detached_output_test.go) exercise map keys, aliases, opaque loans, canceled and partial conversion, decoration, registered resources and replacement visitor contexts. A known borrowed cursor's yield is covered directly. Built-in cursor-grant traversal awaits 2.7h.
* Production controls also exercise raw release order and reentry, owned cursor read/close panic precedence, debugger termination while running or paused, rejected/admitted resume, and the output's partial-content and cleanup/error timing contracts.

Compared base `3b60c009` and code candidate `b8c318da` on Darwin/arm64,
Apple M2 Max, Go 1.27.4. The production benchmarks run the same workloads and
fixtures in each checkout. Each cell gives median **ns/op / B/op / allocs/op**.
Six samples per workload alternated base-first and candidate-first order.
The small collection has two integers. The nested collection contains 256
distinct small arrays. The alias case repeats one small array 256 times.
For the twelve materialization rows, production includes VM execution and
result close. The corresponding isolated workload creates an account, hands
off the same root, encodes and drains it. Cursor rows measure direct codec
encoding. Raw cleanup admits and closes a resource without running a VM.
The SDK row measures acquisition during typed conversion and subsequent drain.
The isolated timings cannot establish a production speedup.

| Workload | Base | Candidate | Time delta | Isolated target |
| --- | ---: | ---: | ---: | ---: |
| JSON cursor/borrowed/Buffer | 25,754 / 6,148 / 768 | 25,960.5 / 6,148 / 768 | +0.8% | — |
| JSON cursor/borrowed/Discard | 26,772.5 / 6,147 / 768 | 26,800.5 / 6,146.5 / 768 | +0.1% | — |
| JSON cursor/owned/Buffer | 25,883.5 / 6,148 / 768 | 25,825.5 / 6,148 / 768 | -0.2% | — |
| JSON cursor/owned/Discard | 26,885.5 / 6,147 / 768 | 27,091 / 6,146.5 / 768 | +0.8% | — |
| MsgPack cursor/borrowed/Buffer | 26,830 / 65,962.5 / 781 | 26,683.5 / 65,963 / 781 | -0.5% | — |
| MsgPack cursor/borrowed/Discard | 26,380.5 / 65,962 / 781 | 25,798 / 65,962 / 781 | -2.2% | — |
| MsgPack cursor/owned/Buffer | 26,948.5 / 65,964 / 781 | 26,868.5 / 65,963 / 781 | -0.3% | — |
| MsgPack cursor/owned/Discard | 25,928 / 65,961.5 / 781 | 26,053.5 / 65,962 / 781 | +0.5% | — |
| Raw result cleanup | 86.1 / 56 / 2 | 92.6 / 56 / 2 | +7.5% | — |
| decorated/alias | 63,183 / 14,204.5 / 31 | 65,769 / 14,205 / 31 | +4.1% | 16,316.5 / 4,602 / 20 |
| decorated/nested | 122,183.5 / 41,086.5 / 44 | 126,968 / 41,086 / 44 | +3.9% | 16,173 / 4,602 / 20 |
| decorated/scalar | 603 / 640 / 15 | 625.5 / 640 / 15 | +3.7% | 458.2 / 632 / 15 |
| decorated/small | 1,003 / 944 / 19 | 1,055.5 / 944 / 19 | +5.2% | 506.3 / 632 / 15 |
| json/alias | 26,970 / 13,989 / 25 | 27,185.5 / 13,989 / 25 | +0.8% | 14,587 / 4,426 / 16 |
| json/nested | 47,938 / 40,874 / 38 | 48,992.5 / 40,873 / 38 | +2.2% | 14,469 / 4,426 / 16 |
| json/scalar | 446.4 / 424 / 9 | 458.8 / 424 / 9 | +2.8% | 382.7 / 456 / 11 |
| json/small | 699.1 / 728 / 13 | 715.4 / 728 / 13 | +2.3% | 425.5 / 456 / 11 |
| msgpack/alias | 18,875 / 11,939.5 / 24 | 19,669.5 / 11,939.5 / 24 | +4.2% | 9,339 / 2,377 / 15 |
| msgpack/nested | 40,031.5 / 38,825 / 37 | 40,725.5 / 38,825 / 37 | +1.7% | 9,235.5 / 2,377 / 15 |
| msgpack/scalar | 469.4 / 424 / 9 | 476.4 / 424 / 9 | +1.5% | 398.2 / 456 / 11 |
| msgpack/small | 701.7 / 728 / 13 | 719.2 / 728 / 13 | +2.5% | 420.7 / 456 / 11 |
| SDK acquisition and result drain | — | — | — | 283.9 / 496 / 13 |

Production materialization's time geomean increased 2.9% with stable allocation
counts. A longer six-pair check of the small decorated case did not reproduce
the initial +5.2% (1,047 vs 1,044 ns/op, 944 B/op and 19 allocs/op,
benchstat p=0.619). The raw cleanup benchmark includes one canonical acquisition
and an individually guarded legacy release. The measured cost increased by
6.5 ns/op with equal allocations. The eight iterator comparisons had no
statistically distinguishable timing change. The target's lower allocation
counts on large containers accompany the removal of recursive discovery.

Reproduction uses the candidate's `materialization_bench_test.go` and
`result_cleanup_bench_test.go` fixtures on the baseline as well. Build the
three package test binaries with `go test -c`, then run each revision in
alternating order six times with the following test-binary arguments:

```sh
-test.run '^$' -test.bench 'Benchmark(DetachedResultCleanup|CodecIterable|ProductionMaterialization)$' -test.benchmem -test.benchtime=150ms -test.count=1
```

The packages are `./pkg/vm`, `./pkg/encoding`, and
`./pkg/engine/internal/session`. For isolated measurements on the session binary
use `-test.bench 'Benchmark(IsolatedMaterialization|MaterializerAcquisition)$'`
and `-test.count=6`. The longer decorated repeat uses
`-test.bench '^BenchmarkProductionMaterialization$/^decorated$/^small$'` and
`-test.benchtime=500ms`.

### Independent review

The reviewer applied the policy at `3b60c009` to the complete diff starting at
`45bf57a2`. Independent Go overlays reproduced a host map redirecting admission
to a foreign account in both formats, and a custom parent's lost AfterFunc hook.
The first context fix at `9e2ff1b6` also discarded visitor-specific presentation
values. The final candidate preserves the visitor's I/O context, masks foreign
authority, forwards optional AfterFunc, and retains the original call capability
for explicit acquisition. The reviewer passed five race-enabled probe groups
including cancellation cause and non-comparable parents. Historical codec tests
also detected a second ownership lookup in the initial candidate. Binding the
policy once at operation entry restored those tests without changing expectations.

Local verification of the final code at `b8c318da` passed. The following
commands used the repository toolchain on the benchmark host:

```sh
go test . ./pkg/internal/{materialization,ownership,invocation,encodingownership} ./pkg/vm/... ./pkg/encoding/... ./pkg/engine/... ./pkg/sdk/... ./pkg/debugger ./uapi
go test -race . ./pkg/internal/{materialization,ownership,invocation,encodingownership} ./pkg/vm/... ./pkg/encoding/... ./pkg/engine/... ./pkg/sdk/... ./pkg/debugger ./uapi
make fmt
make verify-full
git diff --check 3b60c009
```

The full target also exercised the race-enabled integration suite, compatibility
and tool modules, specification harness, lint, and CLI build. An independent
comparison against the six-sample logs verified all 22 benchmark rows.

### Task 2.7l — Public Go documentation migration

Publish one coordinated website update after ownership activation and
qualification are included in a released Core version. Pin and compile all
published Go examples against that release.

| Go documentation | Required change |
| --- | --- |
| **Custom Functions** | Migrate callback signatures, direct calls, and typed binders to `CallContext`. Explain when admission authority is available. |
| **Host Values** | Document explicit acquisition and borrowing, `HostResource` copies, canonical handles, and authorized adoption. Replace legacy cleanup and materialization guidance with the qualified behavior. |
| **Executing** and **Output** | Explain execution and raw result ownership, embedding lifetimes, materialization, and when cleanup failures are observable through Native outputs. |
| **Modules** and **Develop a Ferret module** | Distinguish module lifecycle hooks from acquired execution resources. Update the extension walkthrough and show isolated `sdktest` scope testing. |

## Task 2.7h — Operation-local resource management

### Producer contracts

Producers declare how an operation obtains a resource before anything opens.
`runtime.CursorProvider.CursorGrant` returns `BorrowedCursor(iter)` for an
iterator the producer keeps responsibility for, or `FreshCursor(factory)` for an
independent cursor. `runtime.StreamProvider.StreamGrant` does the same for
subscriptions with `BorrowedStream` and `FreshStream`; an `Observable` without
the declaration subscribes afresh, so its `Subscribe` is the fresh factory.
`runtime.DestinationProvider.Destination` declares `PlainDestination` or
`ManagedDestination` for a collection factory. `runtime.ManagedQueryable` and
`ManagedQueryFunc` receive `CallContext` so a query producer can publish a
fresh result through `Adopt`; the `DefaultQuery*With` helpers never settle a
returned list. `Iterable`, `Observable`, `Factory` and `Queryable` are
unchanged; an undeclared `Iterate` result is a loan.

Consumers resolve grants with `runtime.OpenCursor`, `OpenScopedCursor(scope,
ctx, source)`, `OpenStream`, `OpenScopedStream` and `BuildCollection`. A fresh
grant under issued authority reserves one slot of the enclosing account through
`Permit.Private`, runs the factory, commits the output's canonical acquisition
(a `ManagedResource` handle, otherwise the output's `Close`) into a private
scope, and settles or publishes it through `Cursor.Close`/`Publish` and
`OpenedStream.Close`/`Publish`. A foreign, settled or release-free output is
rejected without release and the reservation is refunded. Without issued
authority the operation owns a private account of one: the cursor is still
settled exactly once and `Publish` returns `ErrOwnershipUnavailable`. Resolving
a grant on a cancelled context refunds before the factory. The scope that
authorizes a fresh grant keeps deciding revocation and cancellation for it, and
a context merely derived from an issued one is refused instead of becoming
standalone; see [Task 2.7h.1](#task-27h1--invocation-authority-of-private-operations).
`IsIteratorEOF` is
the single exhaustion rule. `OpenedStream.Iterator` returns a reading cursor
that shares the grant. Consumers detect a declaration with `CursorProviderOf`
and prefer it, so a type that embeds a `CursorProvider` and overrides `Iterate`
must override `CursorGrant`; the native collections therefore stay undeclared.
A `CursorForwarder` such as `sdk.IterableValue` is declared only when its
wrapped source is, so a wrapper never turns an undeclared source into a loan.

### Migration inventory

| Producer | Classification | Consumers | Change |
| --- | --- | --- | --- |
| `*runtime.Array`, `*Object`, `*Range`, VM collectors, sorters, `DataSet`, `FastObject`, `sdk.SliceView`, `sdk.MapView` | Borrowed (fresh in-memory iterator, no resource) | all | Undeclared: `Iterate` is a loan everywhere. No change. |
| `sdk.IteratorValue` | Borrowed (lends the wrapped host iterator) | `ForEach`, SDK decode, VM FOR, codecs | Declares `BorrowedCursor(target)`. Traversals no longer close a host iterator wrapped in it. |
| `sdk.IterableValue` | Mixed (forwards the target) | same | `CursorForwarder`: forwards a declared target's grant. An undeclared target stays undeclared (`CursorProviderOf`), its grant is never resolved and it keeps the alpha consumer rules below. |
| Host iterables that open a physical cursor in `Iterate` | Private acquisition | same | Must declare `FreshCursor`; undeclared ones keep the alpha consumer rules below until 2.7e (#1079). |
| `runtime.StreamIterator` | Wrapper | VM WAITFOR | Borrows the stream when created by `OpenedStream.Iterator`; the public constructor keeps closing its stream. |
| `Observable.Subscribe` | Private acquisition (fresh per call) | VM `OpStream`, `OpStreamGroup`, `OpenStream` | Production VM owns the `StreamValue`; its reading cursor shares one lease (#1136). `OpenStream` treats `Subscribe` as the fresh factory. |
| `Factory.New` on `Array`, `Object`, `DataSet`, `FastObject` | Plain destination | Reverse, Shuffle, immutable Merge | `BuildCollection` arms rollback only when the destination is closable; in-memory destinations never touch the budget. |
| Host factories with closable destinations | Private acquisition, published on success | same | Owned by the operation from `New` until return; rolled back once on error or panic (#1143); a `ManagedDestination` declaration is reserved and published under issued authority. |
| `Queryable` implementations (test mocks only in tree) | Borrowed or fresh per producer | VM `applyQuery*`, default modifiers | `ManagedQueryable` staged; VM dispatch unchanged. |

| Consumer | Declared grant | Undeclared iterator until 2.7e |
| --- | --- | --- |
| `runtime.ForEach` | honored; deferred settlement (#1140) | closable iterator released once (`forEachUndeclared`) |
| `ToList`, `ToMap`, `ToInt`, `ToFloat` | honored; one settlement, read and release causes joined (#1135) | loan, as before |
| SDK decode (`pkg/sdk/decode_cursor.go`) | honored | closable iterator released once |
| Codec explicit traversal (`codecutil.OpenIterator`) | honored; authority from the operation's issued context, visitor context to the producer | loan (replaces the 2.7g rejection) |
| Codec legacy traversal | unchanged identity rule | unchanged |
| VM `OpIter` (`openLoopIterator`) | borrowed grant → untracked loop state; fresh grant → legacy `Iterate` + `WrapIterator` | legacy `WrapIterator` |
| VM `OpStream`/`OpStreamIter` | n/a | VM-owned `StreamValue`; one shared lease |

### Production and staged paths

Production changes: all-causes exhaustion in the VM, the conversions and SDK
decode (#1138); the shared stream lease (#1136); deferred cursor settlement in
`ForEach` and the conversions (#1140, #1135 for declared producers); the VM
loop honoring borrowed declarations and the SDK wrapper declarations (#1134
for declared producers); `BuildCollection` rollback on error and panic in
Reverse, Shuffle and immutable Merge (#1143); the explicit codec path taking
cursor grants (reachable only through `session.MaterializeDetached`).

Staged and inactive: `data.CursorIterator` (activation target for `OpIter`),
`openStreamGroup` in `pkg/vm` (reserve per arm, reverse rollback of opened
arms; activation target for `OpStreamGroup`), `OpenStream`/`StreamProvider`
(no production caller), the managed destination path of `BuildCollection`
(runs only under issued authority), `ManagedQueryable` and the `DefaultQuery*With`
helpers (no VM dispatch; `TypeOf` still classifies by `Queryable`). Fresh
cursor budget enforcement is isolated evidence until production contexts carry
authority.

Legacy cleanup paths to remove at activation: `forEachUndeclared`, the legacy
branch of `openDecodeCursor`, `data.WrapIterator` for fresh and undeclared
iterators in `openLoopIterator`, the VM-owned `StreamValue`/`StreamGroupValue`
wrappers in favor of `OpenStream` grants, `codecutil.NewIterator`'s identity
rule, the standalone private owner inside a VM execution, and the VM's
produced-register tracking of host-returned destinations so a published
destination is not double-owned.

### Permanent evidence

| Issue | Permanent tests |
| --- | --- |
| [#1134](https://github.com/MontFerret/ferret/issues/1134) | `TestBorrowedCursorGrantsAreLoans`, `TestUndeclaredIteratorIsLoanToOpenCursor`, `TestForLoopHonorsBorrowedCursorDeclarations` (None/Basic/Full), `TestSDKWrappersDeclareCursorGrants`, `TestCursorProviderOfHonorsForwarders`, `TestForLoopSeesThroughIterableValue` (None/Basic/Full), `TestDecodeHonorsCursorGrants/borrowed self is not closed`, `TestDecodeHonorsCursorGrants/undeclared target through IterableValue keeps the alpha release`, `TestExplicitOpenIteratorHonorsCursorGrants`, `TestDetachedEncodingHonorsCursorGrants/undeclared loan`. Undeclared self-iterators keep the alpha release in `TestDecodeIteratorFailuresAndCancellation` and `TestForLoopHonorsBorrowedCursorDeclarations/undeclared *` until 2.7e. |
| [#1135](https://github.com/MontFerret/ferret/issues/1135) | `TestFreshCursorStandaloneSettlesOnEveryExit` over ForEach, ToList, ToMap, ToInt, ToFloat and OpenCursor (exhaustion, read error, read and release errors, release error, panicking read, joined exhaustion). |
| [#1136](https://github.com/MontFerret/ferret/issues/1136) | `TestWaitForSubscriptionClosesOnce` (match, exhaustion, timeout with handler, failing timeout, read error, cancellation, recovered and propagated read panic; None/Basic/Full; fail-on-second-close stream), `TestStreamValueSharesOneLeaseWithItsCursors`, `TestStreamLeaseReportsReleaseFailureOnce`, `TestOpenStreamOwnsLegacySubscriptionOnce`, `TestOpenStreamHonorsDeclarations`, `TestOpenStreamReservesUnderIssuedAuthority`, `TestManagedStreamGroupOpensEachArmOnce`. |
| [#1138](https://github.com/MontFerret/ferret/issues/1138) | `TestIsIteratorEOF`, `TestIterationPreservesFaultJoinedWithEOF`, `TestTimedIterationPreservesFaultJoinedWithEOF` (None/Basic/Full), `TestDecodeHonorsCursorGrants/wrapped exhaustion ends decoding`, `TestFreshCursorStandaloneSettlesOnEveryExit/*/joined exhaustion`. |
| [#1140](https://github.com/MontFerret/ferret/issues/1140) | `TestFreshCursorStandaloneSettlesOnEveryExit/*/panicking read`, `TestFreshCursorCleanupPanicBecomesError`, `TestFreshCursorStandaloneEarlyExitAndCallbackFailure`. |
| [#1143](https://github.com/MontFerret/ferret/issues/1143) | `TestBuildCollectionRollsBackOnErrorAndPanic`, `TestReverseReleasesDestinationOnPopulationPanic`, `TestShuffleReleasesDestinationOnPopulationPanic`, `TestMergeReleasesDestinationOnPopulationPanic`, `TestBuildCollectionManagedDestination`. |
| [#1079](https://github.com/MontFerret/ferret/issues/1079) | `TestFreshCursorRejectsMalformedFactoryOutput` (foreign, settled, release-free and nil outputs), `TestFreshCursorRejectsBeforeTheFactoryRuns`, `TestCursorGrantExample` (compiled producer example), `TestManagedDefaultQueryModifiers`. |
| [#1081](https://github.com/MontFerret/ferret/issues/1081) | `TestFreshCursorUnderIssuedAuthority` (reserve before factory, limit rejection without factory, borrowed traversal at capacity, publish and release once, publish after handoff), `TestRepeatedFreshTraversalsReleasePromptly` (peak one), `TestPrivateScopeCyclesPlateau`, `TestPermitPrivateScope`, `TestPermitPrivateRequiresAuthority`, `TestIssuedAuthorityIsNotPromotedThroughDerivedContexts`, `TestDetachedEncodingHonorsCursorGrants/fresh grant at capacity`, `TestForEachBorrowedPathAllocations`. |

### Verification

The candidate `100423ca` was verified on Darwin 25.6.0 (arm64, Apple M2 Max)
with Go 1.27.4 and the pinned repository tools.

| Command | Outcome | Exit | Wall time | Evidence or reason |
| --- | --- | --- | --- | --- |
| `go test` on the owning packages (`./pkg/runtime ./pkg/internal/... ./pkg/sdk/... ./pkg/encoding/... ./pkg/engine/internal/session ./pkg/vm/... ./pkg/stdlib/...`) | Pass | `0` | per package in the log | All packages `ok` after each step. |
| `go test -race -count=10` on the 2.7h selector (see below) over eleven packages | Pass | `0` | 5.6 s wall | 43 named tests and 182 subtests selected, zero skipped, zero failures in each of ten repetitions. |
| `make fmt` then `git diff --check` | Pass | `0` | — | `fieldalignment` reordered the new table structs; the tables use keyed literals. The second run rewrote nothing. |
| `make verify-full` in a clean worktree of the candidate | Pass | `0` | 3 min 2 s | Race-enabled package and integration suites, security tests, specification harness, static analysis, lint and CLI build (91 `ok` packages). |
| `make verify-full` in the development checkout | Fail at `lint` | `2` | 2 min 46 s | `revive` reports 216 `unreachable-code` findings in `bin/website-output-docs/core-snapshot/pkg/parser/fql/*.go`, a git-ignored website snapshot present only in that checkout; the base revision's clean worktree lints cleanly and the candidate's clean worktree passes. Every test stage passed before lint. |

The race selector was
`^Test(OpenCursor|OpenScopedCursor|ForEach|BorrowedCursor|UndeclaredIterator|FreshCursor|RepeatedFresh|NativeCollections|BuildCollection|ManagedDefaultQuery|OpenStream|IsIteratorEOF|PermitPrivate|PrivateScopeCycles|IssuedAuthority|DecodeHonors|SDKWrappers|CursorGrantExample|WaitForSubscription|IterationPreserves|TimedIteration|ForLoopHonors|ManagedStreamGroup|CursorIterator|StreamValueShares|StreamLease|ExplicitOpenIterator|DetachedEncodingHonors|Reverse.*Panic|Shuffle.*Panic|Merge.*Panic)`.
`go list -deps ./pkg/runtime` shows `pkg/internal/ownership` as the only
ownership-related internal dependency of the runtime; the invocation package is
not imported. `TestForEachBorrowedPathAllocations` holds `ForEach` over a native
array to its single iterator allocation, and escape analysis of the borrowed
`OpenCursor` path reports heap allocation only for the joined error on the
failure branch.

### Paired performance

Base `2d3b4a43` and the candidate were built as test binaries (`go test -c`) on
Darwin/arm64 (Apple M2 Max, Go 1.27.4) and run in five alternating rounds with
`-test.benchmem -test.benchtime=200ms -test.count=1 -test.cpu=4`, giving five
samples per side per workload; `benchstat` compared them. The new runtime
benchmarks ran at base through a Go overlay that expresses the same workloads
with the alpha `Iterate` contract. Packages: `pkg/runtime`, `pkg/encoding`,
`pkg/sdk`, `pkg/stdlib/{collections,random,objects}`,
`pkg/engine/internal/session`, `pkg/vm` and `test/benchmarks`.

A first pass found three attributable allocation costs, all removed before the
final pass: `BuildCollection` eagerly allocated a rollback acquisition on
success (+2 allocs on small host merges), the stream lease was a separate
allocation (+1 alloc per singular WAITFOR) and `IsIteratorEOF` paid a type
switch per successful read (+0.3 ns per element in `ToList` and FOR). After the
fixes every allocs/op row equals base, B/op is unchanged except singular
WAITFOR (+56 B, the lease embedded in the stream value), and `ForEachArray`,
`ToListIterable`, `IteratorEOF`, FOR, spread, WAITFOR, codec iteration, SDK
decoding and isolated materialization have no statistically significant
timing change (benchstat `~`, n=5).

| Workload | Base | Candidate | Note |
| --- | ---: | ---: | --- |
| `ForEachArray` (ns/op, allocs) | 6,960 / 769 | 6,867 / 769 | undeclared loan path |
| `ForEachCursor/borrowed` | — | 7,172 / 769 | declared loan, same allocations |
| `ForEachCursor/fresh/standalone` | — | 7,482 / 782 | peak live 1 |
| `ForEachCursor/fresh/scoped` | — | 7,501 / 780 | peak live 1 |
| `PrivateCursorCycle` | — | 280 ns, 568 B, 12 allocs | open and settle, peak live 1 |
| `ToListIterable` | 11,140 / 778 | 11,020 / 778 | |
| `ForResultRequired_Full` | 725,800 | 716,700 | |
| `WaitForEventPresent_Full` | 896 ns, 592 B, 11 | 907 ns, 648 B, 11 | lease embedded |
| `DetachedCursorEncoding/borrowed` | — | 6,554 / 17 | explicit codec path |
| `DetachedCursorEncoding/fresh` | — | 6,722 / 27 | reserved against the result account |
| `ConfiguredMapMerge/shallow/size=0` | 185 ns / 9 | 217 ns / 9 | see below |
| `Collections/ReverseNative` | 3,430 ns / 2 | 3,691 ns / 2 | see below |

Two timing deltas remained repeatable over ten paired samples: native Reverse
(+7.6%) and `ConfiguredMapMerge` at sizes 0 and 1 (+15% and +10%, about 30 ns).
A micro-benchmark puts `BuildCollection`'s fixed cost at roughly 30 ns per
call over a direct `New` and fill loop. The remaining Reverse delta is layout:
`Collections/IncludesContainable`, which executes no changed code, moved by the
same +4% to +5% in every pass, and a candidate binary with the pre-change
`reverse.go` overlaid still differs from the candidate by that band on both
workloads. `Collections/IncludesEarly` pays about 2 ns for the `CursorProvider`
check in `ForEach`. Repeated private traversal held peak live acquisitions at
one for 1,000 iterations (`TestRepeatedFreshTraversalsReleasePromptly`) and
20,000 scope cycles left no ledger or pending storage behind
(`TestPrivateScopeCyclesPlateau`).

### Independent review

A fresh-context reviewer applied the policy at base `2d3b4a43` to the complete
diff of candidate `100423ca` (68 files). It traced ownership and aliasing,
acquisition and rollback, cleanup on failure, cancellation and panic, the
production activation boundary and the documentation against the owning
sources, and found no blocking or should-fix issue. Its five nits and their
dispositions:

1. `TestForEachBorrowedPathAllocations` exercised only the undeclared native
   array. Fixed: the test now also measures a declared `BorrowedCursor` grant,
   and both stay at the producer's single iterator allocation.
2. The destination rollback comment understated that a destination another
   owner already holds reports `ErrAcquisitionOwned` with the primary error.
   Fixed: the comment states that the guard reports, not releases, such a
   destination because its factory broke the `New` contract.
3. `openLoopIterator` fell through to the legacy `Iterate` on an invalid zero
   grant while `OpenCursor` rejects it. Fixed: `CursorGrant.Fresh` was added and
   the loop opener returns `ErrInvalidAcquisition` for a grant that is neither
   borrowed nor fresh.
4. A `ManagedResource` whose accessors panic after a successful factory leaves
   the fresh output with the producer; the reservation is refunded. Kept: the
   specification assigns recovery to the producer in that case.
5. The `IterableValue.CursorGrant` comment now states that an undeclared
   target's `Iterate` runs at grant time, its iterator is lent, and a host whose
   `Iterate` opens a physical cursor must implement `CursorProvider` itself.
   Superseded by the follow-up review below.

The reviewer also noted the pre-existing `ToInt`/`ToFloat` retry on a persistent
non-terminal read error, which this change leaves in place and whose test
cases skip those two conversions. After the review the first benchmark pass
led to three allocation fixes (no eager rollback acquisition in
`BuildCollection`, the stream lease embedded in `StreamValue`, a nil fast path
in `IsIteratorEOF`); the owning packages, the race selector and `make fmt`
were rerun on the amended candidate.

A follow-up review of `dcc7b89c` found that `sdk.IterableValue` turned an
undeclared target into a loan. Its `CursorGrant` ran the target's `Iterate`
during resolution and lent the result. That contradicted the rule that resolving
a grant acquires nothing and the decision that undeclared producers keep each
consumer's alpha cleanup rule until 2.7e. A distinct closable cursor opened by
such a host was therefore no longer released by `ForEach`, SDK decoding or the
VM loop. Fixed: `runtime.CursorForwarder` lets a wrapper report whether its
source declares a grant, `runtime.CursorProviderOf` replaces the
`CursorProvider` assertion in `OpenScopedCursor`, `ForEach`, `openDecodeCursor`
and `openLoopIterator`, and `IterableValue` forwards a declared target's grant
while an undeclared target stays undeclared. A direct `CursorGrant` call on an
undeclared target returns `ErrInvalidOperation` without running `Iterate`.
`TestCursorProviderOfHonorsForwarders`,
`TestSDKWrappersDeclareCursorGrants`, `TestForLoopSeesThroughIterableValue` and
`TestDecodeHonorsCursorGrants/undeclared target through IterableValue keeps the
alpha release` cover it; the SDK, decode and VM cases fail against the previous
wrapper.

### Task 2.7h.1 — Invocation authority of private operations

A review of `ddda5bbd` reproduced three gaps in the operation-local machinery.
The governing rule is that a private operation keeps the admission restrictions
of the invocation that authorized it while sharing the enclosing owner's
budget, and that changing the context used for presentation or I/O neither
extends authority, hides authoritative cancellation nor creates a replacement
budget. The correction starts at `ddda5bbd`; the branch had not advanced.

| Finding at `ddda5bbd` | Cause | Correction |
| --- | --- | --- |
| A private operation kept admission and publication after its invocation returned. `Cursor.Publish` succeeded after the callback, and a factory finishing after revocation committed and could publish. | `Permit.Private` created a child of the execution scope with no link to the issuing grant, so `Permit.Revoke` did not reach it. | A private scope records the grant that opened it as its `origin`. `scope.active` requires that grant to be unrevoked, which gates reservation, factory start, adoption, commitment and `Owner.Publish` under the account lock. `Permit.Revoke` now refunds the scope's unused reservations and detaches its running ones, which keep their charge until `rollback` has finished the release. `Settle` and `Drain` do not consult the origin, so an accepted acquisition is still settled once by its private owner. `seal` clears the link. |
| A separate producer or visitor context bypassed the invocation's cancellation: `OpenScopedCursor(call, context.Background(), source)` ran the factory under a canceled call. | The operation reserved through a permit built from the producer context only. | `grant.check` consults the origin's cancellation before the operation's own context, `Permit.Private` checks it at scope creation and `Owner.Publish` at publication. The rejecting context is returned out of the lock with the outcome, so the error carries that context's `Err` and cause. Revocation still precedes cancellation. |
| Standard context derivation turned a managed operation into a standalone one with its own account, and sent a `ManagedDestination` down the unreserved path. | `privateScope` and `BuildCollection` classified the scope by a `permitHolder` type assertion that a derived context fails. | An issued call context answers a managed-origin marker through `Value` (`ownership.DerivesFromManaged`). The marker is no permit. `admissionOf` in `pkg/runtime/cursor.go` classifies the scope as issued, lost or standalone for cursors, streams and managed destinations, and a lost scope returns `ErrOwnershipUnavailable` before any factory. `runtime.NewDirectCallContext` hides the marker and so declares the standalone boundary that production VM callbacks rely on until 2.7e. |

| Scope of a fresh operation | Behavior |
| --- | --- |
| Go call with no Ferret owner, or a direct call context and contexts derived beneath it | Standalone account of one, settled locally, `Publish` returns `ErrOwnershipUnavailable` |
| Active issued scope with capacity | Reserves against the enclosing account |
| Active issued scope at capacity | `ErrAcquisitionLimit` before the factory |
| Revoked issued scope | `ErrOwnershipUnavailable` before the factory |
| Canceled issued scope | The scope's cancellation and cause before the factory, also with an uncanceled or `WithoutCancel` producer context |
| Context derived from an issued scope and still reaching it through `Value` (`WithValue`, `WithCancel`, `WithTimeout`, `WithDeadline`, `WithoutCancel`, nested, a wrapper embedding the call context) | `ErrOwnershipUnavailable` before the factory, at capacity, with capacity and after revocation, whichever context the producer would receive |
| Context that does not reach an issued scope through `Value` (unrelated context inside a managed callback, nil scope, wrapper that does not forward `Value`) | Standalone, as in the first row. Derivation is detected; this is not a containment boundary |
| Original issued scope with a derived producer context (`OpenScopedCursor(call, derived, source)`) | Original account and restrictions; the producer receives the derived context |
| Borrowed or undeclared grant | Loan under every scope above, with no charge and no release obligation |

`BuildCollection` follows the same table for a `ManagedDestination`, except
that it has no scoped form, and never consults authority for a plain
destination. The explicit codec traversal already separated the operation
context from the visitor context; it now also takes cancellation and revocation
from the operation context. `ForEach`, the conversions (`ToList`, `ToMap`,
`ToInt`, `ToFloat`) and SDK decoding have no scoped form either: under a derived
managed context they refuse a declared fresh source, and a managed callback
passes them its call context. A scoped form for these is left to Task 2.7e.

Permanent regressions. "Before" is the outcome of the same test at `ddda5bbd`.

| Reproduction | Permanent tests | Before | After |
| --- | --- | --- | --- |
| A. Publication after invocation return | `TestPrivateOperationCannotPublishAfterInvocationReturn/{cursor,stream}` (no goroutines), `TestPrivateScopeEndsWithItsPermit` | `publish after return = <nil>` | `ErrOwnershipUnavailable`; the slot stays charged, a later invocation cannot publish it, local close releases once |
| B. Factory completion after revocation | `TestFreshFactoryCompletingAfterRevocationIsRolledBack/{cursor,stream}`, `TestPrivateScopeEndsWithItsPermit` | output committed, no rollback | `ErrOwnershipUnavailable`, one rollback; a probe invocation is refused with `ErrAcquisitionLimit` while the factory runs and while the release callback is blocked, and reserves after it returns |
| C. Canceled authority with an uncanceled visitor context | `TestCanceledAuthorityRejectsBeforeTheFactoryRuns/{cursor,stream}/*` (canceled and expired parent, background and `WithoutCancel` visitor), `TestAuthorityCanceledDuringFactoryRollsBack`, `TestCanceledAuthorityCannotPublish`, `TestPrivateScopeObservesPermitCancellation/*` (scope creation, reservation, factory start, commitment, direct adoption, publication), `TestPrivateScopeKeepsOperationCancellationDistinct` | factory ran once, `open = <nil>` | factory never runs; `errors.Is` matches the cancellation and its cause; a commit or publish after cancellation rolls back or stays private and releases once |
| D. Derived context at a full managed budget | `TestDerivedManagedContextCannotOpenStandalone/{cursor,stream}/{WithValue,WithCancel,WithTimeout,WithDeadline,WithoutCancel,nested,wrapper}`, `TestUnscopedOpenRejectsDerivedManagedContext` (`OpenCursor`, `OpenStream`, `ForEach`), `TestCallContextMarksManagedOriginWithoutAuthority` | standalone account, cursor opened | `ErrOwnershipUnavailable`, zero factory starts, at capacity, with capacity (derived scope with either producer context) and after revocation; the explicit scoped form reserves against the original account and passes the derived context to the producer |

Further coverage: `TestBuildCollectionManagedDestinationKeepsInvocationAuthority`
(derived contexts refused before `New`, plain destination unaffected, revocation
and cancellation during population refuse publication and roll the destination
back once while a borrowed member and source stay with their owners),
`TestExplicitOpenIteratorKeepsOperationAuthority` (replacement and derived
visitor contexts reach the producer, the operation's account, cancellation and
revocation decide), `TestBorrowedGrantsIgnoreAdmission` (loans at a full budget,
under a derived context and after revocation), `TestStandaloneOperationsOwnThemselves`,
`TestCanceledVisitorContextRejectsWithItsOwnCause` and
`TestRevocationRacesPrivateCommitAndPublish` (controls that pass before and
after; the last one publishes at `ddda5bbd` and settles either way now),
`TestRejectionByASilentContextIsStillAnError` (a parent that closes `Done`
with a nil `Err` still yields a cancellation at scope creation, reservation,
factory start and publication), `TestSettledPrivateScopeDropsItsOrigin` (a settled private
scope keeps only its account and a completed reservation keeps no grant), and
`TestProductionCallContextKeepsLegacyOwnership`, extended so a fresh traversal
in a production callback, and under a context derived from it, stays standalone
while the enclosing managed budget is full. Disabling the mask in
`directCallContext.Value` fails that test, `TestStandaloneOperationsOwnThemselves`
and `TestCallContextMarksManagedOriginWithoutAuthority`. Factory starts and
physical releases are counted by the fixtures, independently of the ledger.

Production boundary. Managed contexts are issued only by `invocation.Invoke`,
whose callers are `materialization.Materialize` (reached through the staged
`session.MaterializeDetached`) and `sdktest.ManagedScope`. Production VM and
engine entry points are unchanged: they run under contexts with no managed
origin and hand callbacks a direct context, so fresh operations there remain
standalone. One boundary is recorded for activation: VM-internal traversals
(`pkg/vm/query.go`, `pkg/vm/internal/data`, and the `runtime.ToInt` operand
conversions in `pkg/vm/vm.go`) pass the run context unchanged, so a VM run
nested inside a managed callback under a context derived from that callback's
call context now gets `ErrOwnershipUnavailable` for a declared fresh cursor on
those internal paths instead of a standalone account. An engine session always
derives its run context (`Execution.extendContext`), so through the engine this
holds even when the caller passes the call context itself. A bare `vm.Run` on
the issued call context reserves those traversals against the callback's
account, as it did at `ddda5bbd`. Host callbacks of the nested VM stay
standalone through the direct context. Task 2.7e replaces all three with the
execution's own capability. A callback under `sdktest.ManagedScope` that
derives a context must likewise keep its call context for admission.

A private cursor or stream that outlives its invocation unclosed keeps its
slot, and through its origin the invocation's parent context, until its holder
closes it. The execution's `Drain` neither releases nor reports it, because the
private scope remains its only owner. This is the caller-settles rule of a
private scope and is unchanged; Task 2.7i's activation qualification should
count such handles as leaks of the callback.

Verification. The correction was verified at `248871a6` on Darwin 25.6.0
(arm64, Apple M2 Max) with Go 1.27.4 and the pinned repository tools. The
commit that follows it adds only this evidence.

| Command | Outcome | Exit | Wall time | Evidence or reason |
| --- | --- | --- | --- | --- |
| The new tests against `ddda5bbd` (test files copied into a worktree of that revision) | Fail as intended | `1` | — | Twelve of the tests added in `aa56d6ad` fail with the "Before" outcomes above; the four controls pass. `TestSettledPrivateScopeDropsItsOrigin` and `TestCallContextMarksManagedOriginWithoutAuthority` name the new fields and do not compile there. The reviewer repeated this independently. |
| `go test` on the owning packages (`./pkg/runtime ./pkg/internal/... ./pkg/sdk/... ./pkg/encoding/... ./pkg/engine/internal/session ./pkg/vm/... ./pkg/stdlib/...`) | Pass | `0` | per package in the log | 40 packages `ok`. |
| `go test -race -count=10 -json` on the selector below, same packages | Pass | `0` | 13.9 s | 69 named tests and 243 subtests selected, 3,120 pass events, zero failures and zero skips. |
| `make fmt` then `git diff --check` | Pass | `0` | — | The second run rewrote nothing. |
| `make verify-full` in a clean worktree of `248871a6` | Pass | `0` | 2 min 55 s | Race-enabled package and integration suites, security tests, specification harness, static analysis, lint and CLI build (91 `ok` packages). The reviewed revision `aa56d6ad` passed the same target in 3 min 7 s. |
| `go vet` on the four changed packages | Pass | `0` | — | `go vet ./pkg/internal/...` and `./pkg/vm` report lock-copy findings in `debugpoint` and the VM that exist at `ddda5bbd`; they were not rerun as a gate. |

The race selector was the 2.7h selector extended with
`PrivateOperation|FreshFactoryCompleting|CanceledAuthority|AuthorityCanceled|CanceledVisitor|DerivedManaged|UnscopedOpen|BorrowedGrants|StandaloneOperations|PrivateScope|SettledPrivateScope|RevocationRaces|RejectionByASilent|RevokeFactory|CallContext|ProductionCallContext|InvocationLifetime`.
`TestForEachBorrowedPathAllocations` is unchanged and passes: the borrowed and
undeclared paths return before admission is classified.

Paired performance. Base `ddda5bbd` and candidate `248871a6` were built as test
binaries (`go test -c`) and run in six alternating rounds with
`-test.benchmem -test.benchtime=200ms -test.count=1 -test.cpu=4`, six samples
per side per workload, compared with `benchstat`. Packages:
`pkg/internal/{invocation,ownership}`, `pkg/runtime`,
`pkg/engine/internal/session`, `pkg/sdk`, `pkg/stdlib/{collections,objects}`
and the VM host-call, WAITFOR and FOR workloads of `test/benchmarks`
(85 workloads). Every allocs/op and B/op row equals base.

| Workload | Base | Candidate | benchstat |
| --- | ---: | ---: | --- |
| `Ownership/Duplicate` | 38.48 ns | 41.34 ns | +7.4% (p=0.002) |
| `Ownership/Rejected` | 39.95 ns | 42.21 ns | +5.7% (p=0.002) |
| `Ownership/CommitAcquisition` | 57.37 ns | 60.75 ns | +5.9% (p=0.004) |
| `Ownership/ReservedCommit` | 72.02 ns | 75.05 ns | +4.2% (p=0.041) |
| `Ownership/Adopt` | 51.80 ns | 52.67 ns | +1.7% (p=0.026) |
| `ManagedAcquisition/RejectedOwned` | 128.2 ns | 133.5 ns | +4.2% (p=0.004) |
| `CallContext/GoContext` | 46.02 ns | 35.06 ns | −23.8% (p=0.002) |
| `CallContext/InvokeRevoke` | 35.66 ns | 35.22 ns | `~` |
| `PrivateCursorCycle` | 275.1 ns | 297.0 ns | `~` (p=0.132) |
| `ForEachArray` | 7.237 µs | 7.281 µs | `~` |
| `ForEachCursor/borrowed` | 7.236 µs | 7.266 µs | `~` |
| `ForEachCursor/fresh/scoped` | 7.858 µs | 7.615 µs | `~` |
| `ForEachCursor/fresh/standalone` | 7.990 µs | 7.482 µs | `~` |
| `DetachedCursorEncoding/fresh` | 6.489 µs | 6.497 µs | `~` |
| `FunctionCall0_{None,Basic,Full}` | 138.4 / 139.2 / 137.2 ns | 137.8 / 137.7 / 136.5 ns | `~` |
| `SuppressedHostCall_{None,Basic,Full}` | 157.5 / 157.6 / 158.1 ns | 156.8 / 158.2 / 157.0 ns | `~` |

The admission paths inside `pkg/internal/ownership` cost 1 to 3 ns more. That
is the origin check in `grant.check` and the rejecting cancellation returned
beside the outcome, and the same direction appeared in a preliminary pass of
`aa56d6ad`. It is not visible in any end-to-end workload. `CallContext/GoContext`
reads a value through a direct call context and was faster in both passes; the
explicit `Value` method replaced the promoted one. One `PrivateCursorCycle`
sample of the candidate was a 1,072 ns outlier, the other five lay between 276
and 325 ns against 258 to 314 ns at base. The remaining significant rows are
`FunctionCall1_Full` (+2.6%, p=0.041), `Ownership/EmptyLedger` (+0.13 ns) and
three `IsolatedMaterialization` rows (−5.4%, −5.4%, +2.0%), all at p ≥ 0.017
with no matching movement in their sibling modes.

Review. The complete diff was self-reviewed under `REVIEW.md`. A fresh-context
reviewer then applied the policy to candidate `aa56d6ad` against `ddda5bbd`,
with attention to revocation during factory execution, cancellation at
commitment and publication, the standalone fallback, reservation retention
through rollback, retained references after settlement and the
inactive-production boundary. It reran the baseline failures and two mutations
(removing the `directCallContext.Value` mask and the origin check in
`scope.publish`), stressed 12,000 racing opens under `-race` with factory
starts equal to releases in every round, and confirmed with a re-entrant
context that `explain` and `Value` run outside the account lock. It found no
blocking issue and confirmed the three corrections. Its findings and their
dispositions, all applied in `248871a6`:

1. Low, hardening: a parent context that closes `Done` while `Err` returns nil
   turned a refused publication, reservation or factory start into a nil error.
   For `Cursor.Publish` the caller then took a locally released resource for a
   published one. Standard contexts cannot do this. Fixed: `cancellation.explain`
   never returns nil for a rejection.
   `TestRejectionByASilentContextIsStillAnError` fails without the fix.
2. The regression table listed `TestRevocationRacesPrivateCommitAndPublish`
   under reproduction B although it passes at `ddda5bbd`. Fixed: it is recorded
   as a control.
3. The derived-context rows read as a containment guarantee. Fixed: the
   contract and the table state that derivation is detected through `Value`,
   and that an unrelated context, a nil scope or a non-forwarding wrapper is a
   standalone operation.
4. `BuildCollection`, `ForEach`, the conversions and SDK decoding have no
   scoped form. Fixed in the documentation, with the scoped form left to Task
   2.7e; `ForEach` now says which context it takes admission from.
5. The recorded VM boundary omitted the `runtime.ToInt` operand conversions,
   the engine's derived run context and the bare `vm.Run` case. Fixed above.
6. Test gaps: a derived scope with free capacity, a derived scope with the
   original producer context and a forwarding call-context wrapper were not
   exercised for cursors and streams. Fixed: the derivation table gained
   `wrapper` and the with-capacity cases. A fixture whose factory never starts
   would block its test instead of failing it; kept, bounded by the test
   timeout.
7. `BuildCollection` classifies its context and `privateScope` classifies it
   again. Kept: for an issued context the second step is one type assertion.

The reviewer also observed that `Owner.Private` creates scopes without an
origin. It has no production caller; its comment now says that an operation
under a permit must use `Permit.Private`. While it worked, the reviewer briefly
checked candidate test files out into the benchmark's base worktree and
restored it. The benchmark binaries predate that and the pass reported here
was run afterwards from a clean base.

### Task 2.7h.2 — Late factory failure keeps revocation

A review of `eeb13a21` found one remaining error-propagation defect on the
shared private acquisition path. The correction starts at `eeb13a21`; the
branch had not advanced.

Reproduction. An execution owner of capacity one runs an invocation whose
callback starts a declared fresh factory on a worker, waits until the factory
has started, and returns, which revokes the invocation. The factory then
resumes and returns `nil` with a distinct error. At `eeb13a21` the operation
returned the factory error alone:

```text
errors.Is(err, factoryErr) == true
errors.Is(err, runtime.ErrOwnershipUnavailable) == false
```

The slot was already refunded: a new invocation opened and published through
it. `sdk.Acquire` already reported both causes on the same sequence
(`TestAcquireRevokedWorkerPreservesFactoryError`).

Cause. The uncommitted-path defer of `runtime.openPrivate`, shared by
`OpenScopedCursor`, `OpenScopedStream` and the `ManagedDestination` path of
`BuildCollection`, discarded the `revoked` result of
`Reservation.RollbackFactory` and joined only a rollback error.

Correction. The SDK's folding rule moved to `ownership.Reservation.AbortFactory`
and both `openPrivate` and `sdk.acquire` now call it. It makes the single
`RollbackFactory` call they made before, so release attempts and the time of
the refund are unchanged. The primary factory or commitment error stays first.
`ErrOwnershipUnavailable` follows it when rollback observed revocation and the
error does not already match it through `errors.Is`; the SDK previously
compared identity and could repeat a wrapped cause. A rollback error comes
last. A nil error, which is the state of a factory unwinding with a panic,
gains no revocation cause, and the defer still does not recover, so the panic
payload propagates. On a factory error the candidate is still the zero
acquisition, so rollback only refunds: a failed factory remains responsible
for the partial output it returns beside its error. A fresh output whose
commitment is refused is released once under its producer authority, as before.

Permanent regressions. "Before" is the outcome of the same test at `eeb13a21`
with the candidate fixtures copied in.

| Case | Permanent tests | Before | After |
| --- | --- | --- | --- |
| Factory fails after revocation, cursor, stream and managed destination | `TestFailedFactoryAfterRevocationReportsBothCauses/{cursor,stream,destination}/no output` | `late factory failure = late factory failure, want the factory error and ErrOwnershipUnavailable` | Both causes, the factory error first. The slot stays charged while the factory runs (a probe invocation is refused with `ErrAcquisitionLimit` before its factory), no release is invented, and a new invocation opens and publishes through the refunded slot |
| Factory rolls back its partial output and returns it with an error after revocation | `TestFailedFactoryAfterRevocationReportsBothCauses/{cursor,stream,destination}/partial output` | Same failure | Both causes; the factory's own release is the only one |
| Factory fails while its invocation is active (control) | `TestFailedFactoryUnderActiveInvocationKeepsItsError/{cursor,stream,destination}/{no output,partial output}` | Pass | Pass: the factory error without `ErrOwnershipUnavailable`, the slot reusable in the same invocation |
| Folding rule | `TestReservationAbortFactory` (active, revoked, already unavailable, revoked with a failing fresh release, unwinding factory) | Does not compile (new method) | Causes in order, `ErrUnavailable` at most once, one release, slot reusable |

Factory starts and physical releases are counted by the fixtures (`gatedSource`
with `fail` and `partial`, and `gatedDestination`), independently of the
ledger. Each late test releases its barrier and joins its worker in a `defer`,
so a failing assertion cannot leave the worker blocked. The existing controls
for fresh output after revocation (`TestFreshFactoryCompletingAfterRevocationIsRolledBack`,
exactly one rollback with the reservation held through a blocked release),
cancellation at commitment (`TestAuthorityCanceledDuringFactoryRollsBack`),
factory error and panic payload (`TestBuildCollectionRollsBackOnErrorAndPanic`,
`TestAccessorPanicPreservesFactoryRollback`) and the SDK late-worker tests are
unchanged and pass.

Verification on Darwin 25.6.0 (arm64, Apple M2 Max) with Go 1.27.4 and the
pinned repository tools. The candidate is `fa95a8b7`; the commit that follows
it adds only this evidence.

| Command | Revision | Outcome | Exit | Evidence |
| --- | --- | --- | --- | --- |
| `go test ./pkg/runtime -run FailedFactory -count=1 -v` with the two runtime test files copied into a worktree of the base | `eeb13a21` | Fail as intended | `1` | The six `TestFailedFactoryAfterRevocationReportsBothCauses` subtests fail with the "Before" outcome; the six control subtests pass. |
| The same command | `fa95a8b7` | Pass | `0` | Twelve subtests pass. |
| `go test ./pkg/internal/ownership -count=1` | `fa95a8b7` | Pass | `0` | Includes `TestReservationAbortFactory`. |
| `go test ./pkg/runtime/... ./pkg/internal/... ./pkg/sdk/... ./pkg/encoding/... ./pkg/engine/internal/session ./pkg/vm/... ./pkg/stdlib/...` | `fa95a8b7` | Pass | `0` | 40 packages `ok`. |
| `go test -race -count=10 -json -run 'FailedFactory\|FreshFactoryCompleting\|AuthorityCanceled\|AbortFactory\|RevokeFactory\|AcquireRevoked\|AcquireCanceled\|BuildCollection\|PrivateOperation\|RevocationRaces\|PrivateScope\|AccessorPanic' ./pkg/runtime ./pkg/internal/ownership ./pkg/internal/invocation ./pkg/sdk` | `fa95a8b7` | Pass | `0` | 25 named tests and 48 subtests, 730 pass events, zero failures and zero skips, 9 s wall. |
| `make fmt` then `git diff --check` | `fa95a8b7` | Pass | `0` | A second `make fmt` rewrote nothing. |
| `make verify-full` in a clean worktree | `fa95a8b7` | Pass | `0` | 3 min 4 s: race-enabled package and integration suites, security tests, specification harness, static analysis, lint and CLI build (91 `ok` packages). |

No benchmark campaign was run: successful acquisition, publication and
traversal take the same path as before, and only the uncommitted defer changed.

Review. The complete diff was self-reviewed under `REVIEW.md` as a localized
runtime lifecycle fix. All three `openPrivate` callers and `sdk.acquire` were
traced for cause order, the panic path, partial output and release count.
`buildManaged` returns the `openPrivate` error unchanged, so a destination
reports the same causes as a cursor or stream. A canceled but unrevoked
invocation adds no revocation cause, because `grant.active` follows owner
revocation only. Findings and dispositions:

1. The SDK's identity comparison with `ErrOwnershipUnavailable` changes to
   `errors.Is`. Kept: a commitment error that wraps the sentinel no longer
   gains a second copy, and every SDK test passes unchanged.
2. `RollbackFactory` now has `AbortFactory` as its only caller. Kept exported
   beside `Rollback` as the low-level primitive of the internal package.
3. The fixture's `Iterate` and `Subscribe` adapters both convert a nil
   resource to a nil interface. Kept: they return different interface types,
   and a typed nil would turn a failed factory into a non-nil output.

The Task 2.7h.1 findings remain resolved. Reproductions A to D, the silent
context hardening and the derived-context controls pass unchanged in the
package and race runs above.

## Task 2.7i — Fault-isolated teardown and secondary diagnostics

[PR #1180](https://github.com/MontFerret/ferret/pull/1180) merged the accepted 2.7h.2 head `a46056ca` as `7ddea06439c4110e5ae54be0cfb09849d267fc7b`. Both commits have tree `1660b72d`. The initial 2.7i review fixes ended at `9f613d65`. The diagnostic fixes and regressions are at `5e8c4264`. The final compatibility correction is at `1c420c96`.

### Lifecycle inventory

| Owner | Physical attempts and dependency order | Outcome and repeat contract |
| --- | --- | --- |
| Execution frames and deferred closer set | Unwind innermost frames first. Move closers by their recorded keys and consume them in legacy set order. Every release has its own panic guard. | Failed runs retain the primary fault, cancellation and caller cause. A propagating panic keeps its payload. Reset ends the run's diagnostic lifetime. VM close replays the stored outcome. |
| Raw result and explicit bytecode close | A detached result owns its ordered set independently of VM reuse and pool disposal. It invalidates itself before calling out. An instruction consumes its obligation before releasing it. | First result close returns its failures, including structured cleanup panics. Subsequent or reentrant closes return nil. Ordinary use is serialized by its caller. |
| Grouped streams and collectors | Partially constructed groups settle the arms the legacy path acquired. All independent arm and collector releases get an attempt. Only the VM's concrete grouped-stream iterator carries a delayed worker fault. | Setup errors stay first. A read panic follows the work-panic policy. Discovering it during a failed run preserves the existing primary fault. |
| Cursor and stream traversal, collection factories, SDK and codec cursors | Arm the private guard immediately after acquisition. Population failure rolls back the fresh destination. Managed accessors and release on that rollback are protected. | Return read/population and release failures in order. During unwind, submit the physical release failure to the enclosing boundary. Failed factories own unpublished partial output. A revoked commitment retains its charge through authorized rollback. |
| Named service manager | Replacement removes the old registration before retirement. Close seals the manager and attempts owned callbacks in reverse registration order. | Failed retirement remains consumed. Borrowed services receive zero closes. Owner serializes registration. |
| Engine and bootstrap | Run eligible close hooks in reverse registration order while their services are live, then close owned services. Roll back the acquisitions made before construction failed. | Engine close replays its stored result. Option rollback uses the reporter already applied. An error return carries its own cleanup failures. |
| Plan and VM pool | Plan closes admission and wakes waiters before hooks and pool shutdown. Pool detaches idle instances under lock and disposes outside it. A borrowed VM released after shutdown or eviction frees its capacity independently. | Plan replays its close result. The first pool close returns idle failures. Concurrent closes wait for idle disposal and then return nil. Void release reports its own disposal once. |
| Native session | On close, seal admission, run close hooks, close owned services, release or retire the borrowed VM, then return its permit. Acquisition rollback releases only acquired resources. | Repeated/concurrent session closes replay the completed lifecycle outcome. The next admitted session can execute with a usable VM. |
| Retained debugger | Interrupt admitted commands and invalidate stop references before final cleanup. Settle after-run work, close the retained execution, run service close hooks, close owned services and return the permit. | Dedicated VM and permit have separate owners. Preserve terminal execution errors on events. Debugger close replays its lifecycle component. An aborted start can be retried. |
| Native and debug terminal output | Guard the raw result before event conversion, hooks or encoding. Native runs after-hooks before encoding. Debug completion materializes and closes the result before its after-hooks. | Partial bytes and detached content retain their established lifetimes. Materialization is single-use. If a hook or consumer panics, its unreturnable cleanup goes to the reporter. Output close keeps its existing replay behavior. |
| Engine convenience run | Close the temporary session, then the temporary plan. The two attempts are independent. | Return their errors through the existing admission or output channel, or send one diagnostic for this boundary during panic propagation. |

Production uses the legacy VM cleanup authority. The canonical ledger retains reverse acceptance order. The typed materializer can be qualified with a detached test owner and an issued capability. Switching production producer registration and execution-to-result handoff together belongs to 2.7e. No budget default is selected here.

### Reporter and error delivery

Raw VM and native engine construction accept `WithCleanupErrorReporter(func(error)) Option`. The root option forwards to the native engine, and Universal accepts the native option through `uapi.New`. Plans supply it to pools and dedicated debug VMs. Sessions, debugger commands, constructors and detached outputs retain the policy needed for their own lifetime. A void pool release reads the policy before VM close clears configuration.

Each cleanup panic carries its payload and stack in `runtime.CleanupPanic`. An error payload remains reachable through `errors.Is` and `errors.As`. A returning boundary joins work first and cleanup occurrences in physical attempt order. Errors from separate callbacks can be identical. A propagating boundary reports its otherwise unreturnable component synchronously, then propagates the original payload. A nil reporter uses Go's standard logger independently of engine logging. A panicking reporter sends the original diagnostic to that same fallback. Shared reporters must tolerate concurrent calls and avoid blocking on the owner being closed.

Nested VM runs have separate scopes. Host attempts receive distinct contexts that create a diagnostic scope on first lookup and seal it on return. The protected-call and retry policies see the attempt's cleanup before deciding the FQL outcome. Late deposits cannot enter another invocation. Pending storage belongs to the live boundary and holds its actual error occurrences until settlement. There is no count-based spill to the logger. Scoped before-run hooks preserve caller values and cancellation while allowing context replacement. The adapter still passes the original context into native compilation. Direct-call contexts keep the managed-origin marker hidden and reject adoption.

### Regression and issue mapping

| Issue | Permanent observations |
| --- | --- |
| [#1137](https://github.com/MontFerret/ferret/issues/1137) | `TestCloserSetAttemptsEveryCloserAfterAPanic`, `TestVMCloseAttemptsEveryCloserAfterAPanic`, `TestFaultMethodCollision` and `TestRawVMTeardownSurvivesAFaultingIdentityAccessor` cover legacy order, physical attempts and replay. The canonical execution drain awaits 2.7e. |
| [#1141](https://github.com/MontFerret/ferret/issues/1141) | `TestSessionCloseHookPanicDoesNotStrandCapacity` and `TestSessionCanceledDuringSetupWithPanickingCloseHookReleasesCapacity` cover ordinary and debug sessions with one permit. Their replacement sessions execute a query. `TestPoolConcurrentCloseWaitsForDisposal` observes a blocked physical release. |
| [#1140](https://github.com/MontFerret/ferret/issues/1140) | `TestPrivateTraversalPanicRoutesReleaseFailureToItsBoundary`, `TestRawVMDeepPrivateUnwind` and `TestProtectedRetryConsumesPrivateCleanupAtAttempt` observe release, multiplicity, both panic policies and retry isolation. Undeclared producer activation remains open. |
| [#1143](https://github.com/MontFerret/ferret/issues/1143) | `TestBuildCollectionPanicRoutesRollbackFailure` and `TestRollbackDestinationPreservesPopulationPanic` cover failed population, failing release and an inaccessible canonical acquisition. |
| [#1144](https://github.com/MontFerret/ferret/issues/1144) | `TestDetachedTerminalCleanup`, `TestDebugCompletionHookPanicReportsResultCleanupFailure`, `TestStagedMaterializerRoutesPrivateUnwind` and `TestOutputConsumerPanic` cover production result guards and the isolated typed materializer. |
| [#1081](https://github.com/MontFerret/ferret/issues/1081) | `TestBoundarySettlesEveryOccurrenceBeforeDelivery`, `TestOverlappingCleanupRoutesSettleTheirOwnFailures`, `TestRetainedHostAttemptsCannotReachNextAttempt` and the paired benchmarks below cover routing, storage lifetime and common-path cost. End-to-end consumption and budget qualification continue in later tasks. |

### Before and after

The physical observations below were run individually with
`go test <package> -run '^<test>$' -count=1 -timeout 90s -json`.
The baseline was a checkout of `7ddea064` with the test fixtures and the minimum
declarations to compile them. Its reporter options ignored their arguments,
its closer adapter called the original drain, and its grouped-iterator fault
accessor returned no fault. Those shims supply no release or reporting behavior.
The qualification compares named test outcomes. A baseline failure can be an
ordering or error-tree assertion even when both physical releases occurred.

| Package | Starting outcome | Exact top-level test names |
| --- | --- | --- |
| `./pkg/vm/internal/mem` | Fail | `TestCloserSetAttemptsEveryCloserAfterAPanic`, `TestCloserSetKeepsEveryOccurrenceOfOneError` |
| `./pkg/vm/internal/data` | Fail | `TestStreamGroupIteratorCloseCarriesPendingReadPanic`, `TestStreamGroupIteratorCloseSeparatesReleasePanicFromReadPanic`, `TestStreamGroupValueCloseAttemptsEveryArmAfterAPanic` |
| `./pkg/vm` | Fail | `TestSubscribeStreamGroupClosePanicJoinsAfterSetupError`, `TestSubscribeStreamGroupSetupPanicClosesEveryPartialStream`, `TestPoolCloseAttemptsEveryIdleVMAfterAPanic`, `TestPoolReleaseReportsDisposalFailureAndFreesCapacity`, `TestPoolReleaseDisposalFailureFallsBack`, `TestPoolReleaseAfterCloseReportsDisposalFailure`, `TestPoolAcquireReleasesCapacityWhenConstructionPanics`, `TestVMCloseAttemptsEveryCloserAfterAPanic`, `TestTailCallEliminationFrameOwnedResourcesOnFailure` |
| `./pkg/runtime` | Fail | `TestPrivateTraversalPanicRoutesReleaseFailureToItsBoundary`, `TestStandalonePrivateTraversalPanicReportsReleaseFailure`, `TestUndeclaredTraversalPanicRoutesReleasePanic`, `TestBuildCollectionPanicRoutesRollbackFailure`, `TestBuildCollectionRollsBackOnErrorAndPanic` |
| `./pkg/runtime` | Pass | `TestPrivateTraversalReturnedReleaseFailureIsNotReported` |
| `./pkg/sdk` | Fail | `TestDecodePanicRoutesReleaseFailure`, `TestDecodeReturnsReleaseFailureWithoutReportingIt` |
| `./pkg/encoding` | Fail | `TestCodecCursorCleanupPanic` |
| `./pkg/engine/internal/host` | Fail | `TestCloseHooksAttemptEveryCallbackAfterAPanic` |
| `./pkg/engine/internal/host` | Pass | `TestWorkHooksPropagatePanics` |
| `./pkg/engine/internal/resource` | Fail | `TestCloseAttemptsEveryCleanupAfterAPanic`, `TestReplacementSurvivesRetirementPanic` |
| `./pkg/engine/internal/bootstrap` | Fail | `TestBuildConstructionPanicRollsBackAndReports` |
| `./pkg/engine/internal/session` | Fail | `TestAcquisitionRollbackPreservesErrorsAndPanicRelease` |
| `./pkg/engine` | Fail | `TestSessionCloseHookPanicDoesNotStrandCapacity`, `TestSessionCanceledDuringSetupWithPanickingCloseHookReleasesCapacity`, `TestPlanAndEngineCloseHookPanicStillReleasesEverything`, `TestSessionConcurrentCloseAfterHookPanicRunsCleanupOnce`, `TestSessionWorkPanicReportsResultCleanupFailure`, `TestDebugSessionCloseWorkPanicStillReleasesCapacity`, `TestDebugCompletionHookPanicReportsResultCleanupFailure`, `TestSessionReturnsPrivateCleanupFailureAfterARecoveredPanic`, `TestNewConstructionPanicRollsBackResources` |
| `.` | Fail | `TestDetachedTerminalCleanup` |
| `./uapi` | Fail | `TestRuntimeForwardsCleanupErrorReporter` |
| `./test/integration/vm` | Fail | `TestRawVMPrivateCleanupFailureFollowsAPanicToTheBoundary`, `TestRawVMCleanupFailureFallsBackToTheStandardLogger`, `TestRawVMPanickingReporterKeepsTheOutcome`, `TestRawVMReportsEveryOccurrenceOfOneCleanupError`, `TestRawVMReportsNothingWithoutACleanupFailure`, `TestRawVMStreamClosePanicIsACleanupError`, `TestRawVMWorkerReadPanicStaysPrimaryOverClosePanic`, `TestRawVMTeardownSurvivesAFaultingIdentityAccessor`, `TestRawVMWorkerFaultFoundAtTeardownFollowsThePrimaryError`, `TestStreamGroupRollbackClosePanicJoinsAfterSetupError` |
| `./test/integration/vm` | Pass | `TestRawVMReturnedCleanupFailureIsNotReported`, `TestRawVMCleanupOnlyPanicIsReturnedUnderBothPolicies`, `TestRawVMCancellationStaysAheadOfCleanupFailure`, `TestRawVMResultsStayIndependentAcrossReuseAndShutdown` |

The baseline had 48 failures and six passing controls. All 54 passed on the
candidate. No selector was empty and no subtest was skipped. The FQL matrix
covers None, Basic and Full, both panic policies where applicable, and the
debugger's effective None mode. The one-permit ordinary and debug tests
observe hook order, service lifetime and physical closure before opening
another session and successfully executing a query.

The following additional regressions used the same anchored test-name
selection and `go test -overlay=<test overlay> -count=1 -timeout 60s`.
The intermediate revision identifies which regressions were introduced or
still present in the first implementation. A dash denotes an unavailable
internal type or a revision outside the replay.

| Test | `7ddea064` | `9f613d65` | Corrected |
| --- | --- | --- | --- |
| `TestAfterHookCleanupSurvivesFollowingHookPanic` | Fail | — | Pass |
| `TestBeforeRunPrivateFailureUsesAdmissionError` | Fail | — | Pass |
| `TestBoundarySettlesEveryOccurrenceBeforeDelivery` | — | Fail | Pass |
| `TestCancellationCause` | Fail | Fail | Pass |
| `TestDebugAdmissionSettlement` | Fail | Fail | Pass |
| `TestEngineRunAggregatesItsDisposals` | Fail | Fail | Pass |
| `TestFaultMethodCollision` | Pass | Fail | Pass |
| `TestOptionPanicUsesAppliedReporter` | Fail | Fail | Pass |
| `TestOutputConsumerPanic` | Fail | Fail | Pass |
| `TestOverlappingCleanupRoutesSettleTheirOwnFailures` | — | Fail | Pass |
| `TestPoolConcurrentCloseWaitsForDisposal` | Fail | Fail | Pass |
| `TestProtectedRetryConsumesPrivateCleanupAtAttempt` | Pass | Fail | Pass |
| `TestRawVMDeepPrivateUnwind` | Fail | Fail | Pass |
| `TestRetainedHostAttemptsCannotReachNextAttempt` | — | — | Pass |
| `TestReturnedPrivateCleanupThenHookPanic` | Fail | Fail | Pass |
| `TestRollbackDestinationPreservesPopulationPanic` | Fail | Fail | Pass |
| `TestStagedMaterializerRoutesPrivateUnwind` | Fail | Pass | Pass |
| `TestVMCloseRetainsReusableBenchmarkResultFailure` | Fail | — | Pass |

New-internal-only tests also cover route forwarding, teardown identity,
scope sealing and reentrancy. The baseline has no corresponding types.
Historical audit fixtures remain available alongside the permanent tests.

### Common-path benchmarks

Medians of five paired samples per revision on Darwin/arm64, Apple M2 Max,
Go 1.27.4. Each package was compiled with `go test -c`, then each executable
ran with `-test.run=^$ -test.benchmem -test.benchtime=200ms -test.cpu=1
-test.count=1` and the indicated benchmark selection. Base and candidate
alternated which ran first in each round. Only the identical pool benchmark
was added to the baseline. The comparison is `7ddea064` to `5e8c4264`.
The subsequent direct hook-registrar fix does not affect these selections.

| Benchmark | Base ns/op / B/op / allocs/op | Candidate ns/op / B/op / allocs/op | Time delta |
| --- | --- | --- | --- |
| `CancellationSafepoint/StraightLine/Background` | 2955 / 0 / 0 | 2520 / 0 / 0 | -14.7% |
| `CancellationSafepoint/HostCallSequence/Background` | 1212 / 24 / 1 | 2852 / 1128 / 4 | +135.3% |
| `CallContextHostLoop` | 9511 / 2184 / 133 | 12193 / 4296 / 137 | +28.2% |
| `PoolAcquireRelease/Reuse` | 31.33 / 0 / 0 | 33.75 / 0 / 0 | +7.7% |
| `PoolAcquireRelease/Dispose` | 1199 / 2320 / 20 | 1221 / 2384 / 20 | +1.8% |
| `DetachedResultCleanup` | 130.5 / 56 / 2 | 141.7 / 56 / 2 | +8.6% |
| `PlanNewSession` | 407.9 / 464 / 8 | 433.3 / 496 / 8 | +6.2% |
| `PlanNewDebugSession` | 2566 / 4392 / 39 | 2659 / 4504 / 40 | +3.6% |
| `SessionRun/no_hook` | 1572 / 1464 / 25 | 1717 / 1640 / 27 | +9.2% |
| `ProductionMaterialization/json/scalar` | 561.4 / 424 / 9 | 613.1 / 504 / 10 | +9.2% |
| `PrivateCursorCycle` | 390 / 568 / 12 | 391.6 / 568 / 12 | +0.4% |

Straight-line execution and idle pool reuse retain zero allocations. The
host-call sequence is the largest regression. Each invocation needs a distinct
view because a host can retain its context and start private work later.
The first implementation of that isolation cost 4,184 B and 66 allocations
per sequence. Lazy scope creation and allocating immutable views in batches
reduced this to 1,128 B and four allocations. The additional time and memory
in host-heavy runs remain a cost of this implementation. Detached result
closure and the private cursor cycle retained their allocation counts.

### Review and verification

The author and independent reviewer used `REVIEW.md` from `7ddea064`.
They traced close order, returned and propagated faults, diagnostic
multiplicity, real VM readmission, debugger reference lifetimes and detached
result use. Review of `8d0ec64d` found a second host identity lookup during
teardown and a lost debug result-close failure across an after-hook.
Both were corrected at `9f613d65`.

Independent probes against the revised work found seven failures. They
covered a host closer accidentally satisfying the VM's worker-fault method,
a returned private failure lost to a later hook panic, debug start marked
successful before admission cleanup settled, a lost cancellation cause,
separate reports for the temporary session and plan, constructor rollback
ignoring an already applied reporter, and loss of cleanup when an output
consumer panicked. All seven probes passed after correction. The author
also protected managed rollback accessor lookup and moved route discovery
inside each VM entry point's panic guard.

The follow-up review reproduced one more failure when an earlier after-hook
returned private cleanup and the next hook panicked. The hook chain now
preserves the earlier occurrence for the enclosing boundary. The independent
reproduction passed five times under `-race` at `5e8c4264`, preserving both
the payload and one report. The complete package run then exposed a context
identity change for direct registrar users. At `1c420c96` only an enclosing
diagnostic route receives a child scope. The original identity assertion and
routed-session regressions both pass.

| Command or selection | Outcome |
| --- | --- |
| `go test ./pkg/... ./test/integration/vm . ./uapi ./compat/... -count=1 -json` | 75 tested packages passed. Seven packages have no test files. 15,961 named test/subtest passes and 18 existing skips. Four exercise 32-bit integer overflow and 14 are disabled FQL cases in `TestForWhileDistinct`, `TestForWhileNested` and `TestArrayComparisonOperator`. |
| Five repetitions of the race selection below | 132 distinct top-level tests in 19 packages, 2,405 named passes, zero failures, skips or empty package selections. |
| `go test -race ./pkg/engine/internal/host ./pkg/engine ./pkg/debugger ./uapi -count=1` | All four packages passed after the registrar compatibility correction. |
| `make fmt` and `git diff --check` | Passed. Reapplying the repository formatter produced no diff. |
| `make verify-full` in a clean detached worktree at `1c420c96` | Passed with Go 1.27.4, staticcheck 0.8.2 and revive 1.17.1. Ran race-enabled units and integration, security tests, specification suites, lint and CLI compilation. |
| `GOTOOLCHAIN=go1.26.9 make lint` in that worktree with the CI-pinned tools on PATH | Passed with staticcheck 0.7.0 and revive 1.15.0. |

The race command uses shell brace expansion.

```sh
selection='^Test(CloserSet|StreamGroup.*(Close|Panic)|SubscribeStreamGroup|Pool(Close|Concurrent|Release|Acquire)|VMClose|TeardownIdentity|CleanupRoute|OverlappingCleanup|RetainedHostAttempts|HostUnreachable|RunScope|PrivateTraversal|StandalonePrivate|UndeclaredTraversal|BuildCollection|Decode(Panic|Returns)|CodecCursorCleanup|CloseHooks|WorkHooks|CloseAttempts|ReplacementSurvives|BuildConstructionPanic|AcquisitionRollback|Session(CloseHook|Canceled|Concurrent|WorkPanic|Returns)|PlanAndEngineCloseHook|DebugCompletion|DebugSessionCloseWork|DetachedTerminal|RuntimeForwardsCleanup|RawVM|ProtectedRetry|FailedFactory|AcquireRevoked|FreshFactoryCompleting|AccessorPanic|PrivateOperation|Scope|Report|BoundarySettles|OutputConsumerPanic|ReturnedPrivateCleanup|OptionPanicUses|EngineRunAggregates|CancellationCause|FaultMethodCollision|DebugAdmissionSettlement|RollbackDestinationPreserves|StagedMaterializerRoutes|AfterHookCleanup|BeforeRunPrivate|RuntimeCloseDoesNotWait|ResultAdmission|MaterializerAdmission|HookContextsAndPrimaryErrors)'
go test -race -count=5 -json -run "$selection" \
  ./pkg/internal/{cleanup,ownership,invocation,materialization} \
  ./pkg/{runtime,sdk,encoding,vm} ./pkg/vm/internal/{data,mem} \
  ./pkg/engine ./pkg/engine/internal/{bootstrap,host,resource,session} \
  ./pkg/debugger ./test/integration/vm ./uapi .
```

Exploratory selectors included empty package selections in the SDK, VM and
debugger. The counts above use named test events from the final selections.
An exploratory `make lint` in the development checkout also found 216 generated
parser findings under an ignored `bin/website-output-docs/core-snapshot`.
The qualification uses a clean checkout with the tracked source.

### Task 2.7i.1 follow-up on PR #1182

The reviewed head was `df49fce16dcdfd45afd7f8bfcbf4e55b0fc83a50`. The
follow-up retains all prior teardown corrections and uses the original
2.7i starting revision `7ddea06439c4110e5ae54be0cfb09849d267fc7b` for
performance comparison. Ownership activation remains in Task 2.7e.

The VM separates work outcomes from cleanup provenance. A failed host attempt
returns its own cleanup with its error. An otherwise successful callback
keeps its value and transfers recorded cleanup to the command's diagnostic
route. An unrelated recovered instruction cannot take that route's failures.
A pause seals the route and carries the occurrences into the next debugger
command. A detached raw result returns them at its first close. Failed runs
join them with the work error, and propagating panics report them before
rethrowing. Pending storage is empty on clean runs and never grants release
authority. Hook, service, and codec scope decoration preserves optional
cancellation registration with the effective lifetime.

| Finding | Permanent regression coverage |
| --- | --- |
| F1 | `TestSuccessfulHostCleanupSurvivesUnrelatedRetry` observes ordinary and protected scalar results, an actual later retry, exact callback counts, and identical cleanup failures preserved as two occurrences. `TestSuccessfulHostCallDefersCleanupToDetachedResult` observes successful production ownership of fresh results. `TestProtectedRetryConsumesPrivateCleanupAtAttempt` retains the failed callback control, with an added cleanup-only cancellation case. |
| F2 | `TestSuccessfulHostBackedOperationDefersCleanupToResult` isolates result settlement from callback success. `TestSuccessfulHostCallDefersCleanupToDetachedResult` observes overlapping results and reverse close order after VM shutdown. `TestReusableResultClearsSuccessfulHostCleanup` checks benchmark-result reuse. `TestSuccessfulHostCleanupSurvivesLaterFailure` uses both raw panic policies and returned faults. `TestSuccessfulHostCleanupUsesNativeAndUniversalOutput` checks all three output methods and available partial content with a separate encoding failure. `TestSuccessfulHostCleanupSurvivesDebuggerPause` checks rejected resumes, completion, paused close, runtime faults, cancellation, and one-permit readmission. |
| F3 | `TestRunAfterFuncSurvivesExecutionAndMaterialization` registers and stops callbacks through caller and replacement hooks, host execution, and codecs, checking the observed cancellation causes in ordinary and debug sessions. `TestRunHookReplacementPreservesCapabilitiesAndDiagnosticOwner` checks routing against a foreign scope. `TestCleanupContextPreservesManagedAuthority` checks live, revoked, derived, and explicit standalone contexts. The existing direct registrar control still checks identity. |
| Adjacent teardown corrections | `TestGroupedWaitReleaseErrorsStayFailures`, `TestRawVMHostConstantRoutesCleanup`, and `TestExplicitCloseFailureSurvivesAfterRunPanic` cover cleanup-only EOF or timeout, parameter-free host-backed constants, and the independent close failure after a work panic. |

On the reviewed revision the VM tests reached their assertions in all three
optimization modes. An ordinary callback returned a cleanup error in place
of its value. The resource-producing protected callback ran twice and
discarded the resource. The successful VM operation outside function dispatch
returned its value but called the reporter and returned nil from result close
under both panic policies. The ordinary and debugger context tests lost
observable AfterFunc registration at caller and replacement hooks and during
encoding. These baseline probes use the candidate test fixtures with the
reviewed production source.

The fresh independent review used the complete PR diff from
`7ddea06439c4110e5ae54be0cfb09849d267fc7b` and its review policy. It carried
forward the earlier teardown and compatibility dispositions above and found
two additional issues. A cancellation cause could sit behind a later failed
attempt's cleanup and prevent insertion of the earlier cleanup in order.
`TestSuccessfulHostCleanupFollowsCancellationCauseInAttemptOrder` requires
primary cancellation and its cause before both releases in attempt order.
A debugger termination followed by an after-run panic could report teardown
that `Close` already retained. `TestDebugTerminationHookPanicKeepsOneChannelPerCleanup`
uses two physical attempts with the same sentinel to verify that only the
pending occurrence reaches the reporter and only the teardown occurrence
is replayed by `Close`. `TestOvertakenStopReportsCleanupOnceWhenAfterRunPanics`
covers a stop overtaken by `Close`, where the panic report settles the occurrence
that has no remaining return channel. The revised review found no remaining
material correctness issues.

#### Verification

The implementation and independent recheck are at
`31d7996ae8f03312506b550b12409ceafe6a6ad5`. Local tests used Go 1.27.4
on Darwin/arm64. The reviewed revision used copies of the same test fixtures
with its own production code. There were 15 failing VM leaves in the three
matrix controls and two failing context leaves for the ordinary and debugger
scenarios. In a temporary copy of the implementation with the two review
fixes selectively reverted, the three cancellation-order leaves and the
debugger hook panic control failed at the intended assertions.

```sh
go test -json -count=1 \
  -run '^TestSuccessfulHost(CallDefersCleanupToDetachedResult|BackedOperationDefersCleanupToResult|CleanupSurvivesUnrelatedRetry)$' \
  ./test/integration/vm
go test -json -count=1 -run '^TestRunAfterFuncSurvivesExecutionAndMaterialization$' \
  ./pkg/engine
go test -json -count=1 \
  -run '^(TestDebugTerminationHookPanicKeepsOneChannelPerCleanup|TestSuccessfulHostCleanupFollowsCancellationCauseInAttemptOrder)$' \
  ./pkg/engine ./test/integration/vm
```

The commands below ran on the committed implementation. The broad pass covered
75 tested packages with 16,068 named passes, 18 pre-existing skips, and seven
packages with no tests. The focused race command had 1,308 named passes, with
coverage in all 11 selected packages and no skipped tests. The independent
reviewer also replayed the cancellation, normal termination, and overtaken-stop
regressions. `make fmt` and `git diff --check 7ddea064` passed.

```sh
go test -json -count=1 ./pkg/... ./test/integration/vm . ./uapi ./compat/...
selection='^(TestSuccessfulHost|TestReusableResult|TestRawVM|TestProtectedRetry|TestCancellationBypasses|TestGroupedWaitRelease|TestCleanupContextPreserves|TestRetainedHostAttempts|TestOverlappingCleanupRoutes|TestRunAfterFunc|TestRunHookReplacement|TestHookContextsAndPrimaryErrors|TestExplicitCloseFailure|TestOvertakenStop|TestSessionCloseHookPanic|TestSessionConcurrentCloseAfterHookPanic|TestDebugTermination|TestDebugSessionCloseWorkPanic|TestSealedScope|TestFreshCursorStandalone|TestBuildCollection|TestStagedMaterializer|TestDetachedTerminalCleanup|TestRuntimeForwardsCleanupReporter|TestOutputConsumerPanic|TestPoolConcurrentClose|TestStreamGroupIteratorCloseSeparates)'
go test -race -count=3 -json -run "$selection" \
  ./pkg/internal/cleanup ./pkg/internal/invocation ./pkg/runtime ./pkg/vm \
  ./pkg/vm/internal/data ./pkg/engine/internal/host ./pkg/engine/internal/session \
  ./pkg/engine ./pkg/debugger ./uapi ./test/integration/vm
go test -count=1 \
  -run '^(TestDebugTerminationHookPanicKeepsOneChannelPerCleanup|TestOvertakenStopReportsCleanupOnceWhenAfterRunPanics|TestSuccessfulHostCleanupFollowsCancellationCauseInAttemptOrder)$' \
  ./pkg/engine ./pkg/debugger ./test/integration/vm
make fmt
git diff --check 7ddea064
```

A clean detached worktree of the implementation passed `make verify-full`
with no tracked changes. This ran the race-enabled root, integration, and
nested-module tests, security and spec suites, staticcheck, revive, and CLI
compilation.

#### Paired performance qualification

Benchmarks compare the original `7ddea064`, reviewed `df49fce1`, and corrected
`31d7996a` on the same Apple M2 Max with Go 1.27.4, Darwin/arm64. The comparison
uses the same borrowing-only callback and replacement-hook fixtures on all
three revisions and copies the pool benchmark to the original revision. The six
matched rounds cover all six revision orders. Each invocation uses one CPU and
one sample. Benchstat compares the resulting medians.

```sh
go test -c -o vm.test ./pkg/vm
go test -c -o engine.test ./pkg/engine
go test -c -o materialization.test ./pkg/engine/internal/session
./vm.test -test.run='^$' -test.benchmem -test.benchtime=200ms -test.cpu=1 -test.count=1 \
  -test.bench='^BenchmarkCancellationSafepoint$/^(StraightLine|HostCallSequence|IteratorLoop)$/^Background$'
./vm.test -test.run='^$' -test.benchmem -test.benchtime=200ms -test.cpu=1 -test.count=1 \
  -test.bench='^Benchmark(CallContext(HostLoop|BorrowedHostLoop)|DetachedResultCleanup)$'
./vm.test -test.run='^$' -test.benchmem -test.benchtime=200ms -test.cpu=1 -test.count=1 \
  -test.bench='^BenchmarkPoolAcquireRelease$/^(Reuse|Dispose)$'
./engine.test -test.run='^$' -test.benchmem -test.benchtime=200ms -test.cpu=1 -test.count=1 \
  -test.bench='^BenchmarkSessionRun$'
./materialization.test -test.run='^$' -test.benchmem -test.benchtime=200ms -test.cpu=1 -test.count=1 \
  -test.bench='^BenchmarkProductionMaterialization$/^json$/^scalar$'
benchstat baseline-paired.txt reviewed-paired.txt final-paired.txt
```

Profiling both host loops with `-test.cpuprofile`, `-test.memprofile`, and
`-test.benchtime=1s` attributes about 46% of allocation volume in the
correctness-only comparison to the batched attempt views. Route creation
accounts for about 2%. Ordinary scalar and borrowing-only callbacks allocate
no per-attempt failure scope when they never consult it. Each still settles
its one-use view with an atomic pointer swap, which measured about 1% of CPU
samples. The run seals its scope once. Pending failure records and optional
AfterFunc forwarding are inactive in these workloads.

The first spill now covers up to 64 distinct call sites and later spills
retain the 32-view batch size. A five-round comparison against the same
correctness changes with the original batch sizing saved one allocation
on the 64-call sequence with unchanged bytes per operation. Benchstat found
no timing difference in that comparison (`p=0.690`). The measured loop
allocation counts were unchanged. The views are still one-use, and a late
deposit can only reach its originating reporter.

Median ns/op, B/op, and allocations/op per operation.

| Workload | 7ddea064 | df49fce1 | 31d7996a |
| --- | ---: | ---: | ---: |
| `CancellationSafepoint/StraightLine/Background` | 3347 / 0 / 0 | 3152.5 / 0 / 0 | 2857.5 / 0 / 0 |
| `CancellationSafepoint/IteratorLoop/Background` | 87978 / 12392 / 1540 | 52665.5 / 12392 / 1540 | 68087.5 / 12392 / 1540 |
| `CancellationSafepoint/HostCallSequence/Background` | 1796 / 24 / 1 | 4256 / 1128 / 4 | 4243 / 1128 / 3 |
| `CallContextHostLoop` | 16769.5 / 2184 / 133 | 19871 / 4296 / 137 | 18844.5 / 4296 / 137 |
| `CallContextBorrowedHostLoop` | 22694 / 2168 / 132 | 20405.5 / 4296 / 137 | 14043 / 4296 / 137 |
| `DetachedResultCleanup` | 334.25 / 56 / 2 | 241.6 / 56 / 2 | 157.4 / 56 / 2 |
| `PoolAcquireRelease/Reuse` | 33.195 / 0 / 0 | 36.015 / 0 / 0 | 35.715 / 0 / 0 |
| `PoolAcquireRelease/Dispose` | 2591.5 / 2320 / 20 | 1849.85 / 2384 / 20 | 1051 / 2384 / 20 |
| `SessionRun/no_hook` | 3415.5 / 1464 / 25 | 3098 / 1640 / 27 | 1967 / 1656 / 27 |
| `SessionRun/after_success` | 3792.5 / 1464 / 25 | 3833 / 1784 / 30 | 2158.5 / 1752 / 30 |
| `SessionRun/after_failure` | 4638 / 1584 / 29 | 4393 / 1904 / 34 | 2722.5 / 1872 / 34 |
| `SessionRun/before_replacement` | 4398.5 / 1464 / 25 | 3867.5 / 1832 / 31 | 2223 / 1776 / 31 |
| `ProductionMaterialization/json/scalar` | 743.75 / 424 / 9 | 742.3 / 504 / 10 | 810.5 / 520 / 10 |

The 64-call sequence is 136% slower than the original in this series
(`p=0.002`) and adds 1,104 B/op. The reviewed-to-corrected timing comparison
did not detect a difference (`p=0.589`). Both host loops reproducibly allocate
about twice the bytes of the original. Their timing varied widely across
rounds and a separate five-round exploratory series, so the medians do not
establish a consistent timing delta. Straight-line execution and idle pool
reuse remained allocation-free. The result's pending error field adds
16 B/op to scalar materialization and to ordinary sessions without hooks.
The larger first spill can reserve more slots in branches with many static
call sites and few actual invocations.

The remaining cost needs explicit maintainer acceptance. The recommendation
is to retain the isolated attempt views for the staged correctness fix,
acknowledge the measured overhead before merging, and qualify the same
host and allocation controls again at the atomic 2.7e cutover and during
2.7k contention and budget qualification. The alternative is to hold the
PR for a smaller representation or less costly settlement handshake that
still isolates retained contexts. No timing or allocation regression is
accepted by this record. The production budget default and ecosystem
publication remain deferred to their owning tasks.

## Confirmed defect to permanent regression

Each case counts physical cleanup **attempts** independently of the owner's counters. Record when a handle was opened, used and closed. For an error or panic record both primary and cleanup causes. Count setup/teardown effects even if the query returned the expected bytes.

| Finding and issue | Repair | Owning regression and expected observation |
| --- | --- | --- |
| OW-01 [#1124](https://github.com/MontFerret/ferret/issues/1124) | e/j | VM COLLECT under key 7 returns [7]. Three discarded acquisitions each close once. Escaping projections preserve all original identities until result close. |
| OW-02 [#1131](https://github.com/MontFerret/ferret/issues/1131) | e | Raw VM nested array/object, spread, overwrite/delete, cycle, sorted/UDF list and failure after insertion. Loans get zero, every owned child gets one, including with no reachable result. |
| OW-03 [#1132](https://github.com/MontFerret/ferret/issues/1132) | e | VM host Set and SetAt record accepted/rejected/partial writes. Keep valid aliases through protected recovery. Drain on unhandled failure and close accepted acquisitions once on success. |
| OW-04 [#1133](https://github.com/MontFerret/ferret/issues/1133) | g/e | Native/Universal outputs preserve borrowed root, children, map keys and yields through normal and failed JSON/MsgPack/decorated encoding. Genuine acquisitions still close. |
| OW-05 [#1134](https://github.com/MontFerret/ferret/issues/1134) | h/e | VM FOR, runtime.ForEach, SDK decode and codec traversal keep self-returning sources usable. An independent cursor closes at operation end. 2.7h: declared producers (`TestForLoopHonorsBorrowedCursorDeclarations`, `TestBorrowedCursorGrantsAreLoans`, `TestSDKWrappersDeclareCursorGrants`); undeclared producers at 2.7e. |
| OW-06 [#1135](https://github.com/MontFerret/ferret/issues/1135) | h | ToList/ToMap/ToInt/ToFloat release an independent cursor once on success and read failure. Preserve read and close causes. 2.7h: `TestFreshCursorStandaloneSettlesOnEveryExit` for a declared fresh cursor. |
| OW-07 [#1136](https://github.com/MontFerret/ferret/issues/1136) | h/e | Singular WAITFOR opens one subscription and closes once on match and exhaustion. Fail-on-second-close must stay silent. Add timeout/cancel/partial group cases. 2.7h: `TestWaitForSubscriptionClosesOnce`, `TestManagedStreamGroupOpensEachArmOnce`. |
| OW-08 [#1137](https://github.com/MontFerret/ferret/issues/1137) | i/e | Result and failed run drain multiple faulting closers. Verify order, panic payload, stack, ordinary sentinels and original execution panic identity. No retry on VM close. 2.7i: the legacy closer set, failed-run teardown and `VM.Close` attempt every closer and return or report the failures; `TestCloserSetAttemptsEveryCloserAfterAPanic`, `TestVMCloseAttemptsEveryCloserAfterAPanic`, `TestRawVMPrivateCleanupFailureFollowsAPanicToTheBoundary`. The ledger drain stays with e. |
| OW-09 [#1138](https://github.com/MontFerret/ferret/issues/1138) | h | VM ordinary/timed iteration preserves a fault joined with EOF. Wrapped all-EOF ends normally. Also check read and release causes together. 2.7h: `TestIterationPreservesFaultJoinedWithEOF`, `TestTimedIterationPreservesFaultJoinedWithEOF`, `TestIsIteratorEOF`. |
| OW-10 [#1139](https://github.com/MontFerret/ferret/issues/1139) | e/j | Grouped, ungrouped, fused and generic COUNT/selectors preserve scalar results and settle the three resource inputs once apiece. |
| OW-11 [#1140](https://github.com/MontFerret/ferret/issues/1140) | h/i | VM spread pairs returned and panicking reads on an independent cursor. Install cleanup before first read. One attempt on either path. 2.7h: `ForEach` (spread's traversal) settles under `defer`; `TestFreshCursorStandaloneSettlesOnEveryExit/ForEach/panicking read`. 2.7i: the release failure of a panicking traversal reaches the enclosing boundary or the reporter; `TestPrivateTraversalPanicRoutesReleaseFailureToItsBoundary`, `TestRawVMPrivateCleanupFailureFollowsAPanicToTheBoundary`. Undeclared producers inside a VM execution stay with e. |
| OW-12 [#1141](https://github.com/MontFerret/ferret/issues/1141) | i | Ordinary/debug session close hooks panic with one permit. Verify other hooks, independent service closes and immediate readmission with a usable VM. 2.7i: `TestSessionCloseHookPanicDoesNotStrandCapacity/{ordinary,debug}` and `TestSessionConcurrentCloseAfterHookPanicRunsCleanupOnce/{ordinary,debug}`. |
| OW-15 [#1142](https://github.com/MontFerret/ferret/issues/1142) | c | Alpha accepts a NaN-containing comparable key twice. Beta rejects unmanaged admission without closing, and two aliases of a canonical managed wrapper close once, irrespective of value equality. |
| OW-21 [#1143](https://github.com/MontFerret/ferret/issues/1143) | h/i | Reverse, Shuffle and immutable Merge population failures and panics each release the fresh destination once. Borrowed inputs and their children remain open. 2.7h: the three `*ReleasesDestinationOnPopulationPanic` tests and `TestBuildCollectionRollsBackOnErrorAndPanic`. 2.7i: the rollback failure of a panicking population is routed instead of dropped; `TestBuildCollectionPanicRoutesRollbackFailure`. The managed destination stays staged. |
| OW-22 [#1144](https://github.com/MontFerret/ferret/issues/1144) | g/i | At ordinary/debug completion, a panicking or failing materializer sees an open resource, then the result closes once before session teardown. 2.7i: the release failure after a materializer or hook panic is reported; `TestDetachedTerminalCleanup/*/panic/*`, `TestSessionWorkPanicReportsResultCleanupFailure`. The Beta materializer stays staged. |

OW-13 is a documented reporting limitation (i), closed for the legacy cleanup authority by `WithCleanupErrorReporter` (see the [2.7i record](#task-27i--fault-isolated-teardown-and-secondary-diagnostics)) while consumption stays open under [#1081](https://github.com/MontFerret/ferret/issues/1081), OW-14 a producer contract gap (d/e/f), OW-16 a measured consumption risk (j/k), OW-17 an identity precondition (c/f), OW-18 supported raw behavior (e/g), OW-19 a test-side adoption weakness (m), and OW-20 an unconfirmed alias hypothesis (j/m). Keep their controls separate from the 15 confirmed defects. Add raw escaping tests with zero test-side adoption, and compare same-key writes/cell unwind across all optimization levels.

## Historical leaf accounting

The [audit replay instructions](resource-ownership-review.md#6-reproducible-evidence) describe the five immutable overlay files. On the audited source 80 of 275 leaves failed their target expectations, while 195 passed positive controls or descriptive assertions. A descriptive pass can reproduce a defect. For each selector family below, keep its historical inputs and independent observations. For Beta, update resource producers to express the fixture's known origin, replace defect-pinning assertions with the indicated oracle and record the permanent test name for each leaf. Preserve caller-provided loans and denied/conflicting adoptions as separate negative controls.

| Replay family and count | Complete selection | Beta oracle |
| --- | --- | --- |
| [FQL](resource-ownership-evidence/fql_test.go.txt) · 93 | At each of None/Basic/Full: all 25 named table cases, materialize_discard, after_store_host_error/cancel, retention_16/64/256. | Keep explicit FQL values, order, original identities and access while open. Every fresh handle closes once by its boundary. All loan counts stay zero. For retention use a sufficient limit to exercise each size, then a small limit to test exhaustion. |
| [Iterator](resource-ownership-evidence/iterator_test.go.txt) · 21 | Nine direct Go cases (ForEach self/distinct, SDK self, four conversions and two failed conversions). Four per level (borrowed-self, produced-self, distinct and subscription). | Self grants add no close. The produced source remains usable after iteration. Release a distinct cursor at traversal exit and a subscription exactly once. Preserve read counts and faults. |
| [VM](resource-ownership-evidence/vm_test.go.txt) · 69 | Per level: five direct/echo/cell/value-and-error cases, three host writes, self iterator, mixed EOF, failed-run panic, two subscription outcomes, two spread faults, two overlap variants, four host containers, and indexed opaque write (22 × 3). Three standalone leaves: identity, result cleanup panic and explicit bytecode close. | Retain borrower, access, failure and write observations. A producer that explicitly adopted before returning value+error stays accounted for. Require one close for two authorized alias closes, no double ownership across results, and preserved read and cleanup causes. Invalid admission leaves the existing owner intact. |
| [Embedding](resource-ownership-evidence/embedding_test.go.txt) · 82 | 69 boundary cases: five raw and nine each native/Universal per level. Six pooled raw cases (direct/nested at three levels), four ordinary/debug close-hook controls, three retained-debug cases (close-paused, return-scalar, return-loan). | Raw and detached paths agree on loans and acquisitions, including missing/failed codec, duplicate/echo input and decorated output. Pool shutdown preserves both open results. Check capacity and physical counts after hook faults. Read, rejected/admitted resume and terminal encoding never take a loan. |
| [Factory and materializer faults](resource-ownership-evidence/panic_test.go.txt) · 10 | Three Go factory operations × error/panic. Four completion pairs on one debug-compiled plan (ordinary/debug × error/panic, effective None). | Compare identical injection sites. Preserve primary outcome and assert one destination or result close per case. |

No historical debugger or direct Go leaf can substitute for a missing ordinary optimization level. The [core testing specification](../engineering/core-testing-specification.md#7-independent-verification-workflow) governs candidate verification. Independently enumerate expected names, require exact selection and zero skipped leaves, report new cases separately, and test that deliberate wrong expectations fail.

## Additional Beta gates

- **Lifetime and escape.** In fresh fixtures at None, Basic and Full, exercise ordinary recursion and eligible tail recursion, frame reuse, mutable captures, shared aliases, fused/generic aggregation and opaque storage followed by protected recovery. Observe an open handle through the surviving alias. Use forced unhandled failure, cancellation and panic at the same site. Open two raw results, close them in both orders across VM reuse/shutdown. Include a foreign adoption rejection, an ordinary borrow with its lender kept alive, and independently valid leases.
- **Race and rollback.** Use barriers, deterministic cancellation points, separate parent/cause sentinels and `go test -race` at the owning layers. Exercise adopt-before/after cancellation and revocation, two workers offering the same handle, different owners competing, same-owner duplicate at capacity, revoked contexts after pool reuse and close during another cleanup. Hold a factory between reservation and publication, then revoke, complete, roll back and reacquire capacity. Include idle reservations, nested helpers, nested *independent* factories and worker return after a contract-violating unjoined callback. Count factory starts, committed grants, rollback attempts and free slots independently.
- **Cleanup fault isolation.** Force an early cleanup to panic and another to return a sentinel. Check LIFO ordering with successful attempts between faults. Check errors.Is/As for primary, cancellation and cleanup, the stack and payload of each panic, reporter failure and identity of a separately propagated primary panic. Exercise result reentry, repeated supported Close calls, pool disposal and one-permit session readmission. The independent verifier must observe both capacity and the actual service callback.
- **Budget.** With a known limit L, exercise 0 live, L−1, L and an additional fresh request. Zero factory starts on limit rejection. No new charge for a loan or duplicate. Include a blocked cleanup, operation-local cursor, previously producer-owned direct transfer rejected at capacity without an implicit close, new result-scoped materializer acquisition, and successive/overlapping results. Check live managed charges and peak physical opens using independent counters on every transition. Two independent executions may each spend L. Count failed physical releases as attempts and report remaining physical handles separately.
- **Memory and costs.** At fixed peak concurrency, increase total acquisitions and early releases by orders of magnitude. Sample ledger entries, reservation/order storage and retained heap after warm-up and GC, including held stale aliases and after result close. Require storage proportional to outstanding/high-water capacity, no per-settlement growth and no retained VM or result through an alias. Record ns/op, B/op, allocs/op, peak and post-failure live handles. Keep empty ownership paths allocation-free wherever the baseline is allocation-free. Avoid synchronization per ordinary scalar value. Also measure fixed/variadic host calls, recursive UDFs, grouping, discard/alias-heavy results, codec paths and private iteration.
- **Comparison basis.** Repeat the [four audit benchmarks](resource-ownership-review.md#11-compatibility-resource-consumption-and-performance) using the same workload, toolchain, architecture, benchmem settings and at least five samples per revision. Full medians on the audit's M2 Max/Go 1.27.4 were 98.92 ns/op, 0 B/op and 0 allocs/op for scalar binding mutation, 125.0/24/1 for the zero-argument host call, 43,186/34,520/654 for custom projection, and 540,683/234,993/29,365 for discarded results (ns/op, B/op, allocs/op). Re-establish a paired local baseline on different hardware. Investigate repeatable deltas under the [benchmark policy](../engineering/testing.md#significant-changes-and-benchmarks). Qualify normal workloads and controlled exhaustion before proposing a finite default. A docs-only revision supplies no production performance delta.

## Task 2.7i.2 — Invocation isolation cost and retention

This corrective task continues draft PR #1182 from reviewed head
`642641305debc094b97e37fae2fa196cbd347262`. A fresh fetch found no intervening
branch commits. The comparison retains original `7ddea06439c4110e5ae54be0cfb09849d267fc7b`,
reviewed 2.7i `df49fce16dcdfd45afd7f8bfcbf4e55b0fc83a50`, and 2.7i.1 implementation
`31d7996ae8f03312506b550b12409ceafe6a6ad5` as distinct historical revisions.
The existing qualification above is unchanged. New measurements use Linux/amd64,
AMD EPYC 9V74 and Go 1.27.4, rather than the historical M2 Max/Darwin environment.
The [evidence directory](resource-ownership-2.7i.2-evidence/README.md) contains
replay instructions, raw timing samples, statistical summaries and retention logs.

### Findings and selected representation

| Finding | Disposition |
| --- | --- |
| F1: linear invocation allocation traffic | Each view is now one atomic descriptor pointer (8 bytes on 64-bit targets), replacing a context pointer plus atomic scope pointer (16 bytes). Lifetime identity still requires non-reusable storage; cumulative allocation remains linear. Actual diagnostics remain lazy. |
| F2: sparse allocation and batch retention | Removed static-call-site sizing. The embedded first view is followed by fixed batches of 16 views, allocated only when exhausted. No historical batch list is retained. This bounds untouched spill amplification to 128 bytes per retained batch on amd64. Scope-consulting neighbors can still amplify retention; this residual decision remains open below. |
| F3: late lookup allocation and identity | `TestHostAttemptScopeIdentity` failed against the reviewed implementation for both early and first-late lookup. Issued scopes now remain attached and are sealed in place; first-late lookup atomically installs a sealed scope. Subsequent late lookups allocate nothing and preserve identity. |

An untouched view points to its run's immutable open descriptor. First scope
lookup creates an independent scope and private descriptor, installed by CAS.
Untouched settlement CASes the open descriptor to the run's immutable finished
descriptor. A losing lookup reloads the winner; a losing settlement seals the
installed private scope. An already-consulted invocation keeps its descriptor
and seals its scope under the existing scope lock. Deposits before sealing are
drained into the invocation outcome; deposits after sealing use the original
reporter. No reporter runs under that lock. Neither late lookup nor retained
scope access can reopen an invocation or reach a later diagnostic boundary.

Private scope and descriptor allocations remain separate deliberately: retaining
only a scope need not retain its descriptor, run or parent. Concurrent losing
lookups can allocate temporary discarded private state; the ordinary untouched
path allocates none. Diagnostic occurrence storage still grows with actual
undelivered failures, including repeated occurrences of the same error instance.

Host dispatch now installs its settlement defer inside the existing dispatcher,
after the unchanged cancellation and bound-function checks. All callback arms
return directly into named results. An ordinary failed return receives its own
cleanup; success, recovered private panic, propagated panic and Goexit preserve
their existing run-owned diagnostic channel. This removes one dispatch wrapper
and avoids issuing a view when cancellation or binding already prevents a call.
Arity dispatch and its argument handling remain single implementations.

No public API, FQL semantics, cancellation safepoint, acquisition authority,
producer registration, resource budget, reporter fallback, or result delivery
policy changes. Production `Adopt` remains unavailable. Tasks 2.7e and 2.7k
remain outside this work.

### Allocation attribution and rejected alternatives

On amd64 the reviewed route is 40 bytes, owned route 80, view 16, scope 48 and
result 72. The candidate route is 32 bytes, owned route 104 (112-byte allocation
class), view 8, descriptor 16, scope 48 and result 72. The reviewed 64-call
sequence adds exactly 80 bytes of run state plus a 1,008-byte first spill rounded
to 1,024: the reported additional 1,104 B/op. The candidate instead allocates
112 bytes of run state plus four 128-byte spills: 624 additional bytes, a 43.5%
reduction. Its 648 B/op total includes the unchanged 24 B/op baseline.
For 128 static sites but two dynamic calls, the reviewed first spill reserves
64 views: 1,024 payload bytes plus the pointer-bearing allocation header crosses
into the 1,152-byte class, totaling 1,232 B/op with the route. The selected policy
uses 112 + 128 = 240 B/op, independent of static sites (80.5% less). These are
bookkeeping-only measurements; allocator headers and rounding explain why payload
size alone is insufficient.

The scalar loop's incremental allocation drops from 2,112 to 1,120 B/op (47.0%);
the borrowing loop drops from 2,128 to 1,136 B/op (46.6%). The different original
increments reflect the cancellable versus Background parent fixtures. The larger
shared descriptor state adds 32 allocated bytes per routed run, including runs
that dynamically execute no callbacks. Straight-line programs that cannot reach
host code still allocate no route.

The initial allocation profile attributed 44.4% of total sampled host-loop
allocation volume to view spills and 1.7% to route creation; compilation setup
also appears in that profile. This corroborates the historical attribution's
applicability without treating its percentages as constants. Escape diagnostics
confirm heap-backed exposed views. The dispatcher cannot inline, and deferred
settlement prevents wrapper inlining; removing only a settlement atomic would
not address allocation or dispatch costs.

Compared independently before the combined dispatcher change:

- Compact views with the old static sizing reduce bytes but preserve sparse
  overreservation and showed a timing regression in the short exploratory series.
- Fixed batches of eight reduce sparse waste further but increase the 64-call
  sequence to ten allocations and the loops to 149.
- Geometric batches of 4/8/16/32 reserve 92 spill slots for the 64-call sequence,
  producing 872 B/op; they miss the allocation-volume goal at that boundary.
- Fixed batches of 16 retain the 648 B/op sequence and 3,304 B/op loops with six
  and 141 allocations respectively. This is the selected bounded compromise.
- Additional inline capacity would enlarge every routed run, including dynamic
  zero-call paths. It was rejected on layout/retention grounds rather than
  claimed as a measured timing result.
- Reusing exposed contexts, removing synchronization, classifying callbacks, and
  disabling routing with a nil reporter were excluded by contract.

The exploratory comparisons are not substitutes for the six-round primary
campaign. In particular, fewer allocated bytes do not establish lower latency.

### Retention and permanent controls

A retained view reaches its bounded backing batch and originating owned route.
That route contains the embedded first view, shared descriptors, run scope and
parent context. Other views in that same batch can retain their private scopes;
sealed scopes clear pending occurrences. There is no link to subsequent batches
or executions. Run storage releases its current batch and route at settlement.
The parent and reporter remain live because their observable behavior is required.
Caller-provided values and reporter closures can legitimately retain arbitrary
application objects; this is distinct from a bookkeeping leak.

The opt-in allocation/live-heap experiments separately measure no retention, one
view, fixed 16 views, one per 32 dynamic invocations and complete retention at
65,536, 262,144 and 1,048,576 invocations. Holder-slice capacity is reported
separately; totals include its allocation and growth. Releasing references is
measured by a further GC. Separate lifecycle experiments cover repeated pooled
execution, debugger commands and delivered failures. None asserts an absolute
machine-specific heap limit in CI.

Permanent controls include `TestHostAttemptScopeIdentity`,
`TestHostAttemptConcurrentLookupAndSettlement`,
`TestHostAttemptCoordinatedScopeSettlement`,
`TestHostAttemptRetainedAcrossPoolReuseAndRetry`,
`TestHostAttemptRetainedAcrossDebuggerCommands`,
`TestHostAttemptRetainsOnlyContextDependencies`, and
`TestHostAttemptSettlesBeforeGoexit`. The coordinated test fixes the ordering of
active concurrent lookups and pre-seal deposits; the stress race also explores
first lookup versus settlement. Every diagnostic occurrence is counted without
deduplicating shared error instances. Existing cancellation-by-arity tests now
also assert that canceled dispatch issued no view.

The weak-reference test verifies closed raw VM and result reclamation while a
retained context keeps its parent/reporter payloads live, followed by payload
reclamation after release. This does not prove arbitrary caller closures release
objects. It also does not remove the preexisting native session limitation:
`runScope` coallocates execution and materialization contexts, so retaining a host
context can retain the sibling materialization parent, including the original
caller after a replacement hook. Clearing it would break retained codec-context
semantics; splitting allocations requires a separately qualified production
allocation trade-off. That bounded-per-run limitation remains explicit.

### Measured live memory

At 1,048,576 dynamic calls, the initial paired retention runs measured:

| Retained references | Reviewed allocated bytes / post-GC live delta | Candidate allocated bytes / post-GC live delta |
| --- | ---: | ---: |
| None | 16,777,744 / -896 | 8,388,720 / -1,456 |
| One | 16,777,408 / -1,264 | 8,388,720 / -1,344 |
| Fixed 16 | 16,777,712 / -768 | 8,388,912 / -976 |
| One per 32 calls | 18,078,864 / 17,078,432 | 9,690,512 / 4,496,160 |
| Every call | 61,725,952 / 25,860,880 | 53,337,376 / 17,472,304 |

All released-reference deltas returned within two KiB of the run's baseline.
The no-retention and fixed-reference series show no growth trend in post-GC
bookkeeping across 65,536/262,144/1,048,576 calls; cumulative allocation still
grows linearly. Negative deltas are baseline noise and reclamation of fixture
setup, not negative retention. Complete-retention totals include a 9,084,928-byte
holder capacity and its transient growth. The marginal view traffic is eight
versus sixteen bytes per dynamic invocation.

A separate retained overlay samples heap every 4,096 calls and adds a true
one-per-physical-batch scenario. It reports approximately 3.4–3.5 MB sampled
pre-GC peaks without retained contexts on both implementations: halving cumulative
traffic does not halve the GC heap target. With every invocation retained, sampled
peaks are 36.7 MB reviewed and 27.3 MB candidate; post-GC deltas are 25.9 MB and
17.5 MB. These are sampled peaks, not guaranteed maxima.

Retaining one reference per physical batch keeps 32,769 reviewed references
versus 65,537 candidate references at this invocation count. Post-GC totals are
17,079,736 and 8,994,328 bytes, including holder capacities of 303,104 and 606,208
bytes. Untouched backing amplification per retained spill is 512 bytes reviewed
versus 128 candidate; the inline first view and fixed route are separate costs.
Releasing these holders again returns near baseline. The overlay and its raw logs
are retained so these observations can be reproduced independently of CI.

At 100,000 executions/commands with a fixed retained set, candidate pooled,
debugger and delivered-failure experiments allocate approximately 21.6, 17.6 and
39.2 MB cumulatively while post-GC deltas stay near baseline. Their 1,000 and
10,000 points likewise show no accumulation. The fixed run-state increase is
visible against reviewed totals of 18.4, 14.4 and 34.4 MB; scope-consulting failure
paths additionally allocate a private descriptor. These are limits of the selected
trade-off, not leaks. Weak-reference tests independently validate reclamation
rather than relying on small differences between noisy heap totals.

### Consulted scopes: residual batch-retention decision

A late qualification probe consulted every invocation's scope before settlement.
With **the same 32,768 retained invocation indices** (one per 32 calls) among
1,048,576 calls, the selected 16-view batches retain 38,050,520 post-GC bytes,
including the 303,104-byte holder capacity. An otherwise identical unbatched
single-word-view overlay retains 2,662,368 bytes with the same holder. Retaining
one view pins its entire allocation, including private descriptors and sealed
scopes belonging to unretained neighbors. Pending occurrence storage has been
drained; this is empty scope/descriptor bookkeeping, not undelivered diagnostics.
Fixed live-reference counts remain bounded, and releasing holders reclaims it.

For context, the reviewed implementation's true-one-per-batch consulted probe
retains about 17.1 MB versus the candidate's 76.1 MB, but those runs retain
different context counts and the reviewed implementation discards scope identity.
They are **not** a correctness-equivalent retention comparison. The same-index
candidate/unbatched comparison above isolates backing-allocation amplification.

The unbatched overlay changes only the allocation batch size to one. Six
alternating, one-second sequence samples measure 4,075 versus 4,744 ns/op
(+16.40%, `p=0.026`), 648 versus 640 B/op, and six versus 65 allocations/op for
selected/unbatched. It preserves independent reclamation but materially worsens
ordinary dispatch latency and allocation count. Its sources and measurements are
retained as evidence; it is not shipped. No synchronization is weakened.

Independent review identifies this as a **material unresolved finding** against
the task's §6.4 requirement to avoid unnecessary private-state retention across
unrelated invocations. Subtracting the equal holder capacities gives about 1,152
versus 72 bytes per live retained context: exactly 16-fold amplification.
Boundedness does not establish compliance with that requirement.

Under the bounded-review rule in task §13, this is a concrete remaining maintainer decision: accept bounded co-batch sealed
scope retention to preserve ordinary-call performance, or prefer independent
view allocations despite the measured cost. F2 is mitigated for untouched and
sparse execution, **not universally closed for scope-heavy retention**. The task
does not silently choose acceptance or start an unrestricted redesign.

### Matched performance campaign

The candidate production implementation is `2188a25d`; regression coverage is
committed at `8a33a96f`, with a declaration-only lint correction at `afaf3053`. Primary binaries were built before timing from that
production implementation with equivalent fixtures. Six rounds exercised all
six original/reviewed/candidate orders, using CPU affinity 2, `-test.cpu=1`,
`-test.benchtime=1s`, `-test.count=1` and `-test.benchmem`. No builds, verification
or profiling overlapped this campaign. Each of the 13 workload names has exactly
six samples per revision. Values below are median **ns/op / B/op / allocs/op**.

| Workload | Original | Reviewed 2.7i.1 | Candidate |
| --- | ---: | ---: | ---: |
| `CancellationSafepoint/StraightLine/Background` | 4775.5 / 0 / 0 | 4236.5 / 0 / 0 | 4357 / 0 / 0 |
| `CancellationSafepoint/IteratorLoop/Background` | 57385 / 12392 / 1540 | 72034 / 12392 / 1540 | 67375.5 / 12392 / 1540 |
| `CancellationSafepoint/HostCallSequence/Background` | 1886 / 24 / 1 | 3956 / 1128 / 3 | 3964.5 / 648 / 6 |
| `CallContextHostLoop` | 17155.5 / 2184 / 133 | 23861 / 4296 / 137 | 20303 / 3304 / 141 |
| `CallContextBorrowedHostLoop` | 15494 / 2168 / 132 | 24683 / 4296 / 137 | 22972.5 / 3304 / 141 |
| `DetachedResultCleanup` | 174.15 / 56 / 2 | 200.55 / 56 / 2 | 187.05 / 56 / 2 |
| `PoolAcquireRelease/Reuse` | 40.255 / 0 / 0 | 39.805 / 0 / 0 | 39.135 / 0 / 0 |
| `PoolAcquireRelease/Dispose` | 1201.5 / 2320 / 20 | 1198 / 2384 / 20 | 1175.5 / 2384 / 20 |
| `SessionRun/no_hook` | 2536 / 1464 / 25 | 2797 / 1656 / 27 | 2906.5 / 1688 / 27 |
| `SessionRun/after_success` | 2607.5 / 1464 / 25 | 3069 / 1752 / 30 | 3121.5 / 1784 / 30 |
| `SessionRun/after_failure` | 2984 / 1584 / 29 | 3491.5 / 1872 / 34 | 3591.5 / 1904 / 34 |
| `SessionRun/before_replacement` | 2630 / 1464 / 25 | 3165.5 / 1776 / 31 | 3123 / 1808 / 31 |
| `ProductionMaterialization/json/scalar` | 892 / 424 / 9 | 977.9 / 520 / 10 | 1011.85 / 552 / 10 |

Against the reviewed head, the scalar loop improves 14.91% (`p=0.009`, n=6).
The 64-call sequence has **no demonstrated latency improvement** (`p=0.699`),
and the borrowing loop's median reduction is not statistically established
(`p=0.180`). The sequence's 95% intervals are ±16% on both sides. No other
primary workload establishes an incremental latency regression at the reported
significance threshold; this is not an equivalence guarantee. A separate six-round,
order-balanced three-second sequence comparison gives 4,102 versus 3,957 ns/op
(`p=0.310`, intervals ±7%/±6%). Longer samples likewise do not establish the
required material sequence improvement. The complete
benchstat output retains uncertainty for every workload.

Normalized sequence costs are 29.47 / 61.81 / 61.95 ns per invocation for
original/reviewed/candidate, including amortized execution overhead. Additional
bookkeeping is 17.25 versus 9.75 bytes per invocation at this fixed length; the
marginal untouched view itself is eight bytes. Scalar-loop whole-workload costs
are 134.03 / 186.41 / 158.62 ns per invocation, and borrowing-loop costs are
121.05 / 192.84 / 179.47 ns. These are not isolated callback dispatch timings.

The selected batch policy increases sequence allocations from three to six and
loop allocations from 137 to 141. Shared descriptors add 32 B/op (6.15% for scalar materialization) to each routed
session/materialization control. Those fixed costs require explicit acceptance,
especially for dynamic zero/one-call programs. A final host-loop profile assigns
29.9% of sampled allocation volume to view spills and 3.25% to route creation;
59.6% is attributed directly to dispatch's existing argument allocation. CPU
samples still include allocator/GC write-barrier work, cancellation checks,
view initialization and settlement. The settlement method accounts for 2.48%
flat / 6.05% cumulative samples, with CAS also sampled separately. This does not
support weakening synchronization as a useful or permissible shortcut.


Additional compiled invocation benchmarks passed all 67 selected workload leaves
per reviewed/candidate side (storage, late lookup and compiled programs), with
200 ms samples recorded as exploratory allocation controls, not statistical
latency claims. They cover dynamic zero calls, sparse one/two-call programs,
counts through 1,024 and a 65,536-call loop, scope/private operations, recovery,
retry, cancellation, context access, retention and production results. The
native replacement-hook host benchmark separately returns and checks `42` through
the replacement context. First-late resolution is excluded from the late-lookup
loop; reviewed lookup allocates 48 B/op each time and candidate lookup allocates
zero after resolution.

### Verification and independent review

Verification used Go 1.27.4 for focused/affected tests, race selections and the
benchmark campaign. Formatting and the clean full gate use CI's Go 1.26.0 with
staticcheck v0.7.0, revive v1.15.0 and repository-pinned auxiliary tools.

| Command / selection | Outcome |
| --- | --- |
| Reviewed `go test -json -count=1 -run '^TestHostAttemptScopeIdentity$' ./pkg/vm` | Expected failure: both early and first-late lookup report changed settled scope identity. |
| `make fmt`, `git diff --check`, and clean-worktree `git diff --exit-code` | Pass; no generated or unrelated rewrites remain. |
| `make verify-full` in clean worktree at `afaf30539d8a123baad038b98378a28f35af8471` | Pass, exit 0, 10.376 s for the rerun after lint correction. 92 package `ok` entries, including Go cache hits. The preceding full attempt executed tests successfully before its lint failure; the declaration-only correction invalidated the VM test/lint checks, which the rerun passed. Includes race suites, tool modules, security/specification tests, pinned static analysis and CLI compilation. |
| Final `go test -json -count=1 ./pkg/... ./test/integration/vm . ./uapi ./compat/...` | 16,084 named passes in 75 tested packages; 20 skips (18 existing plus two opt-in memory experiments), no failures. Seven package entries have no named tests and are not treated as passing test coverage. |
| Original 2.7i focused race selector, extended with `TestHostAttempt`, `-count=5` | 2,515 named passes in 19 packages, five opt-in memory skips, no failures or empty package selections. |
| 2.7i.1 focused race selector, extended likewise, `-count=3` | 1,356 named passes in 11 packages, three opt-in memory skips, no failures or empty package selections. |
| `CGO_ENABLED=1 go test -race -count=20 -json -run '^TestHostAttempt' ./pkg/vm` | 320 named passes, 20 opt-in memory skips, no failures or empty selections. |
| `GOOS=linux GOARCH=arm64 go test -c ./pkg/vm` | Compile pass; DWARF reports an 8-byte view and 104-byte owned route. No arm64 execution or timing. |
| `GOOS=linux GOARCH=386 go test -run '^$' -exec=true ./pkg/vm` | Compile-only pass. An attempted executable run failed with `exec format error`; this environment cannot run Linux/386 binaries. |
| `FERRET_RETENTION_EVIDENCE=1 go test -v -count=1 -run '^TestHost(AttemptRetentionEvidence|LifecycleRetentionEvidence)$' ./pkg/vm` | All 24 measurement leaves pass; raw totals and post-GC observations retained separately. |

All 54 original named regressions and all 17 distinct named follow-up regressions
extracted from the 2.7i.1 qualification appear in the affected-run pass events.
The retained coverage manifest also lists their executed subtests rather than
using a parent pass as evidence of every mode. The two historical race command
files preserve the exact selectors and packages.

Setup failures were investigated rather than counted as test outcomes: the
initial sandbox could not reach the Cloud proxy; an approved retry fetched the
repository and dependencies. The preinstalled `go` command was a board game,
so official toolchains were installed under the workspace. An initial escape
analysis command used a read-only cache; rerunning with a writable task cache
resolved it. Formatting initially encountered unavailable nested-module imports,
then an intermediate benchmark compile error; the imports and fixture were
corrected before the final gate. Raw logs preserve these unsuccessful attempts. The first clean full gate at
`8a33a96f` passed tests and then found a redundant benchmark type declaration in
revive; `afaf3053` corrects it without changing benchmark behavior.

Fresh independent review used the original base's `REVIEW.md` (identical at the
reviewed head), both the complete PR diff and incremental candidate diff, and
untracked regression files before their commit. It found no concrete production
correctness defect in descriptor transitions, named-return settlement or
ownership/context propagation. It found and prompted corrections to the borrowed
fixture, stale holder-slice references, deterministic consulted-before-settlement
coverage, and raw VM/result/context dependency reclamation coverage. The reviewer
also identified the native sibling-context retention limitation documented above.
A source/evidence recheck at `8a33a96f` found no new material production issue;
the subsequent `afaf3053` change only removes a redundant benchmark declaration
type to satisfy lint. The final clean gate covers that correction.
A final consulted-scope probe and independent recheck then identified the
material F2 sibling-private-state finding quantified above. It remains open;
unconditional task acceptance is not recommended. The reviewer performed read-only inspection; executed test evidence is reported
separately. No tests or benchmarks are attributed to the reviewer.

### Remaining acceptance requirements

F3 is corrected and F1/F2 ordinary allocation/retention costs are reduced;
consulted-scope batch amplification remains an explicit F2 limitation. The 8-byte view
target is achieved; incremental loop allocation falls approximately in half,
and the sequence's extra bytes fall 43.5%. The required material 64-call latency
improvement has **not** been demonstrated. The sequence remains about 110% slower
than the pre-2.7i original in this campaign. More allocations per execution and
32 additional bytes of fixed routed-run state are explicit residual costs.
Native arm64 performance remains unmeasured; cross-compilation is not native
performance qualification. The native sibling-parent retention limitation is
preexisting and requires a separate allocation/retention decision if unacceptable.

Recommendation: retain the code as a **draft proposal**, and require an
architecture decision or further correction before accepting **Task 2.7i.2 or
Task 2.7i performance**. Not all mandatory retention requirements are established
by this candidate. Maintainers must
explicitly accept the remaining sequence latency, fixed-run overhead, allocation
count, consulted-scope batch amplification and native retention limitations,
or request a further bounded correction. No
prior acceptance is inferred, and this task makes no acceptance decision on the
maintainer's behalf. PR #1182 remains draft and unmerged.

## Task 2.7i.3b — Comparative runtime and invocation-cost research

The [research bundle](resource-ownership-2.7i.3b/README.md) adds source-backed
comparisons of eight runtimes, matched four-revision native Darwin/ARM64
measurements, component/escape/profile attribution, retained-context/GC controls,
and isolated invocation/frame/lifecycle experiments. Production source and the
host callback API are unchanged. The earlier section's native-ARM64 limitation
describes the evidence available at Task 2.7i.2; the new bundle supplies native
measurements without rewriting that historical record.

Independent two-word views reduce consulted-sibling retention but increase
ordinary allocation bytes/counts and do not uniformly improve throughput.
A compiler-informed defer ablation distinguishes frame bookkeeping from
open-coded-defer fallback. Shared ownership/diagnostic lifecycle machinery is
only partially prototyped and is not a correctness-equivalent VM candidate.
The bundle ranks further evaluation options and preserves their missing
contracts. It does not select a production architecture, activate 2.7e, close
the consulted-sibling finding, accept Task 2.7i performance, or authorize a merge.
