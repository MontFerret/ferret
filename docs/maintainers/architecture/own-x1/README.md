# OWN.X1 · Independent memory and resource ownership research

**Ferret needs reliable release at known boundaries. It can leave ordinary value graphs to Go.** A producer knows whether it opened a file or lent a singleton. An iterator consumer knows when it stops reading. A raw result owner knows when inspection ends. No component can deduce all three facts by examining a returned Go value.

The [recommendation](recommendation.md) is to keep cleanup local by default and offer one explicit, bounded execution owner for live acquisitions that need to survive their creator. Transfer those duties together to the raw result. Native execution closes them after encoding, before it delivers detached output. Require an independent provider lease for work that outlives the loan. Preserve the current failure isolation and delivery contracts where they are stronger. **Research only.** No API, runtime, dependency or FQL change is made.

## Findings that changed the answer

- A caught loop error can jump past CLOSE when LIMIT is present. In March the cursor remained open. Both contemporary VMs postpone cleanup to raw result close. The correct boundary is the abandoned traversal.
- On both current heads the same input pointer survives raw result close when returned directly and gets closed when echoed through native code. Native JSON closes the direct input before delivery. A fresh value placed in a discarded array receives zero close attempts. These are [observed paths](comparison.md), and only the provider can establish which were actual loans.
- An unchanged FQL answer and zero outstanding handles at exit concealed 99,968 refused acquisitions in 100,000 caught failures. [Local release](initial/results.md) held peak use to one. A single batch cannot replace shorter lifetimes.
- In March an idle VM retained 8 MiB of discarded data in five trials without any external handle. In a synthetic graph, keeping one entire batch retained 16.85 MB for one needed survivor. Selection kept much less but failed with hidden mutation. Heap retention and release accounting need different tests.
- When a read and its cleanup both failed, main exposed only the read error. The published feature preserved both. On the matched 128 fixed host call workload with no resources it took 8,996.5 versus 7,763.5 ns/op on main, adding 1,152 B and nine allocations. These are [whole-revision measurements](experiments.md), with no integrated speedup claim for this proposal.

## How to read the evidence

| Stage | Material |
| --- | --- |
| Reconstruct the March VM | [Historical baseline](baseline.md), [problem taxonomy](problem.md) and [invariants](invariants.md) |
| Challenge the premise | [Five alternatives](alternatives.md), [external primary sources](prior-art.md) and [test hypotheses](initial/candidates.md) |
| Freeze the independent answer | [Original assessment](initial/assessment.md) and [March results](initial/results.md) at commit `ab26af8545642ef1f7537d88f9c6423335b19d8c` |
| Compare published code | [Pinned revisions and conclusions](comparison.md), [source trace](compare/trace.md), [commands, data and limitations](experiments.md) |
| Decide what to pursue | [Architecture](recommendation.md), [counterexamples](counterexamples.md), [possible migration](migration.md) and [open decisions](decisions.md) |

Start with the historical material to reproduce the independent reasoning. Its lazy public rows and specific close behavior belong to March. Current public output is eager. The second stage uses `origin/main` and the published `feat/ownership-2.7i-fault-isolated-teardown` separately, with their merge base as a control. It changes the initial recommendation on live handoff while preserving the original assessment. All workloads ran locally in disposable archives. Retained scripts, Go test fixtures and raw samples live under `initial/` and `compare/`. Real browser and pool behavior, uncooperative providers, integrated performance and migration compatibility remain unqualified.

## Independence record

The planning environment automatically supplied project history to the coordinator. The first-principles investigator and the author weighing the experimental results each started in a fresh ephemeral session with memories disabled. Each confirmed absence of inherited project history. They received the original brief, an exported historical tree, provenance and style guidance or the resulting historical materials. The snapshot had no Git history. The architecture investigator wrote the candidate set before the comparative prototype runs. Test authors implemented historical probes and models. The coordinator verified ancestry, ran measurements, checked external primary references and assembled this bundle.

Historical code was chosen using file history, including the introduction of tracking in March. The worktree status, branch identifiers, engineering rules and publication workflow were available for logistics. No contemporary ownership implementation, previous ownership report, architectural proposal or related PR discussion was used to derive the independent assessment. No source from another Ferret revision went into the historical tests. The original assessment remains separate from any later comparison. Nothing in this bundle changes a supported contract.
