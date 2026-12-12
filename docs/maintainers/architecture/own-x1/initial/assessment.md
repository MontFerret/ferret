# Ferret v2 ownership · initial independent assessment

March 11, 2026 archive `5f387ebcfc956840d42a146f7a55f49766e809ff`. This recommendation precedes comparison with any later implementation.

## Provisional recommendation

**Keep ordinary values under Go GC. Make each consumer responsible for the traversal it opens. Leave other acquisitions with the native operation or an explicit caller-owned lifetime (M).** Allow providers to issue independent leases (P) for longer use. Defer a general run-to-result cleanup stack (R). The archive demonstrates a need for reliable cursor and subscription cleanup. It establishes no requirement for arbitrary native acquisitions to escape without a cooperating owner.

The unit of cleanup is one accepted release obligation. Two views of one checkout owe one return. Two checkouts of the same client owe two. Neither a wrapper address nor an `io.Closer` assertion distinguishes these cases. A function can lend a singleton or transfer a lease with identical return values. A Go callback can also save an argument without returning it.

In the [archive probes](raw/probes.txt), closing two results for the same parameter reached its closer twice. Closing an object containing aliases reached neither the original handle nor a replacement installed through a retained map. Constructing that object inside a UDF unexpectedly yielded `nil` and `None`. The cause remains open. Discard, value plus error, panic and after-hook rejection all produced zero handle closes. Counts alone cannot establish which handles were owed a close.

## Proposed protocol

1. **Acquire locally.** Install rollback immediately on success, before another fallible step. For example, move the HTTP body defer ahead of `ReadAll` in `pkg/stdlib/io/net/http/request.go`. Return detached data where possible. Parameters and ordinary native returns are borrows. Copies, register moves, UDF returns and container mutations change no obligations.
2. **Guard traversals.** At successful `Iterate` or `Subscribe`, record the agreed release before further setup. Share one guard across stream wrappers. Separate exhaustion from unsubscribe. A source that doubles as its cursor must specify a traversal release or share one token with its owner. Apply the same rule to helpers outside the VM.
3. **Unwind by control flow.** Give each frame a guard stack and compiler-defined cleanup depths at exit targets. Normal `OpClose` consumes its guard. Before a catch jump, protected unwind, return or tail replacement, drain only exited regions, innermost first. Keep outer cursors and loops that resume. Defer final cleanup for escaping errors and panics. Check cancellation during waits and at loop backedges. Cleanup must remain runnable after cancellation. Arbitrary Go calls can still block.
4. **Close results explicitly.** Preserve lazy opening on first `Next`. Close an opened cursor before its dependencies, including after partial reads, EOF or failure. Never close a borrowed root by inspection. Cache the close outcome, reject subsequent reads and clear private references. Callers must close even unread results. Providers must copy volatile rows or support their validity independently. Keeping a cursor open cannot repair a buffer overwritten on the next read.
5. **Account for failures.** Mark each obligation spent before calling out. Reject duplicate adoption and late registration. Continue after a close error or recoverable closer panic, join failures with the primary error and report secondary failures diagnostically on caught paths or propagated panic. Preserve the VM panic policy. Promise one attempt on unwind. A failed release can leave a handle open.

## Walkthrough of a live return

For `LET h = ACQUIRE() RETURN {one: h, many: [h,h]}`, the embedder opens a provider batch around execution and consumption. A participating factory follows this proposed sequence.

```text
lease = provider.acquire()
defer rollback unless adopted
batch.adopt(lease.token, lease.release) or fail
return lease.view()
```

The caller defers reverse-order batch cleanup before running, then defers result close on delivery. An after-hook veto still drains the batch. On success the provider must support all three aliases past `Engine.Run`’s session and plan teardown until consumption ends. A caught failure does not revoke a view already stored elsewhere. Raw `VM.Run` returns no closer for the run, so the caller still owns the batch. Nested runs use separate batches. A worker must detach data or acquire its own pin before the borrow ends. Shutdown stops admissions and waits for outstanding pins. Hidden retention and abandoned results defeat deterministic deadlines.

## Evidence and limits

**Control flow matters.** At O0 and O1 a [caught failing loop](raw/extra.txt) closed once without a limit. With `LIMIT 1` the catch landed at reset instruction 12, skipping close at 11. Ordinary `LIMIT 1` read twice. A separate second-read failure left the cursor open. Lazy results closed the source alone. Channel EOF, message failure and a cancelled silent wait all missed unsubscribe. A cooperative single-cursor guard covered four cases, including joined read and close failures. Frame-aware unwind and lazy result integration remain designs.

**Batches can exhaust a provider.** In [compiled FQL trials](raw/tests.txt), caller and context batches each peaked at 4,096 live leases and failed on acquisition 33 under a cap of 32. Both drained fully. Local release peaked at one but returned booleans. At 1,024 acquisitions [median times](raw/summary.md) were 139 and 142 µs respectively, including cleanup but excluding consumption. The synchronous wrapper survived consumer panic and repeated reuse. It never transferred a batch to a public result. A [separate drain test](testdata/historical/drain_test.go) exercised reverse order, reentry, two errors and a panicking closer.

**Avoid unconditional installation.** Across ten [alternating-order pairs](raw/rotated.md) on M2 Max, darwin/arm64, GOMAXPROCS=2, an empty context batch added 80 B and two allocations per run throughout. Reused O1 `RETURN 42` rose from 24.63 to 61.28 ns/op. The median paired increase was 36.99 ns. The original apparent loop speedup disappeared [under rotation](raw/rotated-contrast.txt). These measurements price the adapter only.

**Selective survival needs information.** With one needed lease among 1,024 synthetic leases carrying 16 KiB each, [post-GC heap growth](raw/heap.txt) was 16.85 MB for R versus roughly 17 KB for P and 26 KB for graph tracing (G). P received the exact export list. G kept everything on opaque edges. With one lease and 10,000 nodes, G took 134 µs versus 67 µs for R including construction and teardown. [Undeclared mutation](testdata/historical/graph_cases_test.go) produced stale views under both selective policies. Reject general tracing and per-slot reference counting. Neither sees arbitrary Go writes. Counting also misses cycles and adds work to ordinary stores. Its cost was unmeasured.

Separately, a reused VM retained 8 MiB of discarded data until another run. Audit private roots independently of release accounting.

## Migration and reversal criteria

Start with local fixes and traversal tests. Version the removal of implicit root closing, migrate dependent factories to explicit batches and preserve `IsScalar` in concrete results. Require sequential session use and fixed bindings. The reused raw VM called the old same-named function in the rebind probe. Validate nested exits, held results across reuse, provider shutdown and real driver limits before adoption.

Reconsider opt-in R if independent modules repeatedly rebuild the caller batch or must deliver live results without it. Bind after context-replacing hooks, roll back through failed delivery and transfer the entire bounded batch on success. If quotas fail before delivery, require earlier release, detached data or admission limits. No handoff policy removes that constraint.
