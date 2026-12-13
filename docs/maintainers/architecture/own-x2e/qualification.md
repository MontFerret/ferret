# Qualification and assertion map

Scope is one experimental return protocol in disposable B0-derived exports. [Commands and pins](experiments/README.md) identify all inputs. Replays ran locally on Darwin/arm64. The frozen inputs are independent drafts. Neither is the production contract.

## Feasibility gate

The original [alias control](experiments/testdata/reference/own_x2e_alias_test.go) uses a single four-row cursor with a non-idempotent physical action. Every row below ran eagerly and with an open on first read. The criterion is one open, no close during a loan, one close before root disposal and no second close.

| Wrapper | Expected rows | F-S3 | Scopes off | X2e unchanged | X2e amended |
| --- | --- | --- | --- | --- | --- |
| Borrow before return | borrower 1, outer 2 and 3 | Pass | Late | Borrower closed it | Pass |
| Borrow during use | outer 1, borrower 2, outer 3 | Pass | Late | Spent offer refused | Pass |
| Opaque forward | outer 1 and 2 | Pass | Late | Late | Pass |

[F-S3](experiments/evidence/F-s3-TestX2eSettlementRight.txt) exited 0. [Off](experiments/evidence/F-off-TestX2eSettlementRight.txt) exited 1 with all six correct row sequences and missed deadlines. The first [unchanged X2e run](experiments/evidence/unchanged.txt) preceded adaptation. [Final unchanged](experiments/evidence/unchanged-final.txt) repeats both failures of each kind. No build error or timeout counted. [HiddenPair](experiments/evidence/hidden.txt) is a witness, excluded from positive counts. Its fresh case reproduces a missed deadline.

[Adaptation](experiments/controls.go) changes the producer and two wrapper cooperation points. It retains the same physical cursor, row assertions and deadlines. The amended examples permit a bounded conditional cost comparison, never a pass on the original contract.

## Twelve review cases

The [seven frozen groups](experiments/testdata/reference/own_x2d_review_test.go) reproduced all [twelve behavioral failures](experiments/evidence/F-s3-TestReview.txt) with F-S3 under the race detector. The candidate ports assertions through [the generator](experiments/controls.go) and [promotion tests](experiments/testdata/candidate/pkg/x2e/qual/private_test.go). All twelve pass in the [focused run](experiments/evidence/focus.txt) and [race repetitions](experiments/evidence/race.txt).

| TestReview suffix | Cases | F-S3 observation | Required X2e observation |
| --- | --- | --- | --- |
| NestedTerminalOrder | abort, handoff, enclosing-end | Parent released first | Child can use parent. Child and scratch drain before parent even when all offers remain pending. Handoff checks before result close. |
| RecoveredInitialization | ForEach, Reverse | One live resource, active scope, next open refused | Recover in Go. No live private resource, stale admission denied and next independent open succeeds at limit one. |
| ReleaseDuringDependentFactory | blocked factory | Parent unusable | Busy refusal before any physical attempt. The resumed factory successfully uses its parent. |
| RetainedGrantAfterHandoff | raw result | Producer disabled result | Old authority expired. A fresh conversion context also cannot release the old grant. Result stays readable. |
| CancelledPromotion | publish, commit | Both succeeded | Both refuse cancellation, then drain only unpromoted backing. Prior publication survives. |
| EngineOutput | acquired, borrowed | Two and one attempts | JSON `1` with one and zero attempts respectively at collection and after close. |
| MixedConversion | value then contextual | Two attempts accepted | Shared one-shot refusal. Astra's reverse-direction controls cover error and panic too. |

Only the first two groups are the established in-scope X2d defects. The next three evaluate stronger rules. The last two use Astra's inherited result and output paths. No full engine output migration was attempted.

## Focused execution

The [ordinary run](experiments/evidence/focus.txt) passed 38 top-level tests, 121 named pass events including parents. The [race run](experiments/evidence/race.txt) passed 36 top-level tests three times. It excludes the separate ambiguity witness and the two memory controls. A [clean regeneration](experiments/evidence/clean-race.txt) matched the X2e and analysis tool trees byte for byte and passed all 38 under the race detector, including retention and churn. No hangs or race reports. Initial [amended aliases](experiments/evidence/first-adapted.txt), [composition](experiments/evidence/composition-first.txt) and [VM](experiments/evidence/initial-vm.txt) runs are retained separately. The [replay](experiments/README.md#qualification) lists commands including timeouts.

| Evidence | Assertion and limit |
| --- | --- |
| [Custody, producer interval, reads and escape](experiments/testdata/candidate/pkg/x2e/qual/composition_test.go) | ForEachIter borrows even a pending offer. Wrong root, wrong purpose, stale and duplicate receipts fail without disturbing the winner. Failed initialization and forwarding leave no charge. The escaping row remains usable after traversal until result close. |
| [Loans and release faults](experiments/testdata/candidate/pkg/x2e/qual/loans_test.go) | A closable self-iterator remains usable after COUNT, ForEach and VM LIMIT. A root publication between return and the first lazy read survives. A failing and a panicking action do not stop the third release or cause retries. |
| [Construction](experiments/testdata/candidate/pkg/x2e/qual/destination_test.go) | Independent physical starts, peak, release order, attempts and mutation counts. Partial initialization, duplicate backing, read, append, visibility, cancellation and panic paths. Verify before and after disposal. |
| [Structural exit](experiments/testdata/candidate/pkg/xqualification/execution_test.go) | None, Basic and Full, each with normal, LIMIT, caught, nested, error, cancel, panic and lazy exits. The outer traversal continues through both rows after inner failure. Child is already closed at CHECKX. LIMIT permits one read and at most one lookahead. |
| [Inherited checks](experiments/inherit.go) | Keep Astra ownership, indirect getter, embedding and tail-call tests. Reuse the same-run, reuse, lease, conversion and conversion-barrier cases from its VM suite. Adapt the retained-iterator producers to declare and embed the offer. |
| CX03, CX04 and CX10 | Missing, canceled, expired and exhausted authority, refused transfer and competing copies. Controlled handoff and disposal join failed-commit rollback, early release and private cleanup. PrivateBarrierProgress admits independent root work during blocked cleanup. |
| PhysicalPeak, CX11 and LiveChurn | Physical and ledger peaks agree at 0, 1, 16 and 128. Positive and parent controls retained about 8 MiB each. Saved execution, child and grant handles did not retain the payload. At live widths 1 and 8, one million releases per width ended with zero pending, peak equal to width. These are bounded observations. |

The old A-B4 VM guard clock and public-engine fixtures relied on a consumer-provided context. They are outside the inherited test slice. The new structural matrix and the specific JSON engine check cover selected observations. The A-B4 traversal matrix, unrelated rows, destination rollback and publication examples are replaced by the producer fixtures above. No equivalence claim for the full historical suites.

## Compatibility and consumer regressions

The [compiled export inventory](experiments/evidence/api.txt) covers both value and pointer method sets on Astra’s eight surfaces (module root, pkg/runtime, pkg/sdk, pkg/module, pkg/vm, pkg/engine, pkg/encoding and uapi). Alpha.64 and B0 had identical hashes for 1,733 entries. X2e had 1,763, with 33 added entries including aliases and methods. The only removals were `vm.Result.AdoptValue`, `vm.Result.AdoptCloser` and `vm.Materialized.Closers`. The [replacement obligations](contract.md#raw-result-obligations) still require author action.

* Runtime adds Grant with Publish and Release.
* SDK adds Grant with those methods, Offer, Custody, Private, Destination, Published, Acquire, AcquireGrant, NewGrant, Transfer, Scope, Standalone, Declare, Forward, Lend, ReadContext, ErrExpiredAuthority, ErrInvalidGrant, ErrMissingAuthority, ErrResourceBusy and ErrResourceLimit.
* VM adds MaterializeContext, TransferToResult and WithResourceLimit.

The external ordinary program passed against all three inventories. The [author program](experiments/testdata/author_test.go), ordinary program and catalog passed [three race repetitions](experiments/evidence/partner.txt) on X2e. The [initial build](experiments/evidence/compile-initial.txt) had an unused import after removing a helper. An [initial author build](experiments/evidence/api-initial.txt) had a fixture name collision with the source package. Both were fixed before counting results.

The same [consumer selection](experiments/README.md#qualification) yielded the following [failure inventory](experiments/evidence/regressions.txt). Counts exclude three deliberate failing child events from passing spec harness controls per build. A failed top-level test and its failing subtests can represent the same behavior. Leaves count terminal failing names only.

| Build | Package pass / fail / skip | Failed top-level | Failed leaves | Exit |
| --- | --- | ---: | ---: | ---: |
| B0 | 43 / 0 / 4 | 0 | 0 | 0 |
| A-B1s | 40 / 3 / 4 | 74 | 194 | 1 |
| A-B4 | 32 / 11 / 4 | 108 | 416 | 1 |
| F-S3 | 34 / 9 / 4 | 47 | 314 | 1 |
| X2e | 36 / 7 / 4 | 95 | 390 | 1 |

All X2e failing leaf names also failed on A-B4 except the six integration context-identity cases shared with A-B1s and F-S3. Shared names do not prove identical causes. The inventory labels are triage hints. X2e has 135 consumer, 67 destination, 79 output, 64 VM, 22 FQL, 12 debug, 4 stream, 6 context and one unpaired failure. These include expectations of implicit closer discovery, register alias tracking, automatic disposal of undeclared iterators and failed destinations, and unchanged context identity. The unpaired case, TestIteratorCreationOwnsCancellation, uses hand-authored bytecode rejected before cancellation. These failures remain open. The [earlier run](experiments/evidence/regressions-before.txt) produced the same inventory.

* X2e starts with the [Astra migration](https://github.com/MontFerret/ferret/blob/19b37765288d1c1074fefa0de7c48fa5eb4af083/docs/maintainers/architecture/own-x2d/experiments/migration.go). Adoption calls in VM, session, spec and integration fixtures become explicit grants. Materializer counts check individually admitted duties. A refused offer stays with the producer. Tail results check published duties. Session output fixtures register descendants explicitly. These edits give up coverage of legacy inference.
* The [producer adaptations](https://github.com/MontFerret/ferret/blob/19b37765288d1c1074fefa0de7c48fa5eb4af083/docs/maintainers/architecture/own-x2d/experiments/producers.go) register spec control resources at production. Only the scoped A-B4 build adapts the stock iterator identity check to cancellation semantics and operation identity. X2e retains the six failures and tests actual request semantics separately.
* F-S3 inherits the stripped build's [49 omitted functions](https://github.com/MontFerret/ferret/blob/c99aed82dd381b7eff5e60748b81e2ffeb4a19e9/docs/maintainers/architecture/own-x2d/experiments/MANIFEST.md#not-run-on-b3-and-b4). Its historical 48 failing top-level tests cover a different package selection. No ranking by counts is valid.

## Review and disposition

One independent read-only review covered the uncommitted generator, generated A-B1s to X2e diff, structural guards, packet ports, settlement rights, aliases, unwind and assertion changes. Policy and branch base were `6c656a22056df37da4103596ba31510b4801c0f6`. The final reviewed Go source digest is `b8cd734e310db0c8cfc88de456e66baaa719ded94ea17ad06db6f8a70540e5e2`, excluding cmd and benchmark sources. From experiments, reproduce it with `find . -type f -name '*.go' ! -path './testdata/bench/*' ! -path './cmd/*' | LC_ALL=C sort | xargs shasum -a 256 | shasum -a 256`. The reviewer inspected source and logs. Timing analysis was outside that review.

* [Before](experiments/evidence/projection-before.txt), read projection could drop a masked, expired or foreign request lineage. A forwarder could lose caller cancellation before wrapping or at commit. [After](experiments/evidence/projection-after.txt), admission checks both managed chains and holds the request through rollback or commit. Forwarding preserves the caller.
* Follow-up found a [masked nested open](experiments/evidence/masked-before.txt) inside the forwarding callback. Carrying the request in the projected callback context prevented the wrong factory from starting. The [race rerun](experiments/evidence/masked-after.txt) and review confirmed the fix. See [the regression tests](experiments/testdata/candidate/pkg/x2e/qual/projection_test.go).
* Restored the physical deadline immediately after JSON collection as well as after output close. Strengthened declared LIMIT read counts. The same reviewer confirmed these dispositions. These were implementation and assertion corrections within one design.

Research tools passed `go test ./...` and `go vet ./...`. Only the analyzer has unit tests in that module. The generator and driver were also exercised directly. Focused vet passed for lifetime, qualification, runtime, SDK, collections and engine. VM vet failed on the same four debugpoint lock copies in [B0](experiments/evidence/vet-b0.txt) and [X2e](experiments/evidence/vet-vm.txt).

The prototype covers supported compiler-generated regions, the shared scanning path and REVERSE. Other consumers including SDK decoding, general output migration, streams, debugger behavior, arbitrary bytecode, downstream migrations, production defaults and platform qualification remain outside the experiment. Custom-context reentrancy and caller obligations are described in [the contract](contract.md). No root production change or user-facing documentation update is proposed.

Final author review checked the complete added tree against the [repository review guide](../../../../REVIEW.md), including the frozen inputs, generated changes and evidence. The two packet sources matched with `cmp`. The sample reader now explicitly rejects a repeated arm even if the second occurrence contains no rows. Its test passed and replaying the recorded samples reproduced the summary byte for byte. `gofmt -l .` in the module, link and anchor checks, `git diff --check` and `git diff --cached --check` were clean. No additional production or platform suites were run.
