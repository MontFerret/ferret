# OWN.X2h — Recover and measure scope-path inlining

**Retain G for the next experiment.** H removed real calls, but its clearest primary gain was less than 1 ns and a long acquired scan slowed by about 136 ns. These are results for two measured executables. The contribution of inlining alone remains unresolved.

G is [Claude's final #1202 candidate](https://github.com/MontFerret/ferret/tree/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g) regenerated on an Apple M2 Max with Go 1.27.4. H is the second and final shape of the local refactor. Both were measured here, on battery. See the [two corrections to X2g](baseline-notes.md) about allocator attribution and result locks.

| Full operation | G ns/op | H ns/op | Paired H − G ns/op | Paired change | H slower | B/op both | Allocs/op both |
|---|---:|---:|---:|---:|---:|---:|---:|
| Count/scan8 | 70.435 | 70.295 | −0.210 | −0.30% | 4/16 | 56 | 2 |
| Count/borrow8 | 62.510 | 61.525 | −0.940 | −1.51% | 1/16 | 48 | 1 |
| Reverse/host2 | 69.590 | 69.740 | +0.035 | +0.05% | 9/16 | 112 | 4 |
| VM/nested17 | 6,674 | 6,653 | −28.5 | −0.43% | 3/16 | 6,128 | 43 |

Differences are medians of within-round changes. Arm medians are shown independently.

1. **Which calls went away?** The shared helper path still calls `Open`, which now performs lookup directly. Each general VM traversal lost the calls to `Boundary.Enter` and `lookup`. Both paths still ask the incoming context for authority exactly once. [Disassembly and implementation](implementation.md).
2. **Did the operations improve?** Borrowed COUNT improved in both invocations of H. The other helper changes were unresolved. The small nested traversal gain was less consistent in the duplicate.
3. **Can we credit inlining?** The scopes-disabled borrowed control moved +1.135 ns, opposite to and larger than the full gain. The controls show sensitivity to the build. They cannot assign the gain to particular instructions. [Paired evidence](performance.md).
4. **What else changed?** No observed allocation, layout, retention, API or behavior delta on the declared checks. Both arms reproduce all 87 inherited failing top-level tests. Lazy8 slowed 2.64% and lazy128 slowed **19.74%** in the primary comparison. The latter requires maintainer review. [Qualification](qualification.md).
5. **Why G?** The internal two-step entry adds complexity. The narrow benefit, control movement and repeatable acquired-path regression leave no evidence to justify adopting it. The choice preserves G without accepting an overhead budget or trading one workload for another.

[Sampling decision](sampling.md) · [Replay](replay.md) · [Independent review](review.md) · [Raw campaign](evidence/samples.txt) · [All comparisons](evidence/summary.tsv)

This standalone research module changes only disposable exports. Production, FQL, producer migration, policy choices and further experiments remain outside this work.
