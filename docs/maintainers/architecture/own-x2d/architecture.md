# Minimal context experiment

B4 composes the [automatic VM boundary](experiments/main.go), a [one-shot context](experiments/testdata/core/pkg/internal/lifetime/boundary.go), [release records](experiments/testdata/core/pkg/internal/lifetime/acquire.go), [exact consumers](experiments/scopes.go) and [result conversion](experiments/testdata/core/pkg/vm/owner.go). [Contract and migration](contract.md) describes usage.

## One owner at a time

1. Ordinary engine execution reaches the same VM boundary as direct `Run`. Allocate a fresh boundary around the supplied Go context and copy the configured limit. Ordinary calls, binding, operators, getters and arbitrary host methods continue receiving `context.Context`. Only consumers opening a scope and producers using the protocol need to find the private key. No owner is stored in a VM register or a global current-operation slot.
2. A boundary embeds its parent context, delegates ordinary methods and intercepts a private key. Storage for the shared account is lazy. A private boundary points up to the nearest managed parent. It contributes a pending operation to that parent and keeps only its local list head and settlement state. All duties charge the root account. There is no second budget.
3. At normal return stop admission, unwind outstanding guards, join admitted work, then detach the policy and account. Reset run storage and transfer them to the raw result. On execution failure drain instead. Recovered and propagated panics use the same owner cleanup boundary. Unrelated reuse has a fresh context even when the VM and its register storage are reused.
4. Direct embedding transfer and one-shot conversion each use a temporary fresh authority over the result's policy. The raw result is caller-serialized and dormant during that use. Conversion cannot borrow the newly running VM's budget. Even a run with zero acquisitions carries its limit. Seal and detach in a defer on every exit. Only the detached result owns the successful publications. Public engine encoding converts under this authority then follows existing result disposal. Returned bytes have independent storage.

## Admission, dependencies and ordering

| Phase | Check and transition |
| --- | --- |
| Reserve | Capture cancellation channels, lock leaf through root, reject closed or canceled ancestors and enforce capacity, count in-flight work, unlock. |
| Open | Execute arbitrary producer code outside the locks. Factory side effects stay private until commit. |
| Commit | Check expiry and cancellation again, attach one record to the private or published list. On refusal invoke rollback outside the locks before dropping pending work and the charge. |
| Existing grant | A fresh producer record starts unclaimed. Validate the target, charge, then atomically claim. A failed concurrent claim refunds the provisional charge. Refusal never executes a cleanup. |
| Publish | Check account, precise private guard and cancellation. Move the same record between lists without opening or charging again. |
| Release | Unlink, mark spent and clear the retained action before invoking it. Continue on returned errors or panics. Charged and pending until release completes. Consume each record once. |
| Terminate | Seal before waiting. A parent waits for its registered children. A child stays registered through all of its own cleanup. A wait channel exists only if termination finds work outstanding. |

The root lock protects the account and links, including private links. Nested lock order is always upward. A published grant's early release checks outstanding work conservatively, so an unrelated active child can make it busy. Forward progress requires cooperating callbacks, no cleanup cycle, and a single terminal caller. A blocked cleanup can delay a terminal indefinitely. No timeout permits the runtime to invalidate a still-needed parent.

Lists drain in reverse attachment order. Private lists drain at operation end. Publication moves a duty to the end of the survivor list. This handles a parent published before its dependents. It cannot express arbitrary lifetime dependencies. A dependency that outlives its producer needs an independent lease, stable copy or explicit lender guarantee. Callers join their workers and propagate asynchronous errors. Settlement waits for admitted protocol work, without discovering arbitrary goroutines.

The common cleanup primitive isolates each release panic and joins errors. A failure during active panic unwinding can also be logged. Caught guard cleanup faults can be deferred to result close. The experiment does not implement the full reporting, debug or multi-error replay policy of OWN.X2.

## What was removed

The [replay transforms](experiments/main.go) remove register, alias, cell, frame and deferred-closer accounting from stripped execution. Ordinary references remain Go values. The removed algorithms are still available in the input archive. Empty internal fields and support types remain so historical white-box tests compile. The integrated variant replaces the result's closer set and the session discovery walk. Engine materialization no longer registers objects by rescanning graphs. The [codec iterator](experiments/testdata/scopes/pkg/encoding/internal/codecutil/iterator.go), SDK decode, shared runtime traversal and external destination all settle their guard and never assert `io.Closer` for custody.

VM-created stream controls retain a specific explicit close route outside this path. Stream propagation, debugger entry and other unmigrated consumers are exclusions, with failures documented in [qualification](qualification.md). Old comments and expectations in generated disposable baseline files do not define the experimental contract. No grammar, bytecode format, production package or public documentation changes ship here.

## Size and boundaries

The internal protocol comprises 538 lines of formatted Go including comments and blanks. The runtime grant alias, SDK surface and VM entry points add 114 template lines, the replacement result and session output 107, the VM guard and codec iterator 137 before specialization. The replay generator also edits existing functions. These source measures exclude production migration work. The [compiled comparison](experiments/evidence/api.txt) counts public entries separately, including both method sets on aliases.

The protocol is internal to `pkg`. The SDK wraps it. VM signatures use a runtime alias, avoiding a VM dependency on the SDK. The experiment has its own Go module and keeps template packages under `testdata`. Exported copies are disposable and never needed for normal Ferret builds.
