# OWN.X2g — Reduce fixed execution and empty-scope costs

**The fixed cost of a resource-free execution came down. The CPU cost of an empty host boundary did not.** Both changes keep [OWN.X2f](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/README.md)'s evaluated lifecycle contract and public surface, and are recommended for the research candidate. The recurring scope cost remains a maintainer decision, now with evidence that representation changes alone will not remove it.

All timings are from one Apple M2 Max with Go 1.27.4, with every arm rebuilt and measured together. They are not comparable with X2f's published numbers from another host.

| | X2f (X) | X2g (G) | Change |
|---|---:|---:|---|
| Constant execution | 145.60 ns, 112 B, 2 allocs | 127.85 ns, 96 B, 2 allocs | −17.95 ns (−12.39%), slower in 0 of 16 rounds |
| Root locks in a resource-free execution | 2 | 0 | two atomic steps instead |
| Empty host boundary, scan / borrowed / REVERSE | +17.15 / +17.64 / +20.84 ns, +64 B, +1 alloc | +18.85 / +19.80 / +19.65 ns, +48 B, +1 alloc | CPU not reduced, 16 bytes fewer |
| Acquired cursors and destinations | | | 2% to 7% faster in this pair of builds, 16 or 32 bytes fewer |
| Constant execution against legacy B0 | +53.26% | +34.16% | still one more allocation |

No row regressed by 5% or more. The largest unfavorable median is +1.62% on one scope row. A longer follow-up put it at about +1%, and separately built executables showed the opposite sign.

## The five questions

**1. What changed, and why is it still correct?**
*Stage A.* A root gained an explicit "never admitted" state. The first admission moves the root to "engaged" with a compare-and-swap, under the root lock, before any account can exist. A terminal seals or ends a never-engaged root with a compare-and-swap on the same word and takes no lock. Exactly one of the two wins. If the seal wins, the request is refused before a factory starts. If admission wins, the terminal takes the unchanged locked path and joins the admitted work. A root resumed from an existing account starts engaged.
*Stage B.* The one 56-byte structure that served as both root and scope became a 48-byte root and a 48-byte scope. The limit is still a full `int` and nothing is packed, pooled or reused.
[Transitions, layout and rejected ideas](architecture.md). X2f's 46 focused tests pass unchanged with 21 added, the race selection passes three times, and an [independent review](review.md) in two passes found no material defect in the change.

**2. How much fixed execution cost was removed?**
11 to 13 ns per execution from Stage A, which is 6.7% to 7.4% of the three shortest rows, by removing the locked terminal path. Stage B adds 3 to 7 ns on those rows, with the cause not isolated from code placement. Together: −17.95 ns (−12.39%) on constant execution, −9% on one native call or one getter, and −34.5 ns (−3.22%) on a reused engine session. Bytes fall by 16. The allocation count does not change. [Tables](performance.md#resource-free-execution).

**3. How much host-boundary CPU and allocation was removed, and where did storage move?**
CPU: none. An empty boundary costs 15 to 21 ns before and after, across the campaign, the follow-up and the screens. Allocation: 64 to 48 bytes per boundary, still one object. Storage moved nowhere: no cost was shifted to the root, the result, the VM, the caller or an acquiring scope. A [diagnostic](performance.md#where-the-empty-scope-premium-is) shows why smaller did not mean faster: a 48-byte allocation costs the same as a 64-byte one. That allocation is roughly half the premium or more, and the compiler cannot avoid it while the scope is handed to arbitrary host code. Stage B also lost two inlinings on this path, an unisolated confound bounded at about a nanosecond.

**4. What happened to acquired paths, the VM and the engine?**
Acquired cursors and destinations are 2% to 7% faster in this pair of builds, with the same lock and object counts and the cause not examined. The 128-call native and getter rows, the short native loop and nested traversal show no resolvable change and no dispatch-proportional ownership work. The fresh engine session is unchanged within noise. [Tables](performance.md#acquired-paths).

**5. What is unchanged, uncertain or left to maintainers?**
*Unchanged:* every public signature, method set, error and author obligation. The compiled export digest of G equals X's. The only removals relative to alpha.64 are still `Result.AdoptValue`, `Result.AdoptCloser` and `Materialized[T].Closers`. The broader regression selection fails the same 87 top-level tests, case for case and cause for cause. Budget semantics, the default limit and the native bypass list are untouched. [Qualification](qualification.md).
*Disposal wording, clarified and not strengthened:* Competing private-scope drains wait for the active drain. Root and result disposal detach publications once; the caller taking custody waits for their release callbacks. A concurrent repeated disposal may return before that cleanup finishes.
*Uncertain:* one host, one operating system, one toolchain patch level below X2f's. Linux/386 was compiled and vetted, not executed. One race window has no deterministic witness. The cause of Stage B's CPU gains is not isolated from code placement, which moves short rows by up to about 3% between builds.
*Maintainer policy, not decided here:* whether a 15 to 21 ns, one-allocation charge per empty host boundary is acceptable; whether constant execution a third slower than legacy is acceptable; any numeric budget, cost exception or shipping default. X2f's open decisions on busy refusal, result custody, cancellation veto, budget and cleanup-error rules are untouched.

## Scope

Everything here is research material in a nested module. Runtime changes exist only in generated, disposable exports. No production package, root module file or FQL source changed. OWN.X2f's files are used at their pinned commit and were not edited. OWN.X2e was not repaired, remeasured or revived. This does not approve production integration, a migration or a next experiment.

[Replay](replay.md) · [Review](review.md) · [Frozen sources](evidence/sources.txt) · [Input pins](evidence/pins.txt) · [Host](evidence/host.txt) · [Raw timings](evidence/samples.txt) · [Summary](evidence/summary.tsv)
