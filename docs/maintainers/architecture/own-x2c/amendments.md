# Proposed amendments to OWN.X2

OWN.X2 is
[`281c49c9`](https://github.com/MontFerret/ferret/tree/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2).
Its owner model, admission rules, result handoff and fault isolation are kept.
The amendments replace its **delivery mechanism** and the one guarantee that
only that mechanism could provide.

X2 rejected "register via Go context" for three reasons
([decisions](https://github.com/MontFerret/ferret/blob/281c49c996467968961f163693d415c55792fe04/docs/maintainers/architecture/own-x2/decisions.md#choice-of-native-interface)).
Two do not hold for the design tested here, and the third is the amendment:

| X2 objection | Finding |
| --- | --- |
| "Registration comes too late for pre-open refusal." | True of `Own(ctx, closer)`. `Acquire(ctx, open)` admits and reserves before `open` runs. Zero factories start at capacity on every capability path. |
| "Derived contexts propagate capability." | They propagate it and cannot widen it. Admission checks the execution's own seal and cancellation, so `WithoutCancel` and fresh deadlines do not bypass them. |
| "A saved context can spend during another call." | Still true within one execution. Preventing it needs a new authority per call, which is the cost X2 set out to avoid. See amendment 1. |

## Amendments

| # | X2 text | Proposed text | Counterexample | What becomes contractual |
| --- | --- | --- | --- | --- |
| 1 | Row 14: limit authority to the actual operation including defers. | Authority to publish lasts for the execution, from begin to terminal seal. Operation scopes bound private work. | CX01: a context saved by A acquires during B and is charged to the same execution. | Attribution of an acquisition to the operation that made it. The runtime still enforces the execution boundary, the limit, the seal and result isolation. |
| 2 | Row 13: plain Go context carries no rights. | The execution context is a standard `context.Context` that carries the right to acquire against its own execution. There is still no universal `CallContext`, permit or `Outcome`. | CX03, CX12. | Nothing. |
| 3 | Rows 12 and 16, decision X2.2: opt-in typed producers and narrow typed methods for every indirect producer. | Every indirect producer participates by calling `sdk.Acquire` with the context it already receives. No typed outcome, no parallel acquiring interface, no second registration form. | CX04, CX12, capability matrix. | Producers must pass the context they were given. An unrelated context is refused explicitly. |
| 4 | Row 24, decision X2.5: declarations for fresh and borrowed iterators and subscriptions. | Acquisition is the declaration. An `Iterate` that acquires inside a consumer's traversal bracket is fresh. One that does not is a loan. A stream settles its own grant in `Close`. | CX06, `TestFORTraversal`. | Consumers that want prompt release bracket their traversal. |
| 5 | Row 41: release stale VM and permit roots. | Unchanged, with the retained-context rule made explicit: a retained expired context keeps 48 bytes and its Go parent, never the account, a resource or the result. | CX11. | Modules should not retain contexts. If they do, the cost is Go's, not the owner's. |

Every other row is retained as written. The prototype implements the
admission, limit, rollback and result-handoff rules of decisions X2.3 and X2.6
unchanged, and row 15 (Go context behaviour) is tested directly.

## Is strict per-callback revocation necessary?

No, for three reasons the experiments make concrete.

1. It cannot be had for free behind a standard context. One shared context
   cannot tell a retained reference from the current call, so strictness means
   a derived authority per call: +128 allocations and +64.1% time on 128
   ordinary calls for C1, +50.0% for the arena form
   ([performance](performance.md#density)).
2. It refuses valid work. `Stream.Read` produces payloads on a goroutine that
   runs after `Read` returned. Execution scope admits them. Per-callback scope
   cannot without a new interface.
3. What it prevents is bounded. A stale context inside one execution can only
   spend that execution's own limited account, and everything it acquires is
   released at that execution's terminal.

## Does execution-scoped authority suffice?

Yes for the eight required guarantees, with the statuses in the
[contract](contract.md#required-guarantees). Do explicit operation scopes close
the remaining gaps? Yes for private work and traversals, on the condition that
consumers bracket: the VM loop and three shared runtime helpers in the patch.

## Remaining risks

| Risk | Detail |
| --- | --- |
| Misattribution inside an execution | Amendment 1. Bounded, not detected. |
| Region marks are exact only without concurrent acquisition | B2 moves everything accepted during the bracket. A stream goroutine of the same execution that acquires during an `Iterate` call, without pinning its grant, would have its payload captured by the traversal and released at loop exit (`TestBracketMisattributesConcurrentAcquisition`). That is an early release of a published duty, so B2 is not a safe default. B1 is exact and costs one allocation per host traversal. |
| Terminal join can block | Waiting for in-flight factories makes dependent rollback safe, and a factory that never returns blocks disposal. Cancellation cannot force Go code to unwind (X2 row 15). |
| Late release for consumers that do not bracket | Safe, and it holds capacity until the terminal. |
| Context identity | A context derived in `vm.Run` is not `==` to the caller's. One baseline test fixture depends on that. |
| Scope of the prototype | The debugger and retained-run paths, engine materialization, operation-bound reporting (X2.8) and control-target proof (row 28) are not patched. Legacy `io.Closer` tracking still runs next to the owner. |
| One measurement cohort | Darwin/arm64 on one machine. No hosted campaign, by scope. |

## Maintainer decisions

| # | Decision | Recommendation | Alternative and its cost |
| --- | --- | --- | --- |
| C1 | Accept execution-scoped authority (amendment 1). | Accept. | Keep per-callback expiry and take the per-call cost, or keep X2's typed producers and the duplicated interfaces. |
| C2 | Where the execution context begins. | In the engine session and in an explicit low-level entry, keeping `vm.Run` identity. Decide before reconstruction because it fixes who is managed by default. | Begin inside `vm.Run`: every caller managed, context identity lost, one test fixture to change. |
| C3 | Traversal mechanism in VM consumers. | The exact derived scope, ended at once when `Iterate` acquired nothing. It is the cheapest variant that keeps guarantee 7 unconditionally. Its cost is one 112-byte allocation and about 42.2 ns per host traversal, which is +11.2% on a program of 17 small loops and +2.1% on one loop of 128 ([measured](performance.md#whole-programs-on-the-patched-vm)). A single-use arena of scope records would remove the allocation count and was not prototyped. | B2: no allocation and the lowest cost (+1.4% on the same program), with the rule that a goroutine other than the operation's own must pin what it acquires. Or the scope kept for the whole loop, which also lets a cursor open lazily through the context `Iterate` received and costs the most. |
| C4 | Terminal policy for in-flight factories. | Wait by default, and document that providers with dependent resources hold a lease. | No wait: disposal never blocks, and a contract-violating worker may roll back against a closed parent. |
| C5 | Whether an acquisition made inside `Iterate` may outlive the traversal. | Private by default, `Grant.Publish` to keep it. | Published by default with an explicit traversal-local helper: fewer surprises for lazy caches, later release. |
| C6 | Default limit and whether direct Go callers get `ErrUnmanaged`. | Keep the explicit error and `sdk.Standalone`. | A silent standalone fallback, which R3c showed defeats the limit. |

Research only. No reconstruction is proposed here, and none should start
without a decision on C1 and C2.
