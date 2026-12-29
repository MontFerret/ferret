# Transitions, layout and staged changes

[OWN.X2f](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/architecture.md) is the lifecycle contract. This file records only what X2g changes in the generated research implementation, and why the changed transitions keep that contract. The Stage A table below was written before the Stage A code. One sentence of it was corrected after [review](review.md).

## Stage A — a root that never admitted

### What X2f does

The X2f root uses `idle → stopped → closing → ended`. It stays `idle` after its account is created, and a conversion root that resumes an account also starts `idle`. The account pointer is guarded by the root mutex. Neither `idle` nor a nil account read without the mutex therefore proves that a root admitted nothing, so every terminal takes the mutex twice: once in `Stop`, once in `Detach`.

### The added state

| Root state | Meaning | Left by |
|---|---|---|
| `idle` | Never admitted. No account, child node, pending reference or record can exist. | `charge` (to `active`), `Stop` (to `sealed`), `Detach` (to `ended`) |
| `active` | Engaged. Some admission reached `charge`, or the root resumed an account. This is permanent: it says nothing about current duties. | locked `Stop`, locked `Detach` |
| `stopped` | Engaged and sealed for admission. | locked `Detach` |
| `sealed` | Never admitted and sealed for admission. | `Detach` (to `ended`) |
| `closing`, `ended` | As in X2f. | |

`live()` still tests `state >= stopped`. `sealed` sorts above `stopped` and below `closing`, so every inherited comparison keeps its meaning. Child states are unchanged.

**Invariant.** An account, a linked child node, a pending reference or a record exists only on a root whose state left `idle` through `active`. `Begin` with a resumed account stores `active` before the root is published. `ledger()` is called only from `charge`, after the engagement step below.

### Linearization points

| Transition | Linearization and outcome |
|---|---|
| First acquisition or first checked `Transfer` versus `Stop` | Both act on the one root state word. `charge`, under the root mutex and before `ledger()`, performs `CAS(idle → active)`. `Stop` first tries `CAS(idle → sealed)`. Exactly one succeeds. If the seal wins, `charge` returns the expired error before any account exists and before the factory is called. If admission wins, `Stop` falls to the unchanged locked path and is ordered after the admitting critical section. |
| First acquisition or transfer versus the joining terminal (`Detach`, root `End`) | `Detach` tries `CAS(sealed → ended)` or `CAS(idle → ended)`. Either can succeed only on a root that never engaged, which has nothing to join. If neither succeeds the root is engaged. No transition returns to `idle` or `sealed`, so from then on the state changes only under the mutex, and `Detach` takes the mutex and runs the unchanged `drain`. An admitted factory holds its pending reference from the same critical section that engaged the root, so the locked terminal observes it and waits through commit or rollback. |
| Account installation, pending work, publication | Unchanged and still under the root mutex. The account is created after engagement in the same critical section. Pending references are added before the mutex is released and before the factory starts. Publication links the record under the mutex at commit. |
| Empty handoff to a raw result | `Stop` seals, guards unwind (an unused child ends with its own `idle → ended` CAS as before), `Detach` moves `sealed → ended` and returns `Policy{Limit}` with no account. The result stores that policy. The old root is `ended`; every context derived from it fails `live()`. |
| Result close versus conversion or direct transfer | Unchanged. The result mutex still arbitrates `closed`, `materialized` and `busy`. A conversion or transfer builds a fresh root from the stored policy with `BeginResult`, so the custody bit is set before the first reservation. With no account that root starts `idle`; with a resumed account it starts `active`. Its `Detach` returns the exact limit on either path. |
| Retained authority after an empty run | The root is allocated per execution and is never reset or reused. A retained root or unused child context from an ended run reaches `charge`, fails `live()` on the `ended` root, and starts no factory. A later run of the same VM has a different root. |

`Stop` remains only the admission barrier. It joins nothing. The terminal that takes custody still does the joining, and a concurrent repeated disposal may still return before that cleanup finishes.

### What Stage A does not change

`vm.Result` keeps its mutex. `Root()` reads the value that `Close` clears, so a lock-free close would either race with that read or leave the value pinned by a closed result. Busy refusal, one-shot materialization and the released diagnostics are untouched. Budget semantics, the default limit and every public signature are untouched.

## Stage B — root and scope shapes

### What X2f does

One 56-byte `Boundary` struct, in the 64-byte allocation class, is both the root and every scope. A root never uses `up`. A scope never uses `mu`, and uses `limit` only as a destination flag. The VM carrier holds a 48-byte iterator, a pointer to its own embedded boundary and that 56-byte boundary: 112 bytes.

### The split

| Type | Fields | Size (64-bit) | Class |
|---|---|---:|---:|
| `Root` | `parent`, `n`, `limit`, `mu`, `state`, `result` | 48 | 48 |
| `Boundary` (scope) | `parent`, `up`, `r`, `n`, `state`, `build` | 48 | 48 |
| VM `traversal` | iterator, embedded `Boundary` | 96 | 96 |

`limit` is still a full `int`; no state is packed and no legal range is narrower. `account` (88), `node` (48), `record` (48), `vm.Result` (48) and the 40-byte guard entry are unchanged. `TestScopeLayout` fails if either shape leaves the 48-byte class on a 64-bit target or if `limit` stops being an `int`.

A scope now holds its root directly, so root lookup no longer walks the parent chain. The enclosing-scope chain is still walked for `live`, activation and pending counts, exactly as before. Internally an authority is a `handle{root, scope}` whose scope is nil for the root itself. Every rule that X2f expressed as `s.up == nil` is the same rule expressed as `scope == nil`.

The VM guard was the only consumer naming the old lookup and initializer. It now calls `Enter(ctx, enclosing, false)` on its embedded storage. `Entered` tells the carrier whether that storage is a scope, which replaces the carrier's pointer to its own field. The scopes-disabled control keeps the embedded storage and never enters it. Storage that was never entered ends as a no-op and refuses completion after its end, exactly as X2f's zero value did.

### What moved, and what did not

* **Per empty scope:** 64 → 48 bytes, still one allocation. The allocation count is unchanged.
* **Per execution:** the root is 64 → 48 bytes. No new root allocation exists.
* **Per VM host traversal:** the carrier is 112 → 96 bytes, still one allocation.
* **Active scope:** the lazy 48-byte node and the 88-byte account are unchanged, so an acquiring scope costs the same number of objects and 16 fewer bytes.
* **Retention:** a retained scope keeps its parent context, enclosing scopes and root, as it did through `up`. The root pointer adds no new object to that set. No storage is shared between scopes, reused or reset, so no scope can keep another operation's context or payload alive. The inherited weak-reference retention tests and the retained VM guard test pass unchanged.

### Escape and generated code

`Open` still returns its scope as a `context.Context` that the helper passes to an interface method on an arbitrary host type, so the compiler reports `&Boundary{...} escapes to heap`, as it reported `new(Boundary) escapes to heap` for X. [Escape and inlining decisions](evidence/escape.txt) are recorded for X, R and G. Nothing here devirtualizes a caller or stops a fixture retaining its context.

Stage B changed two inlining decisions on this path. X's `Lookup` and `Init` were inlined into their callers. G's `lookup` has a type switch over the two shapes and costs 88 against a budget of 80, and `Enter` costs 100, so neither is inlined. That is one more call per helper scope and two per VM host traversal. [Its effect is bounded by observation and not isolated](performance.md#where-the-empty-scope-premium-is).

## Attempts and rejections

Two implementation hypotheses were attempted, one per target. Both are retained. The single replacement was not used: after Stage B's CPU result, the decomposition indicated no admissible alternative.

| Idea | Disposition |
|---|---|
| **A. Explicit never-admitted root state** | Retained. |
| **B. Separate root and scope shapes** | Retained. It cut 16 bytes from every scope, root and host traversal carrier. Acquiring paths measured 2% to 7% faster in this pair of builds. It did not reduce the CPU cost of an empty scope, which was the hypothesis under test. |
| Lock-free `Result.Close` | Not attempted. `Root()` reads the value `Close` clears. Without the mutex that is a race, and not clearing pins the value in a closed result. |
| Chunked or bump placement of scopes under a root | Not attempted, and not used as the replacement. It is the only general way to remove the allocation call, which is [roughly half the premium or more](performance.md#where-the-empty-scope-premium-is). It is rejected on these grounds and not on its size: it removes no bytes, makes sibling scopes keep each other's parent contexts alive, adds shared mutable state to the path that is lock-free today, costs the root its 48-byte class, and pays off only on a long-lived root with many invocations, which is the shape of the benchmark fixture and not of one execution. |
| Root and result in one allocation | Not attempted. A retained context would pin the result value, and a retained result would pin the request context. |
| First scope embedded in the root | Not attempted. Every execution would pay for it, including resource-free ones. |
| Narrower `limit`, pooling or reset, unsafe layout tricks, opt-in hints, fixture-specific paths | Excluded by the task. |

## Staged change record

| Step | What happened | Outcome |
|---|---|---|
| 1 | The pinned X2f generator was run on this host. | All seven inherited trees have the digests X2f recorded. X passes X2f's focused suite with 46 top-level tests. |
| 2 | The Stage A transition table was written, then the code, then its witnesses. | R passed the inherited suite, the new witnesses and the race selection. |
| 3 | Stage A was screened on three rows before going on. | Constant execution about 9% faster with unchanged allocation. Stage A was kept as the base for Stage B. |
| 4 | X's scope premium was measured and inspected on this host. Every mention of a scope type outside the lifetime package was checked. | No consumer names a root as a scope, so the two-type shape was chosen over a shared header. |
| 5 | Stage B was written with the guard edit. | G passed the inherited suite unchanged. Every inherited test file stayed byte-identical. |
| 6 | Stage B was screened on five rows. | 16 bytes fewer per scope, no CPU change on the scope rows, small gains elsewhere. Kept for the bytes. The replacement was held back pending the full campaign. |
| 7 | First pass of the independent review, on the frozen trees. | No material defect. Three minor findings fixed and one recorded as a limit, eight witnesses added, a new freeze, full requalification. The [superseded freeze](evidence/pre-review/sources.txt) is retained. |
| 8 | The 16-round campaign, then one longer follow-up on the borrowed-cursor row, then a diagnostic of one empty scope. | [Results](performance.md). No admissible representation change was indicated that would recover the scope's CPU cost, so the replacement was not used. |
| 9 | Second pass of the same review, on the fixes and the performance attribution. | Every reported number reproduced from the raw samples. The attribution text was corrected, two witnesses and a replayable mutation tool were added, and the diagnostic gained its two missing baselines. Only test files changed, so the [final freeze](evidence/sources.txt) was requalified in full and its timed executables were [rebuilt and found identical](evidence/rebuild.txt) to those measured. The [campaign-time freeze](evidence/campaign-freeze/sources.txt) is retained. |
