# Reviewing changes

## Author self-review

After implementation and initial validation, review the complete candidate diff,
including new files and generated artifacts. Use the [change routing guide](docs/maintainers/architecture/overview.md#change-routing)
to identify the owner and the guides that apply. Use the checks below that
address risks introduced by the change.

- Check that the diff satisfies the request and that each change has a reason
  within scope. Look for unrelated refactors, debugging artifacts, and
  unnecessary changes to interfaces or file and package boundaries.
- Check the owning layer, dependency direction, and contracts between layers.
  Keep semantics in their owner and verify public and FQL compatibility against
  the [engineering principles](docs/maintainers/engineering/principles.md).
- Look for avoidable complexity, duplicated logic, misleading names or comments,
  dead paths, and misplaced helpers. Use the [Go code style guide](docs/maintainers/engineering/code-style.md)
  for handwritten Go.
- Check that tests exercise the intended behavior at the owning layer. Look for
  meaningful positive, negative, boundary, error, cleanup, and cancellation cases
  as applicable. Check assertions for strength and brittleness. Confirm that
  affected repository and public docs match the candidate.
- For material behavior or evaluator changes, derive expected results from the
  approved contract. Check changes to assertions and golden outputs against that
  contract. For a deleted assertion, new skip or exclusion, identify the regression
  it previously detected and the remaining executable coverage or owning issue.
  Follow the [independent verification workflow](docs/maintainers/engineering/core-testing-specification.md#7-independent-verification-workflow).

## Checks by change

- **Docs only**. Verify links, anchors, referenced paths, and changed examples
  against current sources. Check whether related contributor or public guidance
  also needs an update. Follow the
  [docs-only workflow](docs/maintainers/engineering/workflow.md#documentation-only-changes).
- **Localized bug**. Prefer a regression test that fails on the prior behavior.
  Trace the affected callers, nearby edge cases, and error propagation.
- **Parser or diagnostics**. Check grammar ownership, recovery, spans,
  diagnostic ordering and limits, and affected formatter or compiler consumers.
  Follow the
  [generation workflow](docs/maintainers/engineering/workflow.md#parser-generation)
  when inputs change.
- **Compiler or optimizer**. Check source semantics, lowering, bytecode
  invariants, VM agreement, and equivalence across affected optimization levels.
  Keep compile-time evaluation within the owning runtime contracts.
- **VM, runtime, lifecycle, values, or host bounds**. Trace ownership and
  aliasing, acquisition and rollback, cleanup on failure and cancellation,
  context and error propagation, concurrency and reuse, and any affected
  resource or host limits. Check value semantics across consumers.
- **Public API**. Check necessary exports, signatures and contracts, option
  validation, error behavior, compatibility, and downstream adapters or
  documentation. Confirm public contract coverage.
- **Standard library**. Check affected FQL behavior, error attribution,
  cancellation, mutation and ownership against the
  [shared contracts](docs/maintainers/stdlib/README.md) and the relevant category
  guide. Exercise the behavior through FQL where practical.
- **Generated output**. Trace generated changes to their inputs and review both.
- **Performance**. For significant changes, check repeated work, allocations,
  materialization, and synchronization as applicable. Compare equivalent
  baseline and candidate runs under the
  [benchmark policy](docs/maintainers/engineering/testing.md#significant-changes-and-benchmarks).

## Independent review for material changes

Use a fresh independent review when a change carries material contract,
compatibility, security, lifecycle, or performance risk, or when material
uncertainty remains after the author's checks. The reviewer starts from the
candidate and its complete diff. Provide the scope, intended contracts, and
validation evidence so the reviewer can verify them against the owning sources.
For formal independent review, record the candidate revision and the base
revision that supplies the review policy. If the candidate is uncommitted,
identify the working-tree diff and the revision it is based on.

## Findings and evidence

Fix material findings within the requested scope and rerun validation they
invalidate. Carry forward earlier findings and their dispositions when reviewing
a revised candidate. Reinspect the complete diff and revisit previous checks
where the new changes affect their conclusions. After about three rounds,
reassess remaining findings, scope, and the evidence needed to reach a decision.
Keep unresolved findings open and report the decision or dependency they need.

Record the scope, candidate revision or working-tree basis, what was checked,
material findings and their disposition, and exact commands and outcomes.
State explicitly if there were no material findings or no checks ran. Record
passes and failures for checks that executed, empty test selections, compile-only
results, and checks that were skipped or blocked. Explain omissions. For
benchmarks that ran, include the comparison basis and summarized deltas.
