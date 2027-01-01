# Compatibility and migration

**Protect ordinary released extensions. Version the changes that require an ownership decision.** An alpha.64 function accepting `context.Context` and a P function accepting `runtime.CallContext` cannot both be assigned to one Go function type. Go has no overload that preserves both `sdk.Acquire` signatures either. A void adopter cannot tell its caller that the result refused a transfer. Those are three independent problems.

## Baseline

Recounted from the [saved exported signatures](https://github.com/MontFerret/ferret/tree/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/surface) using the [replay instructions](verification.md). The eight surfaces are the root, runtime, SDK, module, VM, engine, encoding and UAPI.

| Comparison | Same | Added | Removed | Changed |
|---|---:|---:|---:|---:|
| alpha.64 → P | 1,721 | 104 | 0 | 12 |
| alpha.64 → G | 1,730 | 29 | 3 | 0 |
| P → G | 1,718 | 28 | 106 | 13 |
| compat/runtime/core, any pair separately | 61 | 0 | 0 | 0 |

The units are checker entries, including multiple method sets. An unchanged signature can mention a changed alias. See [type details](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/surface/eight-P-to-G-typeinfo.tsv.gz) and [methodology](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/api.md). These counts do not establish equivalent source behavior or ABI compatibility. No inventory estimates the number of affected users.

## First-slice examples

The first three columns of results summarize [compiled partners](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/status.log), [ordinary author checks](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/official.log) and the linked tests. **Fail build** means source rejection. **Unrun** means no corresponding partner run in this evidence. K records what must compile and how disposal must work. It remains a proposal.

| Author or caller | alpha.64 | P | G | K source decision and required behavior |
|---|---|---|---|---|
| [Ordinary Bind1 and variadic Bind](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/testdata/partner/ordinary_test.go), fixed arities 0–4 | 42 | [Fail build](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/P-ordinary.log) | 42 | Keep released `Function`, `Function0–4`, `Bind` and `Bind0–4`. The same source must return 42 with zero managed opens. P scalar authors change the parameter back to Go context. |
| [P native and SDK producer](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/testdata/api/p_author_test.go) | Unrun, P types absent | [Compiles](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/P-p_author.log). VM, wrapped and direct acquisition all refuse, zero starts | [Fail build](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/G-p_author.log) | The P callback type no longer binds. Change `CallContext` to `context.Context` and migrate `Acquire` and `AcquireHost` as [below](#one-producer-migration). Require one authorized open, readable until disposal, one attempt. Missing or expired authority starts none. |
| [Migrated G producer](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/testdata/api/g_author_test.go) | Unrun, G helper absent | Unrun, incompatible helper | [One native open and one close](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/G-g_author.log). Both loans survive | Use this ordinary registration and explicit view/action pattern. Keep both loans usable after close with zero attempts. Require the fresh value to expire exactly once. |
| [Unchanged compat closer in an array](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/testdata/api/unchanged_test.go) | Compiles, one fresh open, still readable after disposal, zero attempts | Same | Same | Ordinary compat source stays valid. Leaving a new duty unregistered is a **producer bug**. Lend existing backing or migrate to explicit acquisition. Verify direct and nested fresh values, two aliases, opaque loan and discarded publication. One attempt per registered duty, zero per loan. |
| Returned plain closer at the root | Unrun here. Related B0 test passes | Legacy tracker can own it | [Direct test fails before migration](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/baseline/join/cases.tsv) | A silent behavior change for producers relying on automatic discovery. Require explicit registration at creation even when the root itself is closable. Pure loans must remain live. |
| [Released result author](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/testdata/api/released_test.go) | [Three releases](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/alpha-released.log) | [Three releases](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/P-released.log) | [Fail build on three uses](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/G-released.log) | Intentional versioned source break for the three entries below. Require the migrated success path to release all three once and a failed conversion to preserve accepted work. |
| [Migrated G transfer and conversion](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/G-g_author.log) | Unrun | Unrun | Two transfers and one conversion publication accepted. Fourth refused. Original conversion error survives, all four still readable. Attempts at result close 1/1/1/0, then one source release. | Migrate G-only calls to the checked transfer and conversion API using one canonical acquisition per duty. At limit three, read all four before disposal. Result retires the accepted three newest first. Only the producer releases the fourth. No second conversion. |
| [Direct and compat calls](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/compat/runtime/core/core.go#L266-L308) | Ordinary signature | Wrap issues rejecting context. Unwrap forwards callback | Plain parent refuses before opening. Through Wrap, Standalone opens once and releases once on end. | Both directions forward the supplied Go context and values. A plain parent starts none. Explicit standalone and VM owners each allow one open and retire it once. A lost or expired root cannot start. |
| [Native refusal](testdata/cleanup/boundaries_test.go) | Unrun | Zero starts. Run succeeds, Collect and Consume each expose the original refusal on separate runs, no content or loan release. | Unrun for this P callback | For a refused acquisition keep the same delivery phase, including through UAPI. Success must use the admitted path. Do not interpret P's always-unavailable context as an activated producer. |
| [Raw failed callee](cleanup.md#failed-execution) | Unrun | Last live read, one release, primary alone | Last live read, one release, both causes | Prefer primary first followed by cleanup. Split retains P's return and adds one diagnostic. Neither replays on VM close. |
| [Detached disposal](cleanup.md#observed-baselines) | Unrun | Compiles, ABC, both causes, typed payload and stack | Compiles, CBA, A matches, B lost, public type absent | Require CBA, both identities, typed payload and stack, three live backings to zero, nil reentry and repeat, one attempt each. |

### One producer migration

The [P author](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/testdata/api/p_author_test.go) and [G author](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/testdata/api/g_author_test.go) compiled separately in X2j. These abbreviated bodies illustrate the preferred change for a fresh backing that already implements `runtime.Value`. K's public names remain proposals.

```go
// Before, P. The bound function takes runtime.CallContext.
return sdk.Acquire(ctx, func() (*managed, error) {
    b := opened()
    return &managed{b, r.NewAcquisition(b.Close)}, nil
})
```

```go
// After, ordinary context.Context with the G factory shape.
return sdk.Acquire(ctx, func(context.Context) (*backing, func() error, error) {
    b := opened()
    return b, b.Close, nil
})
```

Keep `sdk.Bind0` and the ordinary registry. Port P's function declarations and typed variables together. For a P `AcquireHost` factory, expose the appropriate host view of a fresh Go closer and supply its single underlying release action to the same factory protocol. Keep existing loans as views without a grant. Reuse a managed source's canonical claim through checked transfer. Never register an alias's `Close` as another duty.

Guard partial work until the factory hands over a proven fresh action. G rolls back a supplied action even with an error. Unreturned partial work, including a panic before handoff, remains the producer's responsibility. Under the [typed alternative](contract.md#authority-and-commit), P's helper shapes could remain, but a producer would move to a distinct managed registration and binder. Go cannot overload `Acquire` to accept both factory shapes.

### Released result changes

| Old call | P behavior to account for | Proposed migration at the version boundary |
|---|---|---|
| `Result.AdoptValue(v)` | Checks a directly closable value. Returns nothing. | Keep the value as data. Offer its producer-authorized handle explicitly. A loan needs no offer. Missing proof of authority prevents automatic migration. |
| `Result.AdoptCloser(c)` | Adds a closer to an open result. Returns nothing even when closed. | Bind one existing fresh action once and use a checked transfer **before** conversion. On success the source relinquishes release. On refusal the source retains its right unless another claim won. Handle cancellation, invalid, busy, closed and full separately. |
| `vm.Materialized[T].Closers` | Additional closers enter only on successful return. [Failed conversion](testdata/cleanup/boundaries_test.go) leaves the extra with the producer. | Use an explicit conversion capability. Publish at acquisition or before exposure. For success-only work, keep it private through validation, then publish, with rollback on refusal. Earlier publication changes failure custody. Migrate keyed and positional literals. |

Retain `Root`, `Close`, the one-shot pure `Materialize` route and `Materialized[T].Value`. The checked converter and transfer need explicit errors. G's `MaterializeContext` and `TransferToResult` illustrate the two operations, without prescribing their signatures. A converter returning a new independent value beyond result close must first copy it or secure a separate external lease.

### Physical acceptance checks

| Case | Evidence and limits | K rejection condition |
|---|---|---|
| Direct and wrapped loans, nested and discarded fresh publications | [Unchanged partner](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/P-unchanged.log) preserves both loans but leaks the unregistered nested element. [G witnesses](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/migration/recheck.log) read two aliases, retain a discarded duty and keep a result live across pool shutdown. | A loan becomes unreadable while its lender lives or incurs any release. A registered publication dies during VM reuse or survives its result's one release attempt in the clearing fixture. |
| Missing, expired, canceled or full authority | [P's isolated controls](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/sdk/acquire_concurrency_test.go) cover cancellation and revocation. [G](contract.md#authority-and-commit) spends through saved A only within its live run. | Any pre-open refusal starts a factory or consumes capacity. A running factory losing permission returns a view, fails to roll back fresh output exactly once or refunds before rollback finishes. |
| One conversion on the original account | [X2j rows 29–31](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/requirements.md#requirement-index) cover busy close, worker settlement and failures. The compiled partner checks counts, without asserting release order. | Entry resets capacity, a failed conversion gets another try, or a refused exclusive offer leaves its source. Busy close must leave Root usable and require a later close. That close retires accepted duties once, then repeats return nil. |
| Caught traversal and failed execution | [Caught guard](cleanup.md#caught-traversal) loses recovery on G. [Failed callee](cleanup.md#failed-execution) loses the secondary error on P. | A cleanup fault overrides a successful catch, triggers a retry, goes unreported after recovery or appears on both the terminal return and the reporter. |

### Separating staging from guarantees

The P tests remain intact. The corresponding K tests must exercise the public route through real dispatch and disposition.

| P test | Staging assumption | Physical check to keep |
|---|---|---|
| [TestResultClosesMixedResourceIdentities](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/result_test.go#L31-L66) | Zero-value result, void insertion, legacy numeric deduplication and choice of first wrapper | A copied canonical claim settles once. Independent duties survive ID collisions and each settles once in either registration order. |
| [TestDetachedResultDrainsPastCleanupPanic](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/result_test.go#L71-L88) | Void adoption and insertion order | Keep both sentinels, typed payload and stack, continuation, harmless reentry and no replay. Require reverse acceptance order for managed work. |
| [TestProductionCallContextKeepsLegacyOwnership](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/call_context_test.go#L21-L138) | Reject-only production callback, standalone traversal and legacy discovery | Forward parent signals and values, isolate outer capacity, invoke once in normal and debug modes, refuse before open when unauthorized and keep accepted backing live until one result release. |
| [TestIsolatedAcquisitionSurvivesProtectedCall](https://github.com/MontFerret/ferret/blob/6c656a22056df37da4103596ba31510b4801c0f6/pkg/vm/call_context_test.go#L142-L190) | Isolated owner, mandatory stale invocation refusal and manual drain | Earlier publication survives recovery and retry. Check the chosen A/B expiry rule separately. The integrated result must own even a discarded duty. |

[The coverage inventory](verification.md#historical-inputs) found 75 P top-level test names absent from the historical eight-package runs, including these four. Absence supplies no pass or fail result. The P reruns establish today's controls only. Migrated equivalents, real producer handoff and installed diagnostics remain open.

## Additional migration surfaces

The [P → G delta](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/evidence/api/surface/eight-P-to-G.tsv.gz) includes 86 runtime, 17 SDK and three VM removals. The 13 changes are the twelve function and binder signatures and `sdk.Acquire`. K proposes preserving useful P capabilities even where G dropped them.

| Surface | Compatibility decision | Acceptance condition |
|---|---|---|
| Runtime identity, SDK wrappers and errors | Preserve canonical identity across copies, host presentation, rejection without an owner, typed cleanup panic and distinct admission errors. Migrate P-specific author types as above. Map G's private, published and destination operations to that one authority. No second grant registry. | Same-owner reoffer at capacity is free under K. G's [one-use transfer](https://github.com/MontFerret/ferret/blob/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g/testdata/stage-b/pkg/internal/lifetime/acquire.go#L132-L155) rejects claimed grants. Reject foreign, settled, malformed, canceled and stale offers. Verify copied handles and colliding IDs. A borrowed singleton stays open. |
| Cursor, stream, destination, managed query and SDK forwarding | Carry forward loan and fresh declarations, scoped opens, `BuildCollection`, `IsIteratorEOF`, query helpers and forwarding through ordinary Go contexts. Migrate obsolete assumptions about undeclared producers, scoped consumption and canceled pre-open work. | A wrapper cannot turn fresh work into an undeclared loan. Test direct and compiled paths, early stop, mixed EOF, six disputed canceled scan cases and guarded concurrent wait rollback. [Routes](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/routes.md) |
| Native, module, SDK and dynamic registration | Preserve names, overloads and arity resolution. Use one ordinary signature per arity. Producers request admission through the SDK as needed. Reject a duplicate logical overload at registration. Preserve non-acquiring decode and metadata reads. | Compile ordinary and migrated partners together. Exercise dynamic dispatch, cache reuse, wrappers and wrong arity. Reject before starting a factory, never retry registration as a different kind. |
| Codecs, hooks, output and debugger | Keep ordinary signatures, service lifetimes, hook order, partial content, error phase and replay. Migrate ownership discovery of stored, appended and yielded values to explicit production. Guard retained execution across stops. | Match [custom and built-in tests](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/routes.md#output-and-codecs) with registered additions and unmodified loans. Check JSON, MessagePack, missing codec, cancellation and #1187. Verify disposition order separately from traversal order. Test live acquisition across a stop, termination and permit readmission. |
| Bytecode and FQL | No FQL syntax or manual-close requirement. Version unsupported artifact shapes before rejection. New finite refusals and loan defaults can change results. | Check None, Basic, Full, direct and serialized programs, including nonlocal exits. Preserve or explicitly reject old CLOSE and ITER forms before execution. [Artifact evidence](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/routes.md#vm-exits-and-artifacts) |
| External providers | [Sitemap and HTML](https://github.com/MontFerret/ferret/blob/28dbd3b5fea2dd219b370510dbc59f4e306ca564/docs/maintainers/architecture/own-x2j/providers.md) pin alpha.64. This is source evidence only. Keep HTTP bodies local, identify walker custody, group subscriptions under the actual parent and count independent leases separately. | Compile pinned modules against the migration candidate. Verify partial traversal, shared-client shutdown, invalidation, late replies and actual remote release before claiming support. |

## Release choice and reversal

1. **Today** keep published alpha and P unchanged. P's current signature break already blocks the ordinary released partner. A new additive entry on P alone would leave it broken. G alone breaks the released result caller and P authors.
2. **Before any cutover** publish a migration guide and checked replacements in a separately reviewed pre-release. Warn about hidden changes as well as compile failures. Inventory affected producers, consumers, adapters and artifacts. Give consumers a complete preview release to migrate. No removal in an alpha patch. Release owners must approve the actual boundary and window.
3. **At an approved Beta boundary** restore ordinary alpha signatures, forward authority through ordinary registration and retire void adoption and automatic discovery together with producer migration. Port P call sites and generated adapters in lockstep. Require negative builds for retired APIs and passing migrated equivalents. Never let a legacy tracker and an explicit owner both retire a duty.
4. **If qualification fails** hold release. Keep the prior runtime and its matching modules and artifacts available. Drain existing accounts under the creating runtime, then revert the deployment as a unit. Do not reinterpret live handles, replay side effects or load new artifacts into an old runtime.

The additive alternative would keep legacy callers on an isolated legacy path and give managed callers a distinct result type and entry point. That reduces the immediate result-source break but splits embedding and codec paths and needs explicit rules for mixed modules. Prefer it only if maintainers require continuing support for void adoption. A silent adapter cannot repair lost source authority or communicate refusal.
