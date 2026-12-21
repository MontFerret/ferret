# Reconciliation with X2

The [nine decisions](https://github.com/MontFerret/ferret/blob/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2/decisions.md) and [44 requirements](https://github.com/MontFerret/ferret/blob/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2/requirements.md) are proposals. The [register](register.md) owns recommendations. Named tests below refer to [fresh G focused events](evidence/baseline/focus.jsonl.gz), [broad outcomes](evidence/migration/join/cases.tsv) or the linked X2j probes. The [X2f custody rules](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/architecture.md) and [X2g transitions](https://github.com/MontFerret/ferret/blob/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g/architecture.md) describe generated mechanisms. No passing example proves a general guarantee.

| Decision | Reconciliation |
|---|---|
| X2.1 product | Automatic FQL retirement remains the target. Loans, nested raw access and discarded registered publications coexist in selected paths. The group leak blocks a general claim. |
| X2.2 registration | An operation context can carry cooperation through alpha-shaped functions. P uses a different callback signature on main. Preserve ordinary use and choose a migration boundary explicitly. G grants same-run reach beyond one callback. |
| X2.3 admission | The numeric policy is per account, pre-open and recoverable. G's stale rejection and pending settlement have controls. No safe aggregate default follows. |
| X2.4 rights | Source grants, separate leases and refusal protect the tested transfers. Early release is deliberately restricted. Arbitrary alias export, dependency inversions and remote lifetimes remain outside. |
| X2.5 traversal | Keep consumption scopes and explicit producer obligations. Compiled wait dispatch and successful destination construction still need Ferret changes. A signature or later CLOSE alone is insufficient. |
| X2.6 results | One result can own all surviving publications and spend remaining capacity during a single conversion. Adoption removal, discovery order and busy Close need version and behavior decisions. |
| X2.7 faults and debug | Preserve the actual primary, service order and API-specific repeat behavior. Raw joined secondary errors and caught cleanup need a ruling. A paused debugger has no usable acquisition authority. |
| X2.8 reporting | Prompt operation-bound reporting is a proposal. Joined returns and fallback logging in G do not establish assigned versus unassigned delivery, reporter affinity, occurrence order or bounded diagnostics. |
| X2.9 engineering | The bounded cost and migration evidence rules out treating G as a drop-in implementation. Require an approved P-facing slice and matched integrated gates. |

## Requirement index

| ID | Evidence or remaining check |
|---|---|
| 01 | [VM aliases](routes.md#vm-exits-and-artifacts) read the same backing after handoff. Keep FQL data semantics independent of duties. |
| 02 | Preserve rejection of inference. The [unregistered nested closer](api.md#p-authors-and-ordinary-callers) and [loan](routes.md#streams-and-grouped-waits) show why guessing fails in both directions. |
| 03 | No universal reference count or finalizer needed for the tested registered actions. The provider's row reference count is local to its backing. |
| 04 | [Borrowed parameters](api.md) survived. Undeclared P iterator cleanup and the declared stream loan need separate migration. |
| 05 | TestTailCustody keeps a discarded publication through result handoff. TestJFrameFailure settles on failed execution. |
| 06 | TestX2eSettlementRight and [the partner](api.md) forward opaquely without adding a lending method. The lender must span every read. |
| 07 | TestCX04AdmissionAndClaims races copied offers. Only one succeeds. Duplicate independently minted grants for one action remain a producer error. |
| 08 | TestCX08Leases disposes both orders while a sibling still reads. The [separate row duty](routes.md#nested-producers-and-construction) demonstrates refusal too. |
| 09 | TestScopeEarlyRelease permits exact private release and checks stale copies. In G acquire.go:179–232, wrong owner or result publication is refused and related pending work or an active child can return busy. TestResultProtectedDuringConversion rejects issuer release. No general Forget. |
| **10** | **Unproven.** None, Basic and Full shared arguments, returned aliases and tail replacement [worked](routes.md#vm-exits-and-artifacts). Same-key overwrite and captured-cell combinations lack complete physical access checks. No specific optimizer defect established. |
| 11 | [Physical fixtures](migration.md) check bytes before and after, order and stale use. Structural failures and counters alone are insufficient. |
| 12 | [Ordinary binders and P author](api.md) prove incompatible callback types. Dynamic and mixed registration migration remains unresolved. |
| 13 | G supports alpha ordinary signatures without a per-call outcome type. Fixed raw cost still increased. |
| 14 | TestCX01CX02SameRunAndReuse spends an earlier callback context in a later callback of the **same** run. The old context then expires. This is wider than call authority. Decide the permitted operation extent and require producer workers to join. |
| 15 | [X2h wrapper](evidence/baseline/wrapper.log) preserves forwarding parent and separate structural parent. Managed child identity differs from its caller. TestCX03NestedCancellation preserves Go values and cause. WithoutCancel can mask Done while the admission ancestor still refuses. Exact custom AfterFunc and resume-parent behavior remain unproven. [Scan checks](migration.md#direct-go-calls) still dispute Done counts. |
| 16 | TestCX12Catalog [passes through an indirect getter](evidence/api/official.log). SDK DecodeValue metadata regresses on a bare caller. [Providers](providers.md) need a separate inventory. |
| 17 | TestDestinationRollback, TestCX07PublishBeforeMutation and TestTerminalBeforeCompletion cover selected destinations. MERGE and Shuffle lack the consumer transition. |
| 18 | [Default and invalid options](limits.md) plus protected FQL recovery show refusal at capacity without a factory start. |
| 19 | TestRootSealWins and TestRootAdmissionWins cover both orders. Charge under the root lock before calling out. Stop seals admission, active work rechecks before commit. TestCX10PendingSettlement waits for pending work, children and rollback before handoff or disposal. [Blocked release](evidence/limits/g.log) retains its slot. Self-wait and permanently blocked factories remain excluded. |
| **20** | **Unproven default.** [Two live results](limits.md#independent-results) can each fill their own account. Workload concurrency, physical headroom and acceptable refusals are missing. |
| 21 | Eight dependent readers consumed one duty. Independent checkouts and separate escaping leases need independent rights. Provider-internal fan-out is unpriced. |
| **22** | **Unproven remote bound.** [Page trace](providers.md#page-events) cannot settle independent use after navigation, late replies or browser-side release. |
| 23 | G TestVMGuardClock distinguishes borrowing self-iteration and lazy private opens. P OpenCursor distinguishes declared provenance. They have different producer protocols. |
| 24 | [Undeclared ForEach](routes.md#nested-producers-and-construction) differs from direct OpenCursor on P. Legacy G fresh producers must register. P's stream loan declaration is bypassed. |
| 25 | [Nested recovery](routes.md#vm-exits-and-artifacts) drains the inner guard while the outer survives. G failure, cancellation and panic controls cover selected shapes. |
| 26 | [Row lifetime](routes.md#nested-producers-and-construction) needs a copy or lease. J preserves scan EOF faults. Exhaustion across timed streams and every provider remains unqualified. |
| 27 | [Actual grouped dispatch](routes.md#streams-and-grouped-waits) leaks on cancellation. Forward rollback is visible. Preserve concurrent setup when adding admission. |
| **28** | **Unproven targets.** Lexical pairs work for sampled output. [Three loadable CLOSE programs](routes.md#vm-exits-and-artifacts) behave differently. Unpaired ITER is rejected at execution, exact artifact never loaded. Need verified exit depths or metadata covering all supported entries. |
| 29 | [Two overlapping raw results](limits.md#independent-results) survive VM close. [Pool witness](migration.md#replacing-53-tracker-dependent-leaf-checks) rejects reuse of old authority. |
| 30 | TestCX09Conversion and TestResultConversionBarrier cover conversion, errors, panic, cancellation and active workers. vm/result.go serializes entry. Both materializers consume one attempt, Close returns busy while active, MaterializeContext can collapse failed entry to invalid conversion. Reentrant error policy needs approval. |
| 31 | [Three compiled removals](api.md#released-result-callers) require versioned approval. Accepted duties remain with the raw result after conversion failure. A refused source keeps custody. |
| 32 | [Codec prefixes](routes.md#output-and-codecs) and [session hooks](migration.md#session-output) preserve selected identities and caller loans. Full UAPI callback and delivery races remain open. |
| 33 | [Debugger refusal](routes.md#retained-debugger) allowed observation but no live acquisition across a stop. |
| 34 | Service-error replay, invalid handles and a second permit passed. Debug VM disposal order is traced only. Poisoned teardown and retained-service backing need integration tests. |
| 35 | TestRollbackAndFaultOrder observes rollback, local panic protection, then 4, 3, 2 despite a release panic. Physical failure and full panic-stack reporting are separate questions. |
| 36 | [Frame error](migration.md#replacing-53-tracker-dependent-leaf-checks) contradicts the old secondary assertion. TestCatchPreservesCleanup retains injected and cleanup causes across a catch. Result.Close consumes a failure once, while debug close replays a cached service error. Approve per-API routing and retry rules. |
| 37 | Prompt reporting versus exact deferred occurrences remains undecided. No bounded delivery proof for duplicated successful-work faults. Returning a private failure can change successful FQL recovery. |
| 38 | G cleanup fallback logging during panic does not prove reporter binding. Late lookup, reporter panic and A/B attribution need explicit decisions and controls. |
| 39 | TestLiveChurn reaches one million releases at limits 1 and 8. TestSiblingUnlink checks non-stack order. No integrated retained-heap guarantee. |
| 40 | Preserve rejection of scope revival. TestEmptyRunAuthorityExpires and the pool control cover fresh root identities. |
| 41 | TestCX11Retention distinguishes a deliberately retained parent from execution, scope and grant captures. [Debugger](routes.md#retained-debugger) restored the session permit. All service roots after shutdown remain unproven. |
| 42 | [Matched cost](cost.md) shows a fixed raw increment and recurring allocations even without acquisition. The proposed ordinary-path guarantee is unmet. No exception approved. |
| **43** | **Unproven integration.** The historical G/P differential, broad failures and [provider gaps](providers.md) cannot price a reconstructed build with equivalent obligations. |
| 44 | No mandatory FQL close or permanent inference fallback. Hold cutover until existing source and provider obligations have a documented migration. |

## Exact native bypasses

G's runtime/iterator.go:26 and vm/guard.go:65 bypass automatic traversal boundaries for exactly `*runtime.Array`, `*runtime.Object` and `*runtime.Range`. stdlib/collections/reverse.go:49 bypasses the construction boundary only for `*runtime.Array`. Method promotion, wrappers, VM datasets, fast objects, sorters and collectors confer no such exemption. COUNT on a measurable input takes the length route. ForEachIter borrows an existing iterator. Neither is an additional exact-type exemption. The SDK decode loops, numeric and list/map conversions and codec iterator setup include other scope sites. NG is only a diagnostic for the selected automatic paths.
