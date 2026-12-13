# Context and authority lifetime contract

This is the contract the recommended design (A with explicit scopes) offers.
It is written for cooperating Go modules. It is not a sandbox.

## Lifetimes

| Authority | Begins | Ends | What it admits |
| --- | --- | --- | --- |
| Execution | `vm.Run` entry, or the embedder's begin | Terminal seal: failure drain, or handoff to the raw result | Publications charged to the execution's account |
| Operation scope | `sdk.Scope` / `sdk.OpenScope` | Scope exit on return, error or panic. The terminal ends any scope left open | Private duties, released at scope exit unless published |
| Conversion | `Result` conversion entry, once per result | Conversion exit | Publications charged to the account the result inherited |
| Standalone | `sdk.Standalone` | The returned function | Publications owned by the caller |

An authority is a fresh record. It is never reused, renumbered or reopened.
Sealing is one atomic store. A sealed authority refuses every later
acquisition through every context derived from it, and an in-flight factory
that loses the race is rolled back by the acquiring goroutine.

## Trust classes

| Class | What it can do | What the runtime guarantees against it |
| --- | --- | --- |
| Trusted cooperating module | Acquire through the context it was given, scope private work, publish what it exposes. | Every guarantee below. |
| FQL program | Call functions and capabilities. It cannot obtain or forge a context, a grant or a scope. | It can exhaust the limit, which is a distinct recoverable error. It cannot affect another execution or result. |
| Buggy provider | Forget a scope, retain a context, leak a goroutine, pass an unrelated context, panic mid-way. | Forgotten scope: released at the terminal, late. Retained context or leaked goroutine: refused after the seal, late factory rolled back. Unrelated context: `ErrUnmanaged`, nothing opened. Panic after publication: the duty stays and is released once. |
| Malicious extension | Anything in-process Go can do: open resources without the helper, close what it was lent, block forever. | Nothing beyond the limits above. A retained context still cannot acquire against a later execution. |

## Required guarantees

The eight guarantees of the brief, with the mechanism and whether the runtime
enforces them or the contract asks for them. Tests are in
[`experiments/own`](experiments/own/own_test.go) and
[`experiments/tier1`](experiments/tier1/counterexamples_test.go).

| # | Guarantee | Status | Mechanism and evidence |
| --- | --- | --- | --- |
| 1 | An expired execution context cannot acquire against a later execution. | Enforced | Each run has its own authority record and the account pointer is detached at the seal. `TestCX02RetainedContextAfterCompletionAndVMReuse`, `TestSealedAuthorityRefusesEveryRetainedContext`. |
| 2 | VM reuse cannot revive old authority. | Enforced | No reuse, generation counter or current-execution slot exists to revive. `TestCX02…`, `TestRawResultsAndConversion` (patched VM). |
| 3 | Cancellation and terminal sealing prevent new acquisitions. | Enforced for admission. Cooperative for a factory already running. | Admission checks the seal and the execution's own context before the caller's derived one, and again under the account lock at commit. `TestCX03DerivationCannotBypassCancellation`, `TestConcurrentAcquireAndSeal`. |
| 4 | Result conversion uses its own admission boundary. | Enforced | One conversion authority per result, bound to the inherited account. The old execution context stays refused. `TestCX09ConversionAcquiresAfterVMReuse`. |
| 5 | Independent raw results cannot spend each other's capacity. | Enforced | The account moves with its result. `TestCX08IndependentRawResults`. |
| 6 | Late work cannot contaminate another execution's diagnostics or custody. | Custody enforced. Diagnostics partly. | A late commit is refused and rolled back against its own account, and the slot is returned there. Its error goes to the late caller only. Operation-bound reporting (X2.8) was not prototyped. `TestLateFactoryKeepsItsSlotThroughHandoff`, `TestCX10DependentFactoryAndProviderLease`. |
| 7 | Published obligations cannot disappear when a callback errors. | Enforced | Publication is recorded at commit, before the value is returned. `TestCX07PublicationSurvivesSetterFailure`, `TestCodecAcquiresBeforeFailureOrPanic`. |
| 8 | Private work ends at the appropriate structured lifetime. | Enforced once scoped. Opening the scope is contractual. | `Scope` ends on every exit and the terminal ends scopes left open. Work acquired outside a scope is published, so it is released at the terminal: safe, late. `TestScopeEndsOnErrorAndPanic`, `TestHandoffEndsPrivateWorkLeftOpen`, `TestFORTraversal` (patched VM). |

## What becomes contractual

Execution-scoped authority admits one thing that strict per-callback
revocation refuses: a context saved by callback A acquires during callback B of
the **same** execution. The duty is charged to that execution's account, counts
against its limit and is drained at its terminal
(`TestCX01RetainedContextDuringNextCallback`). What the runtime no longer does
is attribute it to callback B. The contract therefore states:

- A module uses the context of the operation it is serving. Using a saved
  context for another operation of the same execution is a provider bug that
  the runtime bounds but does not detect.
- Work that must not outlive an operation is acquired inside a scope. A context
  saved from inside a scope is refused once the scope ends.
- Background work is joined or observes cancellation before its operation
  returns. Work that does neither is bounded by the execution, not by the
  callback.

## Go context semantics

| Case | Behaviour | Evidence |
| --- | --- | --- |
| `WithValue` | The authority is found through the chain. Lookup cost grows with depth (3.53 ns at depth 1, 19.1 ns at depth 16). | `TestAuthoritySurvivesFurtherContextWrapping` |
| `WithCancel`, `WithDeadline`, `WithTimeout`, `WithCancelCause` | A derived context can only restrict. Its error and cause are returned as admission errors. | `TestCX03…`, `TestGoContextSemanticsArePreserved` |
| `WithoutCancel` | Values survive, so the authority is found, and admission still checks the execution's own context and seal. No bypass. | `TestDerivedContextsCannotBypassExecutionCancellation` |
| Parent values, deadline, `Done`, `Err`, `Cause`, `AfterFunc` | Preserved. `Done` is the parent's channel. | `TestGoContextSemanticsArePreserved` |
| Nested or reentrant execution | The innermost authority wins. Custody and limits are independent. | `TestNestedExecutionHasIndependentCustody` |
| Third-party derivation | Any derivation that preserves `Value` preserves authority. | `TestCX12ExternalCustomInterface` |
| Replaced or unmanaged context | `ErrUnmanaged` before the factory. No standalone fallback. | `TestUnmanagedContextIsRefusedWithoutOpening` |
| Direct Go invocation | As unmanaged, unless the caller creates `sdk.Standalone`. | `TestStandaloneIsExplicitAndCallerOwned` |
| Context identity | A derived context is not `==` to its parent. See [architecture](architecture.md#what-consumers-must-do). | [regression log](experiments/evidence/regress.txt) |

## Dependencies and asynchronous work

A resource may depend on another (a transaction on its connection). The owner
releases in reverse acceptance order, which is correct for sequential
dependencies. No dependency graph is recorded. Three policies were run against
a child factory blocked while its parent is being disposed
(`TestBlockedFactoryAtTerminal`, `TestCX10…`):

| Policy | Compliant worker | Contract-violating worker (not joined, ignores cancellation) |
| --- | --- | --- |
| Seal, then wait for in-flight factories (default) | The drain waits. The child is rolled back while its parent is still open. | The same, but a factory that never returns blocks the terminal. |
| Seal and drain without waiting | Same as above if the worker was joined. | The parent closes first. The late child is refused with `ErrExpired` and rolled back by its own goroutine against a closed parent. The slot is returned to the right account. |
| Provider-owned lease | The provider counts dependents and closes the backend when the last one leaves. | The backend stays open until the late rollback has run. Works with either policy above. |

Early release (`Grant.Release`) is idempotent and safe during a drain. A
handoff with a factory in flight keeps the reserved slot on the account that
moves to the result (`TestLateFactoryKeepsItsSlotThroughHandoff`).

`Stream.Read` returns a channel and no error, and its goroutine runs after
`Read` returned. Under execution-scoped authority it can acquire payloads and
report refusal in the message
(`TestCapabilityMatrix/Stream_payload_acquired_after_Read_returned`). Under
strict per-callback revocation that acquisition is impossible without changing
the interface.

## Retention

| Retained after expiry | Keeps alive | Measured |
| --- | --- | --- |
| Execution context | Its 48 bytes and its Go parent chain, as any derived context does. Not the account, a resource or the result. | 48 B each, [retention](experiments/evidence/retention.txt), `TestCX11ExpiredAuthorityRetention` |
| Scope context or B1 scope handle | 112 bytes and the parent chain. | 112 B each |
| Settled `Grant` | Its 64-byte record. Not the parent. | 64 B each |
| B2 capture handle | Its 64-byte set. Not the parent. | 64 B each |
