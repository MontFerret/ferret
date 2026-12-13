# Counterexamples

The twelve scenarios the brief requires, each as an executable test. Tier 1
runs real FQL on the unmodified baseline VM
([`experiments/tier1`](experiments/tier1/counterexamples_test.go)). Owner-level
races and policies are in [`experiments/own`](experiments/own/own_test.go).
Patched-VM scenarios are in [`experiments/tier2`](experiments/tier2/tier2_test.go).
All run under the race detector ([test log](experiments/evidence/tests.txt)).

Status is **enforced** by the runtime, **contractual**, or **amended** relative
to OWN.X2. Candidate C is the strict per-call control
(`TestInvocationControlsRevokeAtReturn`).

| # | Scenario | A with scopes: observed | Status | C (per call) |
| --- | --- | --- | --- | --- |
| 1 | A context saved by callback A is used during callback B. | Admitted. Charged to the same execution, counted against its limit, refused before opening at capacity, drained at the terminal. A context saved from inside a scope is refused after the scope ends. `TestCX01…` | **Amended** (X2 row 14). Attribution to B is contractual. | Refused |
| 2 | A retained context is used after completion, while the VM runs a later execution. | `ErrExpired`. The later execution's account is untouched. Nothing opened. `TestCX02…` | Enforced | Refused |
| 3 | Derivation and cancellation bypass. | After cancellation, refusal through `WithoutCancel` and a fresh deadline, with the cause preserved and no factory started. A replaced context gives `ErrUnmanaged`. `TestCX03…`, `TestDerivedContextsCannotBypassExecutionCancellation` | Enforced | Same |
| 4 | Nested indirect acquisition at exhausted capacity. | `ErrResourceLimit` before factory entry through native, getter, helper and custom interface. Recoverable with `ON ERROR`. `TestCX04…` | Enforced | Same |
| 5 | A borrowed application resource returned by a custom capability. | No registration, no close, usable after result disposal. `TestCX05…` | Enforced | Same |
| 6 | Fresh and borrowed cursors on normal and exceptional exits. | Fresh: closed exactly once at traversal exit on exhaustion, early exit, read failure, caught failure, panic and cancellation. Borrowed and self-iterators: never closed by the traversal. `TestCX06…` (scoped consumer), `TestFORTraversal` (VM `FOR`) | Enforced where the consumer brackets. Otherwise released at the terminal. | Same |
| 7 | A published acquisition followed by a setter error or panic. | The duty stays published and is released once at the terminal or at result close. `TestCX07…` | Enforced | Same |
| 8 | Independent raw results disposed in either order. | Each drains its own account. The survivor stays usable. `TestCX08…` | Enforced | Same |
| 9 | Conversion acquiring after VM reuse. | Admitted against the result's inherited account and limit through its own conversion context. The old execution context is refused. `TestCX09…`, `TestRawResultsAndConversion` | Enforced | Same |
| 10 | A blocked dependent factory racing terminal disposal. | Three policies, see [contract](contract.md#dependencies-and-asynchronous-work). The late worker never publishes and its slot returns to the right account. `TestBlockedFactoryAtTerminal`, `TestCX10…` | Custody enforced. Ordering needs the join policy or a provider lease. | Same |
| 11 | Expired authority retaining large parent data. | A retained context keeps its Go parent (8 MiB probe). It does not keep the account, a resource or the result. A settled grant keeps 64 bytes. `TestCX11…`, [retention](experiments/evidence/retention.txt) | **Clarified** (X2 row 41). Go semantics. | A per-call view retains its parent too. An arena view retains its chunk. |
| 12 | An external custom interface acquiring resources. | Works with no VM type switch and no managed counterpart. `TestCX12…` | Enforced | Only if the module forwards the per-call context |

## Contrast with earlier probes

These are cited, not rebuilt.

| Earlier probe | What it showed | Here |
| --- | --- | --- |
| R3a [`TestR3RetainedDuringNextCallback`](https://github.com/MontFerret/ferret/tree/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3a) | A run service saved by one callback spends during the next. | Still true by design (row 1). The spend is bounded by the execution's account and limit. |
| R3c [`TestR3cStandaloneControl`](https://github.com/MontFerret/ferret/tree/dbd33875a8588b5f17cf185a7295cb94066c4168/docs/maintainers/architecture/own-r3c) | A plain open at capacity started standalone. | Not reproducible: there is no standalone fallback (row 3, row 4). |
| A.1 [`TestXA1LateFactory`](https://github.com/MontFerret/ferret/tree/a85c9530e2868ebe4bdf988d6c270102ad9e3a83/docs/maintainers/architecture/own-x1-a1) | A late factory after revocation. | Refused at commit and rolled back (row 10). |
| Fable X1 [S20, D13](https://github.com/MontFerret/ferret/tree/a2a0860cea0aec1d92f0e7b704aba87663e0bdd6/docs/maintainers/architecture/own-x1) | Late registration accepted until settle. A reused scope lets a stale goroutine register with the next run. | Admission precedes the open, and no authority record is reused (row 2). |

## Defects the tests found in the prototype

Recorded because they show where a reconstruction needs race coverage.

| Defect | Found by | Fix |
| --- | --- | --- |
| A scope's set was bound to an account before the locked expiry recheck, so an orphan account on a sealed execution could claim it. | `TestConcurrentAcquireAndSeal` under `-race` | Bind with compare-and-swap under the account lock after the recheck. |
| Dropping an orphan account could steal the real one between the seal and the handoff, leaving a published duty with no owner. | The same test | Only a never-used account is dropped. |
| An ended scope's context still reached the ledger. | `TestCX11ExpiredAuthorityRetention` | Clear the set's account pointer at scope end. |
| `errors.Join(err, nil)` changed the identity of VM diagnostics. | Baseline `pkg/vm` and `pkg/engine` suites on the patched tree | Join only a non-nil cleanup error. |
