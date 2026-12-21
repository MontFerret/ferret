# Lookup, initialization and lifetime preservation

The [pinned G generator](https://github.com/MontFerret/ferret/tree/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g) produced the [expected trees](evidence/pinned.txt) including G, MG and NG. The [driver](main.go) checks their hashes and the detached reference before editing copies. [Final source digests](evidence/sources.txt) use X2g's sorted SHA-256 listing, excluding installed benchmark fixtures. The [fixture and executable hashes](evidence/build.txt) cover the measurement builds. [Control and migration checks](evidence/code/variants.txt) retain X2f's exact migration and the automatic-scope switch.

## Two shapes

1. **Split the lookup.** [Original diagnostics](evidence/code/G-compiler.txt) show costs of 88 for lookup, 92 for Open and 100 for Enter against an inline budget of 80. The [first shape](evidence/screen/split.diff) reads the key and decodes authority via two small helpers. [Both inline](evidence/code/split-compiler.txt) in Open and Enter. [Machine code](evidence/screen/split.asm) still calls Enter from the VM. The nested screen pointed in the same direction for both H invocations, with uncertainty across zero. That remaining call justified one revision.
2. **Make both steps available to the guard.** The [final diff](evidence/code/implementation.diff) adds a transient, unexported `entry` value in the internal lifetime package. It pairs the original context with its one lookup result. The guard immediately calls `Entry(ctx).Into(&it.embedded, enclosing, false)`. The original method delegates to the same expression. The [compiler](evidence/code/entry-compiler.txt) inlines Entry (77) and Into (68) in the guard, including the context read (69) and decode (23). Enter itself remains too large (153). No further shape was tried.

Both [screens](evidence/screen) ran four focused rows for 16 rounds each at 40 ms. Numbers are paired H/G and dup=H/G percentages. These exploratory comparisons belong to their respective builds.

| Row | Split | Entry |
|---|---:|---:|
| Count/scan8 | −0.29 / +1.03 | −1.66 / −0.65 |
| Count/borrow8 | −1.09 / −0.23 | −2.20 / −1.94 |
| Reverse/host2 | −0.76 / +1.41 | −1.75 / +2.12 |
| VM/nested17 | −0.50 / −0.42 | −0.70 / −2.50 |

The second borrowed row and the verified removal of both VM calls warranted a full campaign. No toolchain, optimization flag, file padding, build path search or compiler directive was used to alter inlining.

## Actual measured callers

Compare [G](evidence/code/G.asm) and [H](evidence/code/H.asm) from the non-audit test executables. Counts below cover the specific authority lookup and initialization segment. All paths retain the required host and cleanup calls.

| Site | G | H | Remaining work |
|---|---|---|---|
| COUNT scan and borrowed, runtime ForEach line 32 | Open → lookup → indirect Value | Open → indirect Value | Heap boundary, Iterate, ForEachIter, deferred Finish and End |
| Host REVERSE, reverseList line 50 | Open → lookup → indirect Value | Open → indirect Value | Length before entry, destination creation and mutation, Complete, deferred Finish and End |
| General VM traversal, execState.iterate line 85 | Enter → lookup → indirect Value | Inline read and initialization with indirect Value | Traversal allocation, append guard before Iterate, pop and End |
| prepare for acquisition, lines 81 and 87 | Out-of-line lookup for saved and optional read contexts | Same | Live checks, reservation, factory, commit or rollback |
| Measured COUNT and exact native bypasses | No automatic scope | Same | Original length and exact type checks |

[Calls in G](evidence/code/G-calls.txt) and [H](evidence/code/H-calls.txt) show the retained acquisition, guard and result paths. [NG](evidence/code/NG.asm) and [NH](evidence/code/NH.asm) omit automatic opening on the selected sites. They retain the traversal storage, helper defer and normal run and result handling.

Both generated implementations allocate the escaping helper boundary and the VM traversal. The zero-sized key is reported as escaping through the context interface. The entry pair requires no separate allocation. The call listings, [allocation checks for G](evidence/code/G-alloc.txt) and [H](evidence/code/H-alloc.txt), physical audits and final B/op agree. No backing object, pooled storage, closure or retained capacity was added.

## Why the same lifetime rules apply

The read asks every non-nil incoming context for the private key once. The same type switch accepts a root or a boundary. Missing authority fails before using an enclosure or writing storage. A supplied enclosing scope supplies structural ancestry only after that check. The original context remains the forwarding parent. Provider calls, factories and release callbacks stay outside ownership locks. The guard still encloses nested work and precedes fallible initialization. Exact Array, Object and Range traversal bypasses and the Array construction bypass remain unchanged.

The refactor stops at the four existing initialization fields. The original root and scope definitions, full-width limit, result flag and traversal carrier are intact. Admission, permanent expiry, resumption, cancellation through managed ancestors, accounting, rollback and publication follow the unchanged [G transitions](https://github.com/MontFerret/ferret/blob/062bbe7f43944ce9718470e0f6fcac6caef68184/docs/maintainers/architecture/own-x2g/architecture.md). Private drains still join an active drain. Detached publications have one custodian who waits for callbacks. A repeated root or result disposer may return sooner. There is no new synchronization or producer contract.
