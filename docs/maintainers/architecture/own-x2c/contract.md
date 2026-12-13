# Proposed authority contract

[Decision](README.md) · [Witnesses](qualification.md) · [Measurements](performance.md)

## Author surface

These are executable research helpers in `example.org/ownx2c`. A future SDK would forward to a runtime-owned protocol. No Ferret export changes. A factory returns the view and an explicit release action, allowing different Go types and an opaque view. A module can adapt a known fresh closer directly.

```go
func (p *provider) Get(ctx context.Context, k runtime.Value) (runtime.Value, error) {
    if k == runtime.ZeroInt {
        return p.loan, nil
    }
    return lab.Acquire(ctx, p.open)
}
```

The [provider fixture](lab/provider_test.go) implements this method. [Ordinary binders](lab/dispatch_test.go) use the original forms. No universal context type, outcome, parallel capability, performance tier or registration flag. Ordinary values, copies, captures and aliases remain Go data. Nothing inspects a returned graph, resource ID, wrapper equality or method set to decide who owns it. The nil check validates an explicitly offered fresh view.

| Operation | Protocol |
| --- | --- |
| [Acquire](lab/acquire.go) | Reserve, run the factory, publish the proven fresh duty before returning. A new independent checkout always has its own release. Private Go scratch with provider-owned bounds can use ordinary defer. |
| [WithScope](lab/lifetime.go), Private, Publish | The consumer encloses the complete operation. A producer registers private work there. Move a grant into the account before a callback, channel, visible mutation or returned alias can expose it. Scope exit drains the rest. Private without such a scope refuses before opening. |
| [Build and Stage](lab/build.go) | One specialization for an opaque destination factory. Register one private backing for publication on successful population. Scratch stays private. On error, cancellation or panic, unwind unpublished backing. A second independent destination needs a nested boundary. This provides no general multi-object transaction. |
| NewGrant, Transfer, Settle | An exclusive producer can offer a canonical duty already open. Refusal leaves it with the producer. A same-owner reoffer costs nothing at capacity. Reject foreign, stale, zero and private offers. Copies share the claim. Early settlement requires exclusive terminal use and no pending managed action. A second settlement reports spent and never retries. |
| Run, [Result.Convert and Close](lab/result.go) | Explicit standalone runner or embedding boundary. Seal every run. On failure drain publications. On success move the book and limit to a serialized result, including when the root is scalar. One conversion gets a new boundary over that book and its own caller context. Reject reentrant close during conversion. Disposal invalidates first, drains once and repeats inertly. |

A result must be used through its original pointer. The experiment pairs it with a real raw VM result externally. It does not replace the VM layout. The released [Materializer](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/vm/result.go) receives only a value. The adapter captures the conversion context in its closure and passes it to the codec. Old execution references stay dead. Success-only `Closers` cannot cover an open followed by failure or panic.

## Admission and expiry

One private Go key yields a revocable link. Create a fresh link per execution, explicit operation and conversion. Allocate the ledger lazily. Ordinary dispatch only forwards the supplied context. No global execution, goroutine association, stack inspection, unsafe access or recycled token.

1. Resolve authority and capture cancellation channels outside the mutex. Under the account lock check sealing through all enclosing boundaries, then observable cancellation. Charge one slot before entry. Recheck at factory start and commitment. The start check is the admission point. A racing cancellation can still leave admitted Go work running.
2. A factory cleans partial state on panic. On error it either cleans locally or supplies an explicit rollback. Invalid or canceled success rolls back a supplied fresh action. Never close an unknown return. A failed factory remains the primary error. A winning publication survives a later error, panic or caught retry.
3. Count reservations, live private and published obligations, and settling actions exactly once. Moving a grant preserves the charge. Remove it before invoking release outside the lock. Restore capacity only after return or recovered panic. Drain in reverse acceptance within a list, with private work ending before the enclosing drain. Published parents must precede dependent children. Inversions need provider composition or a lease.
4. Seal before waiting. Refuse late starts and commits. Wait for admitted factories, rollback, child scopes and early settlements before parent disposal or result handoff. Clear each context link at sealing. An in-flight reader holds its own stable reference. Remove spent callback and list links. Never reopen a public capability.

**The parent race matters.** In [the negative control](lab/dependency_test.go), a child is blocked after reservation. Bypassing the pending-work barrier drains its parent, leaving the child charged. Rollback observes an invalid parent. With the barrier, both charges survive until rollback returns. The same ordering protects failure, private exit and result handoff. A provider must still join dependent users and prevent new use after early release. A count cannot identify a live dependency. For work continuing independently, secure a provider-owned checkout or a detached copy before departure. Never wait synchronously for one's own enclosing drain. A non-returning factory can prevent completion indefinitely.

## Context and trust boundaries

[Go context semantics](https://pkg.go.dev/context) remain observable. `WithValue` preserves user keys. `WithCancel`, `WithDeadline`, `WithTimeout` and `WithCancelCause` can constrain work. `AfterFunc` follows cancellation, including the original cause. Sealing changes admission separately. A new scope changes Go context identity, an observable difference for [these alpha collection fixtures](https://github.com/MontFerret/ferret/blob/e48730424a7c1466c81b4fb34c826180b9c65be3/pkg/stdlib/collections/scan_fixture_test.go). Forward one chosen context within the operation. Revisit identity-sensitive callers before changing a boundary.

`WithoutCancel` deliberately hides cancellation, deadline and cause on the derived context. Admission also checks the original execution and each managed scope's parent. Stripping an unrelated intermediate cancellation before passing a value to Ferret makes that intermediate unobservable. The [test](lab/authority_test.go) exercises both cases. Stripping cancellation can also stop a blocking factory from observing it. A producer must propagate a suitable cancelable context for I/O.

A third-party derivation that forwards values works. Replacing the context with `Background` or hiding the key yields `ErrMissing`. Expired and canceled authority remain distinct. Only deliberate standalone entry starts a separate account. A reentrant independent run shadows the outer key. Passing another valid execution's context deliberately selects that execution. The helper cannot recover the caller's original intent.

- **FQL** can exhaust a configured budget via participating producers. Refusal precedes factory entry. A caught failure can retain published duties and change subsequent answers. Limits are per execution, with separate headroom required for overlapping results and private provider work.
- **Cooperating modules** warrant freshness, preserve provenance, publish before escape, join workers and provide valid rows, dependencies and loans. Retaining a run context grants usable capacity during later callbacks in A and B. It does not retain an ended child scope.
- **Buggy modules** can omit registration, mint two grants for one duty, close behind the ledger or start unjoined work. Sealing prevents further managed commitment and waits for already admitted work. It cannot repair arbitrary side effects or identify which earlier callback reused a still-active reference.
- **Arbitrary Go extensions** can perform I/O outside Ferret. This is no sandbox.

Return work errors before cleanup failures. Preserve published releases for disposal and route otherwise lost private faults during panic to the original reporter, falling back to logging. Late rollback errors return to the worker. No next-execution mailbox. The prototype covers representative errors, panic isolation and routing. Full panic payloads and stacks, debugger resume contexts, disabled admission during inspection, hooks and delivery replay remain X2 qualification obligations.
