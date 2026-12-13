# Qualification record

The [replay guide](experiments/README.md) gives exact commands. Results are local, on the pinned pre-December baseline. No hosted qualification, production beta or provider fleet is represented.

## Released API

[Compiled exports and external author tests](experiments/evidence/api.txt) pass. The alpha.64 oracle and B0 have the same fingerprint across 1,733 entries. B4 has 1,758. The three absent entries are exactly `Result.AdoptValue`, `Result.AdoptCloser` and `Materialized.Closers`. There are 28 additions counting aliases and method-set entries. This comparison covers the module root, runtime, SDK, module, VM, engine, encoding and uapi. It compares exported types, fields, functions and methods on values and pointers. Binary and behavioral compatibility require separate checks.

The separate [author module](experiments/testdata/partner) builds against the released oracle and B0 for ordinary registration and against B4 for both ordinary and acquiring code. Fixed and variadic bindings execute through the engine. The unknown catalog contract is declared entirely outside Ferret. Its callback reaches a normal `KeyReadable.Get` through a derived context and publishes a release independent of its scalar return. The [external race run](experiments/evidence/partner.txt) passes three repetitions.

## Counterexamples

The numbers follow [Fable's matrix](https://github.com/MontFerret/ferret/blob/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c/counterexamples.md) and incorporate the stronger [Astra settlement requirements](https://github.com/MontFerret/ferret/blob/28b435d20e949083ca788b8cbdfd6c7b8ae15e5c/docs/maintainers/architecture/own-x2c/qualification.md). These are integrated reproductions. See [owner](experiments/testdata/tests/pkg/xqualification/owners_test.go), [VM](experiments/testdata/tests/pkg/xqualification/vm_test.go), [indirect](experiments/testdata/tests/pkg/xqualification/indirect_test.go), [traversal](experiments/testdata/tests/pkg/xqualification/traversal_test.go) and [embedding](experiments/testdata/tests/pkg/xqualification/embedding_test.go) checks.

| CX | Checked outcome |
| --- | --- |
| 01–02 | Use a saved context in the next callback, reach the same limit, then refuse before opening during a subsequent run on that VM. The first result outlives VM close. |
| 03 | No owner refuses. An enclosing private cancellation blocks a grandchild through `WithoutCancel`. The live root remains usable. Root cancellation also blocks admission. Check ordinary values, Done, Err and cause separately. |
| 04 | A pending factory consumes the only slot. A nested getter sees limit refusal, FQL catches it, and its open counter stays zero. Race two claimants for the same grant 100 times and require one winner. |
| 05–06 | A borrowed application view survives result close. Seven consumers × eight cursor cases cover fresh, lazy, arbitrary loan, self, alias, creation error, read error and panic. Require precise physical state before and after disposal. |
| 07 | Publish a private grant before a visible setter mutation. A subsequent error or panic preserves the stored view until disposal. |
| 08 | Two independently disposable results hold separate leases against one backend. Closing either first leaves the other usable. |
| 09 | A run with no account hands off a limit of one. First conversion acquisition succeeds after VM reuse and close. Second admission refuses. Success, error, cancellation, panic, duplicate, expired and direct transfer paths check custody, expiry and one-shot use. |
| 10 | Deterministic `testing/synctest` waits and explicit channels block factory then rollback, early release, and private cleanup during both handoff and disposal. Admission shuts before waiting. The parent stays live through the last blocked action. Result conversion independently waits through late rollback. |
| 11 | Weak references distinguish an expired authority retaining a Go parent from one retaining a release closure. [Five retention repetitions](experiments/evidence/retention.txt) and the [actual VM guard](experiments/testdata/tests/pkg/xqualification/retained_test.go) cover detachment. |
| 12 | External catalog, existing getter and SDK registration need no extra interface or VM dispatch case. |

**F1–F6.** All evaluated consumers use the same exact guard. An unrelated root publication during paused `Iterate` survives, a lazy cursor closes promptly and an independently published row remains usable. Nested cancellation, settlement barriers and non-idempotent alias witnesses cover F2–F4. Failed `REVERSE` reads, partial append, cancellation and panic drain the staged backing and scratch before terminal close. Success retains only the backing. The zero-acquisition conversion test covers F6. These are deliberately cooperating fixtures.

The VM guard clock covers normal completion, bounded reads on a multi-row `LIMIT`, borrowed self, lazy acquisition, caught failure, caught nested failure, uncaught error, cancellation and panic at none, basic and full. The catch continuation sees the exited cursor already closed and the enclosing one live. [Tail-call custody](experiments/testdata/tests/pkg/xqualification/tail_test.go) and getter recovery also run at all three levels. Public engine tests exercise encoding a lazy cursor, collection, disposal and an encoder panic with an explicitly published duty.

## Existing regression suites

| Build | Packages pass / fail / skip | Test events pass / fail / skip | Failing leaves | Focus / race |
| --- | ---: | ---: | ---: | --- |
| B0 | 43 / 0 / 4 | 12436 / 0 / 18 | 0 | Baseline |
| B1 | 42 / 1 / 4 | 12429 / 7 / 18 | 6 | Diagnostic |
| B2 | 32 / 11 / 4 | 12130 / 306 / 18 | 273 | Diagnostic |
| B3 | 39 / 4 / 4 | 12306 / 130 / 18 | 113 | Diagnostic |
| B1s | 40 / 3 / 4 | 12211 / 223 / 18 | 194 | Diagnostic |
| S1 | 32 / 11 / 4 | 11965 / 469 / 18 | 416 | [Pass](experiments/evidence/S1-focus.txt) / [pass](experiments/evidence/S1-race.txt) |
| S2 | 32 / 11 / 4 | 11965 / 469 / 18 | 416 | [Pass](experiments/evidence/S2-focus.txt) / [pass](experiments/evidence/S2-race.txt) |
| B4 | 32 / 11 / 4 | 11965 / 469 / 18 | 416 | [Pass](experiments/evidence/B4-focus.txt) / [pass](experiments/evidence/B4-race.txt) |

Only B0 exited zero for the existing suite. Test events include parents. Leaf counts exclude failed ancestors. Three deliberately emitted `unexpected panic` failure events in the passing `test/spec` harness are recorded separately for every build. Race runs repeated the focused tests three times excluding churn and the standalone retention probe. No full-suite race or hosted run. Each scoped functional run passed 23 top-level tests (128 named pass events including subtests).

[The failure manifest](experiments/evidence/regressions.txt) names every failing leaf, affected builds and a sample diagnostic. Its groups identify the path to investigate. For example the SDK Decode assertion at line 287 still expects the unregistered iterator to close. A path label does not establish a unique cause.

| Group | B4 leaves | What remains |
| --- | ---: | --- |
| vm | 64 | Removed register, alias, frame, cell, deferred close and ownership-set assertions plus unregistered native resources. |
| fql | 22 | Hidden COLLECT values, discarded returns and standalone iterators whose old producers never register. |
| consumer | 138 | Runtime, SDK and stdlib fixtures expecting automatic iterator close, old traversal identity or composed errors from unregistered actions. |
| destination | 67 | Unmigrated REVERSE, merge, shuffle and related backing or host-result obligations. |
| codec / output | 22 / 80 | Legacy discovery hooks, implicit stored or yielded children, unregistered cursor actions, custom codecs, error ordering and result adoption. |
| debug | 18 | Debug execution bypasses the ordinary run boundary. Stepping, inspection, cleanup and termination remain open. |
| stream | 4 | Stream-group panic and WAITFOR cancellation miss subscription closes. |
| unpaired | 1 | `TestIteratorCreationOwnsCancellation` returns an iterator from handwritten bytecode without matching CLOSE. The guard rejects it before calling the producer. This is a real unsupported exit. |
| context / control | 0 / 0 | Six caller-identity failures in B1, B2 and B1s. Eight negative harness controls fail in B3. |

## Assertion review and exclusions

No existing test was deleted. [Migration patches](experiments/migration.go) replace removed entry points with explicit duties and preserve the value-only route. The session discovery fixture now checks explicit custody, writer failure, no eager host traversal and release. Its second case uses a standalone owner. The synthetic session output benchmark with 1,024 grants is excluded from timing comparisons. The spec harness no longer installs the old discovery prehook. [Producer edits](experiments/producers.go) restore its wrong-answer controls and replace the opaque caller-identity checks in `TestStdlibCompletesBeforeVMCancellationBoundary` with cancellation channel, error and same-operation checks across Iterate and Next. Both edits are present only where the corresponding protocol exists.

A fresh reviewer inspected the generated B0-to-B4 assertion changes and omissions against the uncommitted OWN.X2d tree based on policy commit `6c656a22056df37da4103596ba31510b4801c0f6`. The reviewed generator and assertion input digest was `9172d5a21b38b90c3f05681348b81a9a360cee206bf489a66aed2fcc14977504` (see [inputs](experiments/README.md#assertion-review)). The initial tail fixture checked stripped tracker internals before later physical assertions. It remains red. A separate per-resource test now checks aliases, discarded grants and a loan. Review also led to the multi-row LIMIT witness, direct transfer refusals, encoder panic, distinct open and rollback errors, close panic diagnostics and both terminal paths for every blocked operation. Rechecks found no remaining material assertion finding within the bounded reviewed scope.

The replay tools pass `go vet ./...`. Generated VM vet reports the same four `debugpoint.Index` lock copies in B0 and B4, in `debug.go`, `debug_bench_test.go`, `debug_frame_inspection_test.go` and `debug_point_resolution_test.go`. No production fix was attempted. Other bytecode shapes, debug boundary, arbitrary asynchronous use, external providers, full factory and codec migration, reporting guarantees and all unselected repository packages remain unqualified.
