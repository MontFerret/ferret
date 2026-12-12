# Comparison after the independent commit

## Revisions

| Role | Git object | Selection |
| --- | --- | --- |
| Historical | `5f387ebcfc956840d42a146f7a55f49766e809ff` | Parent of first frame resource tracking |
| Frozen assessment | `ab26af8545642ef1f7537d88f9c6423335b19d8c` | First OWN.X1 commit, before contemporary source inspection |
| Main | `6c656a22056df37da4103596ba31510b4801c0f6` | Published default branch at selection |
| Feature | `8a328d479cdc6884420767fca009d9ba7d6b99c0` | Published `feat/ownership-2.7i-fault-isolated-teardown`, separately requested |
| Common base | `7ddea06439c4110e5ae54be0cfb09849d267fc7b` | Merge base of the two contemporary heads |

The comparison uses committed code and tests. It excludes previous research, proposals, PR discussions and working-tree edits. Main moved one commit from the common base and the feature branch moved twelve. The [source trace](compare/trace.md) maps each subsystem and gives line references. [Experiments](experiments.md) includes the commands and complete data.

## Main

March's lazy public rows are gone. The native engine now delivers encoded content and terminal status. The raw VM still delivers a live value and a closer. Even with an after-hook error, a successful VM return can need encoding. The debugger may retain values while stopped. Universal output delegates consumption and close to native output (`uapi/output.go:9–31`). A resource can need to survive a callback, a frame or a stop without needing to survive public delivery.

The raw VM distinguishes produced values from borrowed inputs, counts direct aliases, defers discarded closers and relinquishes claims on container insertion. The engine can adopt closers again while encoding. Storage discovery skips opaque or lazy edges. This is a mixture of reference bookkeeping, delayed release and partial discovery. Its behavior depends on both the construction path and the consumer.

| Same live pointer, different path | Raw result close | Eager native output |
| --- | --- | --- |
| Direct parameter | 0 | 1 before delivery |
| Parameter through native identity | 1 | Not measured |
| Direct native creation | 1 | 1 before delivery |
| Fresh handle in a caller-built graph | 0 | 1 in the repeated-array case |
| Fresh handle passed to a graph-building FQL function | 1 | Not measured |
| Fresh handle placed in an unused array, answer 7 | Not measured | 0, even after engine close |

Counts are release attempts. The raw graph uses a map and array with two paths and an echo. The public array test marshals the same value twice. The fixtures are analogous, not identical. The unused-array case asserts one factory call. These observations establish no universal intent to transfer ownership. They do rule out a shape-independent automatic guarantee today. [Main observations](compare/raw/main-probes.txt)

## Feature

[Feature observations](compare/raw/feature-probes.txt) show the same alias counts. Both heads now close the tested streams on event, EOF and read failure. Both close a failing loop cursor by run exit. The feature preserved both causes when the second Next and release failed. Main preserved the read failure alone. Keep the feature's isolation of releases and diagnostic delivery. Requiring the host to rebuild that machinery would make local-only ownership a regression.

The caught LIMIT case still jumps past CLOSE on both heads. Without LIMIT, close occurs during execution. With LIMIT, the VM rescues the cursor at raw result close. This is a real improvement over March, but the resource can remain open through unrelated work. The answer has no cursor dependency. All three current optimization levels agree.

The feature also creates distinct attempt contexts to avoid late diagnostics contaminating another call. An extra nine allocations in 128 otherwise ordinary host calls merits investigation. It is an observed cost of the feature delta. Reusing a publicly retainable object would need to preserve attribution across time. Comparing only to March would conflate these costs with a different optimizer, cancellation model, VM, return API and callback ABI.

## Revisions to the initial assessment

1. **Keep local cleanup as the default, allow explicit handoff.** The March assessment deferred R. Contemporary native and debug tests establish a real need for live resources through encoding. Raw results need them through explicit close. A narrow opt-in run owner now has a concrete use within Ferret. Arbitrary heap-value ownership still lacks one.
2. **Keep useful existing machinery.** Use explicit SDK factories, existing acquisition identity and revocation, private operations and isolated cleanup. Their presence in the source does not make them active on ordinary FQL dispatch. The [staged test](experiments.md#what-the-existing-explicit-path-costs-in-isolation) verifies the distinction and the cost of sharing capacity.
3. **Refine repeat behavior.** A repeat claim on the same canonical acquisition by the same owner can be idempotent. Reject a fresh factory trying to return an already-owned acquisition. Keep raw repeat Close returning nil and public repeat Close returning its recorded cleanup outcome. Do not impose one repeat policy across APIs.
4. **Narrow the compiler proposal.** The measured caught jump supports correct exit handling, not a new bytecode format by itself. First test explicit cleanup targets and scoped VM unwind against the counterexamples. Introduce metadata only if those cannot distinguish exited traversals.
5. **Reject a wholesale replacement.** The current implementation is stronger than a simple application bracket for diagnostics, eager conversion, independent sessions and cancellation. The [proposal](recommendation.md) replaces the inference of authority, retaining those behaviors. An integrated win on time or space is unproven.
