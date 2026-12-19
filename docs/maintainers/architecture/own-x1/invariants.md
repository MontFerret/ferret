# Invariants

> Part of the independent assessment. Written from the baseline revision only,
> before the contemporary ownership implementation was examined.

This document states the lifetime rules a sound design must keep, how each can
be enforced, and where enforcement stops. It then walks through the twelve
situations the investigation was asked to cover.

The rules are stated for the model that [alternatives.md](alternatives.md)
arrives at, because a rule is only as good as its enforcement. Where a
different design would enforce a rule differently, that is discussed there.

"Demonstrated" means a scenario in the cleanup matrix exercises the rule on a
working prototype (`P2` in [experiments.md](experiments.md)). "Reasoned" means
it follows from the construction and was not separately tested.

## Vocabulary

- **Execution**: one VM run together with the materialization of its result.
- **Obligation**: a closer that some code registered with an execution.
- **Scope**: the execution's ordered list of obligations.
- **Settled**: the result has been materialized, or the run has failed. An
  execution is settled exactly once.
- **Registration**: the handle returned when an obligation is registered. It
  can release the obligation early or take it back.

## Core invariants

| | Invariant | Enforced by | Status |
| --- | --- | --- | --- |
| I1 | **One authority.** At every moment an obligation belongs either to one scope or to host code, never both and never neither. It moves to the scope only when registration succeeds, and back only through its registration. | Registration returns an error instead of taking ownership when the scope is closed or absent. Taking back removes the entry under the scope's lock. | Demonstrated (`G3`, `C2`, `X10`) |
| I2 | **Settlement.** When an execution settles, every obligation still in its scope is released, once, in reverse registration order. | One call on every exit path of the run and of materialization. The list is detached under the lock before any closer runs. | Demonstrated (all groups) |
| I3 | **No early release.** The runtime releases an obligation before settlement only when asked: through its registration, or at the end of the construct for which the VM itself acquired it. | No code path inspects values or liveness. | Demonstrated (`E5`, `E6`, `I11`) |
| I4 | **Values are not obligations.** Copying, storing, capturing, returning or dropping a value has no lifetime effect. | The scope holds closers, not values; the VM has no per-value lifetime state. | Demonstrated (`R1`–`R5`, `N1`–`N6`) |
| I5 | **A settled scope accepts nothing; an open one accepts until settlement**, including while the result is materialized. | A closed flag. Settlement sets it before it looks for the list; a registration publishes the list before it checks the flag, under the lock. Whichever comes second sees the first. The scope is closed only by settlement. | Demonstrated (`G3`, `E7`, `E8`; unit test racing a first registration against settlement) |
| I6 | **Failures are isolated and reported.** Every closer is attempted. Errors are joined. A panicking closer becomes an error. The joined error reaches the caller on the success path and on the failure path. | Per-closer recovery; the run error and the cleanup error are joined. | Demonstrated (`L1`–`L3`) |
| I7 | **Borrow by default.** The runtime never calls `Close` on something that was not registered. | There is no discovery. | Demonstrated (`X6`–`X9`, `V1`–`V3`, `H4`) |
| I8 | **Construct-bound acquisitions.** What the VM acquires for a `FOR` or `WAITFOR` is registered at acquisition and released when the construct ends, on its normal, early and error exits; settlement covers any exit the compiler did not anticipate. | Compiler-emitted close instruction plus I2. | Demonstrated (`I1`–`I9`, `P7`) |

What is deliberately **not** promised:

- That an unregistered resource is released. The runtime does not know it
  exists.
- That a handle cannot be used after its resource was released. The runtime can
  release the resource; only the handle can refuse.
- That `Close` is called exactly once on an object whose module also calls
  `Close` directly. The runtime contributes at most one call.
- That resources are released as soon as the query no longer needs them.

## The twelve situations

### 1. Multiple references to one resource

- **Guarantee.** One acquisition, one obligation, however many variables,
  arguments or closures refer to the value (I4).
- **Mechanism.** Nothing is recorded per reference.
- **Limit.** After an early release every reference sees a dead handle. The
  handle must fail cleanly; that is module code.
- **Evidence.** `R1`–`R5`: all clean on the prototype. The baseline leaks `R3`.

### 2. Nested inside arrays and objects

- **Guarantee.** Where a value is stored does not matter (I4).
- **Mechanism.** No container is ever inspected.
- **Limit.** An embedder of the low-level API that wants a nested resource to
  outlive `Result.Close` must take it back explicitly (situation 6).
- **Evidence.** `N1`–`N6`: clean on the prototype, all leaked on the baseline.

### 3. Returned from native functions

- **Guarantee.** A resource is covered from the moment its acquirer registers
  it, before the function returns. The return value carries no obligation, so
  it may be the handle, a container of handles, a wrapper, or a value alongside
  an error.
- **Mechanism.** `Own(ctx, closer)` inside the host function.
- **Limit.** A module that does not register is not covered. This is the
  central API contract. It can be softened by a compatibility rule and made
  visible by a leak check (see [alternatives.md](alternatives.md)), but not
  enforced.
- **Evidence.** `F1`–`F6`: clean on the prototype. The baseline leaks `F2`,
  `F3`, `F4`, `F6`.

### 4. Passed between execution contexts

| Crossing | Rule | Evidence |
| --- | --- | --- |
| Frames, calls, tail calls, closures | No effect; a run has one scope. | `X1`–`X3`, `R4`, `R5` |
| Host parameters into a run | Lent. Never registered, never released. | `X6`–`X9` |
| Outer run into a nested run started by a host function | The inner run has its own scope. What it receives is lent. | `X4`, `X5` |
| Run into materialization | Same execution; the scope is still open, and the context given to the encoder carries it. A value that acquires while it is read registers like any other acquirer. | `E1`–`E8`, `E10` |
| A before-run hook replaces the context | The scope is installed by the VM, below any hook, so host functions still find it. | `P10` |
| A debugging session instead of a run | The same rules. The debugger enters the VM by its own path, and that path has to install the scope too. | The scenarios of every group on the debugging path, 81 of 83 clean |
| Host goroutine started during the run | May register while the scope is open; refused afterwards and must release itself. | `G3` |
| Inner run's result into the outer run | The inner execution settles first, so its obligations die with it. To pass a live resource outward, the host function takes it back and registers it with the outer context. | Reasoned; taking back is shown by `X10` |
| Out of the execution, to the host | The holder of the registration takes the obligation back. The execution settles without it. | `X10` |

- **Limit.** Passing a resource from an inner run outward is a manual step.
  Nothing detects its omission; the outer run would receive a closed handle.

### 5. Retained by native Go code

- **Guarantee.** Retention does not delay or prevent release. The obligation is
  released at settlement whoever still holds the value (I2).
- **Mechanism.** The scope holds its own reference to the closer.
- **Limit.** The retained pointer stays usable as a Go value. Whether using it
  is safe depends on the handle checking its state. A module that caches handles
  across runs must not register them; it owns them.
- **Evidence.** `G1`: the cached handle reports closed. `G2`: a goroutine's late
  use is rejected by the resource.

### 6. Escaping through results

- **Guarantee, public API.** Nothing escapes. Output is bytes, and settlement
  happens after encoding, so values that read from a resource while being
  encoded still work.
- **Guarantee, low-level API.** Live values are valid from `Run` until
  `Result.Close`, including resources nested anywhere in the result.
- **Mechanism.** On success the scope moves into the result; `Result.Close`
  settles it. Until then the scope accepts registrations, so a value that
  acquires only when it is read is covered too.
- **Limit.** To keep a resource beyond `Result.Close` the embedder takes back
  its registration first. A value read after `Result.Close` is a dead handle.
  An embedder that reads a lazy value from a live result must pass it a
  context that carries the scope, or own what the value acquires.
- **Evidence.** `E1`–`E10` on both paths where both apply. The baseline leaks
  `E3`, `E4` everywhere and `E2`, `E6` on the low-level path. It handles `E8`
  through encoder discovery.

### 7. Mutable and opaque host containers

- **Guarantee.** Same as situation 2. A host container is invisible to the
  runtime and does not need to be visible.
- **Mechanism.** None required.
- **Limit.** A container that acquires lazily registers at that time, with the
  context of that call. If it acquires outside any call, it owns the result.
- **Evidence.** `H1`–`H4`.

### 8. Iteration and early termination

- **Guarantee.** An iterator or stream the VM opened is released when the loop
  or wait ends: exhaustion, `LIMIT`, failure inside the body, failure of the
  iterator, timeout, cancellation (I8).
- **Mechanism.** Compiler-emitted close on the normal and handler paths;
  settlement for the rest. A stream's registration is the single path to its
  `Close`, so the stream value and its iterator cannot both close it.
- **Limit.** Resources a host function opens *inside* a loop body are ordinary
  obligations. They stay open until settlement unless the query or the module
  releases them, so the peak equals the iteration count (`I11`). Bounding the
  peak takes one explicit release per iteration (`I10`). Releasing them
  automatically at the end of each iteration would break values that still
  depend on them (`E6`).
- **Evidence.** `I1`–`I11`, `P7`. The baseline closes a `WAITFOR` stream twice
  (`I7`, `I8`).

### 9. Errors, cancellation and panics

| Exit | What happens | Evidence |
| --- | --- | --- |
| Uncaught error | Settlement; cleanup errors joined to the run error. | `P1`, `P4`, `L2` |
| Error handled by the query | Execution continues. What the failed expression acquired stays until settlement. | `P5` |
| Retry | Each attempt's acquisitions accumulate until settlement; the peak equals the attempts. | `P6` |
| Host panic | Converted to an error, or re-raised after settlement, by policy. | `P2` |
| Cancellation or deadline | Settlement as soon as the VM regains control. | `P3`, `I9` |
| Encoding failure, after-run hook failure | Settlement. | `P8`, `P9`, `E10` |
| Encoder panic | Settlement by the engine's deferred close; the panic reaches the caller, as on the baseline. | `P11` |
| Encoder panic in a debugging session | No settlement. The debugger closes the result only after encoding returns. The baseline has the same defect, and the scope does not fix it. | `P11` on the debugging path |
| Debugging session closed while the query is stopped | Settlement. | `D1`–`D6` |

- **Limit.** A host call that ignores its context delays settlement until it
  returns: about 120 ms after the deadline for a 150 ms call. A killed process
  runs nothing; remote resources then depend on their provider.

### 10. Reentrant and concurrent use

- **Guarantee.** Registration, early release and settlement may race; each
  obligation is released exactly once by the runtime. Parallel sessions do not
  share scopes. A reused session gets a fresh scope per run.
- **Mechanism.** One mutex per scope, held only around list operations. Closers
  run outside the lock, so a closer may itself register (refused) or release
  (no effect).
- **Limit.** Closers run one after another on the settling goroutine. A closer
  that blocks delays the rest; bounding it is the module's job. Calling `Close`
  on the object directly, around the registration, leads to a second call at
  settlement (`C1`).
- **Evidence.** `C2`–`C5`, `G3`, and the scope's unit tests under the race
  detector.

### 11. Cleanup failures

- **Guarantee.** I6.
- **Mechanism.** As stated there.
- **Limit.** A failed `Close` is not retried, because the resource's state is
  unknown. The order of errors in the joined error follows release order.
- **Evidence.** `L1`–`L3`. The baseline drops the error on the failure path
  (`L2`) and lets a closer's panic escape `Session.Run`, skipping the remaining
  closers (`L3`).

### 12. Providers with independent lifetimes

- **Guarantee.** A long-lived provider (a browser, a connection pool) is never
  released by an execution (I7). What an execution gets from it is a lease, and
  the lease is the obligation.
- **Mechanism.** The provider registers the *return* of the lease, not itself.
  Its own lifetime belongs to the engine or session registry, which already
  exists.
- **Limit.** A provider that hands out its long-lived handle and also registers
  it has a bug the runtime cannot see.
- **Evidence.** `V1`–`V3`: clean on the prototype. The baseline closes the
  provider's handle in all three.

## Ordering

Reverse registration order gives child-before-parent for free whenever the
child was acquired after the parent, which is always the case for a handle
derived from another. It is the same rule as `defer`, and the same order the
engine's service registry already uses.

It does not order two unrelated resources meaningfully, and it does not need
to. It makes the order deterministic, which the baseline's is not: the same
query released a parent before its child in 170 to 181 of 200 runs
([experiments.md](experiments.md#release-order)).
