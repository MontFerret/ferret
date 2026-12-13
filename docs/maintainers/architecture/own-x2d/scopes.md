# Exact private lifetimes

## Why a guard exists before the first open

A producer can borrow, open in `Iterate` or wait until `Next`. Only the producer knows which occurred. The consumer knows the last legal use. An unrelated acquisition can commit between those calls. In [the interference test](experiments/testdata/tests/pkg/xqualification/traversal_test.go) the iterator blocks in initialization, another worker publishes through the root, then iteration starts, acquires privately and returns an independently published row. Only the cursor may close at traversal end.

An interval of account sequence numbers cannot answer which operation owns those entries. Fable's [exact B1](https://github.com/MontFerret/ferret/blob/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c/architecture.md) is the attribution reference. Fable's region-capture B2 is excluded. **X2d B2** below means exact scopes with legacy tracking still present.

All tested representations carry the precise lifetime in a standard derived context, including an initially empty scope. The consumer retains its termination handle. No per-capability mirror, goroutine-local state, identity comparison or ownership test on returned objects is involved.

| Variant | Fresh storage and first registration | Empty managed operation | VM nested traversal |
| --- | --- | --- | --- |
| S1 | Separate boundary. Allocate a private list header lazily at first private commit. | One boundary, no account or list allocation. The pointer still occupies space. | Separate boundary per iterator. |
| S2 | Same separate boundary, with the private tail stored directly. Producer links its record there. | Same size class, avoids S1's first list allocation. | Separate boundary per iterator. |
| S3, used in B4 | Store S2 in the fresh VM iterator wrapper. Keep S2 for helpers with no reusable state. | Generic operations still allocate one 80-byte boundary. | Same allocation count as B1s, plus 80 bytes per iterator. |

S1 and S2 each add 17 allocations and 1,632 bytes to the 17-traversal VM case versus B1s. S3 adds 1,360 bytes and zero allocations there. The 272-byte difference includes the allocator's rounding of separate wrapper storage. This saves an allocation per traversal without reviving a token. The [paired timings](performance.md) show the residual cost.

## Exit and retention rules

* `ForEach` owns creation through predicate completion. `ForEachIter` consumes an iterator supplied by its caller and borrows the surrounding lifetime. `COUNT` uses the former for scans and bypasses traversal for measured sources. `ToList`, `ToMap`, SDK decode and the JSON and MessagePack iterators use the same boundary protocol. Scope creation is inert if a Go caller supplied no authority. A resource-producing call then refuses.
* Nested managed helpers create children. Sibling private lists never share a sequence window. Admission checks the ancestry of the actual context. The VM passes the traversal context to creation and each read. FQL body calls have execution authority. Nested VM guards are tracked structurally and unwind from the inside out.
* [VM guard](experiments/testdata/scopes/pkg/vm/guard.go) intervals are built once by pairing structured ITER and CLOSE instructions by register and nesting. A stack entry also records frame depth. Install it before calling the producer. On failed creation pop immediately. On direct close pop the matching guard. On catch discard exited intervals before the continuation runs. Frame exits, tail replacements and final VM cleanup cover abandoned guards. This is a bounded experiment for compiler-generated control flow, without a general verifier for arbitrary jumps or escaping iterators.
* The embedded boundary is never used for a second operation. Before settlement clear the iterator, value, key and scope pointer in the wrapper. Pop and zero the stack entry. The one-shot boundary may remain reachable via a retained context. It cannot reopen, and the expired root drops its account. Context parents keep their ordinary Go retention behavior. Check the [retention probes](qualification.md#counterexamples).
* `REVERSE` starts a construction scope before `New`. A staged grant is the one designated backing. Scratch stays private. Promotion occurs after the last successful append. A failed promotion or partial population leaves the backing on the private list. An independently published row or early visible mutation already has wider custody. The consumer never guesses which resources escaped.

## Remaining trade-off

Empty private boundaries still register with the parent, seal, check their list and deregister. A scope created only after `Iterate` has returned would miss initialization and a discarded empty scope would break later lazy reads. Reusing a context reachable by a producer would revive stale authority. Reusing a guard stack slot is safe here because neither the context nor a grant refers to that slot.

The smallest defensible implementation measured here uses the inline tail plus embedded VM state and separate generic scopes. It still has recurring cost. Other exact representations could still be cheaper.
