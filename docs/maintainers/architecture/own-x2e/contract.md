# What moves through the return value

**Research proposal.** Names, limits, error policy and cooperation rules are experimental. The existing `context.Context` signatures, iterable, iterator, factory and binder method sets stay intact. The SDK additions exist only in the generated export.

* **Acquisition authority** identifies the live execution or conversion account. The ledger reserves capacity before the factory runs. Every private operation charges that account. A missing, expired, canceled or full account refuses the open. Standalone Go use requires an explicit owner.
* **A private lifetime** is one child in that account's operation tree. Creating one registers the parent edge before any reservation. An eager cursor, a potentially lazy cursor and an external construction each declare one. A borrowed value and an ordinary in-memory result declare nothing.
* **The settlement right** authorizes one recipient to end that child. It travels via a new offer embedded in a return-specific view. It is independent of the canonical physical grants owned by that child. Copies of an offer compete for one acceptance. Copies of a physical grant cannot mint another duty.

## Transitions

| Event | Authority and custody |
| --- | --- |
| Initialize | `sdk.Declare` creates the child, holds one active use and installs a deferred rollback before calling the initializer. The factory locally protects anything it has yet to supply. A returned partial action rolls back while charged. |
| Return | Check the returned view carries this exact issued offer and validate admission again. On error or panic end the child. Success leaves the producer's pending offer registered under the parent until receipt or fallback. |
| Accept | Recognize the optional method on the returned view. Require the exact managed parent and purpose, a live lineage and the current ticket. Consume the offer under the root lock and hold an active use. An ordinary return skips that work. |
| Lend | Return a view exposing `Next` without the offer. `ForEachIter` always borrows its input. A loan neither accepts nor settles the lender's duty. Serialize cursor reads. |
| Delegate | Immediately call `sdk.Forward` on the fresh inner return. The helper accepts, installs rollback around wrapper code, and reoffers the same child through a new ticket. A saved old ticket stays invalid. |
| Lazy read | Save private authority during initialization. On the first physical open, `sdk.ReadContext(op, request)` takes values, deadline, cancellation and cause from the actual read. Both managed chains participate in admission and commit. An already masked unmanaged ancestor cannot be reconstructed. |
| Publish | One designated staged grant transfers on success. Explicit publication before external visibility is also permitted. Cancellation blocks new publication and preserves already published duties. Neither path promotes scratch. |
| Refuse | Foreign or duplicate receipt cannot steal the offer. A rejected physical transfer leaves its original owner responsible. A winning transfer is final. A canceled owner can still discharge cleanup. |
| Exit | VM guards exist only for accepted offers. `CLOSE` and structured unwind consume them. Shared scans and construction defer settlement over the consumer body. End on success, error, early stop, cancellation or panic. |
| Terminal | Seal admission first. Join admitted work including failed commit rollback, early release and active consumers. Recursively drain outstanding children before parent actions. Unclaimed hidden offers are drained here, too late for exact operation expiry. Transfer publications and the original policy to the raw result on success. |

The [implementation](experiments/testdata/candidate/pkg/internal/lifetime) serializes ledger transitions under the root mutex and invokes releases outside it. One failed or panicking release consumes its claim, remaining claims continue in reverse order, and returned cleanup errors join the primary error. During an existing panic, private cleanup logs a fault and preserves the panic. Fallback faults travel with the detached result account. Retained contexts alone do not hold the barrier. No child is identified by its first reservation, a time window, closability, or payload identity.

Early release is conservative. An untransferred producer can settle its own refused grant. A live published grant needs the issuing root and exclusive knowledge, with no pending dependencies. Active or offered private work makes early release busy. Promoted duties no longer carry that privilege. The caller serializes raw result use and joins delegated workers. A callback must never wait for its own owner to terminate. The inherited custom-context limitation remains. A signaled user-defined `Err` can run under the ledger lock and must not reenter it.

## Proposed contract amendment for aliases

A return carrier is a transferable offer. **A producer lending that view must hide its offer. A wrapper accepting fresh work must preserve or explicitly forward the offer, with rollback covering every intervening fallible step.** An unchanged direct pass-through with no intermediate work can return the offer as-is.

The [unchanged cases](experiments/evidence/unchanged-final.txt) disprove transparent composition. The first nested consumer can take a pending right. A borrower during an active traversal presents a spent right. An opaque view erases the only signal. The [paired witness](experiments/evidence/hidden.txt) presents the same method set and same physical state at exit in both executions. Closing there violates the loan. Waiting violates the fresh deadline. A ledger can recover the leaked duty at root disposal but cannot restore that deadline.

```go
// Before. Either return can silently express the wrong intent.
return it, nil                  // a loan of a fresh offer can be claimed
return opaque{Iterator: it}, nil // a fresh offer disappears

// After. A borrower gets the same physical cursor, with only Next visible.
return sdk.Lend(it), nil

// After a fresh inner return, accept before doing fallible wrapper work.
return sdk.Forward(ctx, sdk.Private, it,
    func(op context.Context, offer sdk.Offer) (runtime.Iterator, error) {
        if err := initializeWrapper(op); err != nil {
            return nil, err
        }
        return struct {
            runtime.Iterator
            sdk.Offer
        }{it, offer}, nil
    })
```

Changing an alias's static interface type alone does not hide methods on its dynamic type. Embedding the concrete owning view can accidentally promote its declaration. The generic loan view drops all optional capabilities. The [external example](experiments/testdata/author_test.go) preserves a custom `Describe` explicitly on the forwarding view, and demonstrates its absence on the generic loan. `Fetch` belongs to an unknown provider interface. The returned cursor still implements the released `Next` signature. The [SDK helpers](experiments/testdata/candidate/pkg/sdk/returns.go) introduce no parallel family of iterable interfaces.

## Author effort

Counts below are source obligations for the shown implementations, not lines of Go. D counts operation declarations, M counts additional methods the author must write for settlement, and C counts explicit ownership choices at a return or acquisition site. An embedded offer supplies the method automatically. A repeated call site counts once. Existing `Iterate`, `New` and `Next` do not count as additional methods.

| Example | F-S3 D/M/C | X2e D/M/C | Additional X2e responsibility |
| --- | --- | --- | --- |
| Ordinary producer or plain host loan | 0/0/0 | 0/0/0 | None |
| Fresh cursor | 0/0/1 | 1/0/2 | Declare the operation, acquire privately and embed its offer in the return |
| Potentially lazy cursor | 0/0/1 | 1/0/2 | Declare even on no-open calls. Preserve the actual read context for admission |
| Borrowed wrapper around a declared cursor | 0/0/0 | 0/0/1 | Mask the offer, or use an explicitly borrowing consumer |
| Fallible forwarding wrapper | 0/0/0 | 0/0/1 | Accept and reoffer via Forward. One embedding or manual method per optional capability retained |
| Staged destination with scratch | 0/0/3 | 1/0/3 | Choose private scratch, designated backing and offer-bearing return. F-S3 needs two acquisitions and explicit scratch settlement before its bulk commit |

See the shared [resource workload](experiments/testdata/bench/private_test.go), [F-S3 adapter](experiments/testdata/bench/F-S3.go), [X2e adapter](experiments/testdata/bench/X2e.go) and [failure cases](experiments/testdata/candidate/pkg/x2e/qual/destination_test.go). A producer already exposing a partially written destination must publish before the first visible mutation or guarantee the borrow. An escaping row needs a separate lease, a stable copy or an adequate lender guarantee.

## Raw result obligations

Keep application loans borrowed. Replace `Result.AdoptValue` with registration at the actual source, and `Result.AdoptCloser` with one source-created grant and checked `vm.TransferToResult`. Refusal permits retry or producer cleanup. Replace `Materialized[T].Closers` with individual checked admissions during `vm.MaterializeContext`. Both materializers share one attempt, including error and panic. The embedding owner closes the result on every exit. The [Astra migration examples](https://github.com/MontFerret/ferret/blob/19b37765288d1c1074fefa0de7c48fa5eb4af083/docs/maintainers/architecture/own-x2d/contract.md#raw-result-migration) apply here.

The tested stronger rules would also need explicit approval. Refuse early release while a dependent factory is admitted, reject a retained issuer's attempt against a live result, and reject canceled promotion. No approval or default policy follows from these checks.
