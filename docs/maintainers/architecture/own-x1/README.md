# OWN.X1: clean-sheet research on memory and resource ownership

> **Status: research.** Nothing in this directory changes Ferret's runtime,
> public contracts or language. It records an investigation and makes
> recommendations. Every decision remains with the maintainers.

The question: if Ferret's ownership and resource lifecycle were designed from
scratch today, what would be the simplest, safest and fastest architecture?

## The answer in brief

Ferret does not need an ownership system. Go's collector manages every value.
What needs managing is the release of external resources, and for that one
structure is enough: **a cleanup list per execution, filled where a resource is
acquired and emptied after the result is materialized**.

The independent assessment found:

- **The fact "this must be released" exists in one place: the code that
  acquired the resource.** Inferring it later from values is wrong in both
  directions. On the baseline it leaks whenever a resource is stored in a
  container, and it closes values that the host only lent.
- **The baseline's tracking has no effect on when anything is released.**
  Everything it tracks is released when the run ends. Its per-frame and
  per-alias bookkeeping only decides whether a resource is released at all,
  and it loses some.
- **Nothing sound can release earlier on its own.** A result is encoded after
  the run, and values may read from their resource while being encoded.
  Releasing early is therefore always an explicit request.
- **A prototype of the cleanup list is smaller, faster and more correct** than
  the baseline. The numbers are in the table below.
- **The price is one line in every function that acquires a resource**, and a
  transition for modules that today rely on the runtime to guess.
- **The transition can be gradual.** A build that keeps the old inference as
  a fallback (`PT`) passes 112 of the 149 scenario runs with modules that do
  not register and 132 with modules that do. While inference is on it still
  closes values the host only lent.

| | Baseline | Run-level set, same inference (`P1`) | Cleanup list (`P2`) |
| --- | --- | --- | --- |
| Cleanup scenarios clean, of 149 | 81 to 83 | 104 | 147 |
| The same in debugging sessions, of 83 | 49 | 60 | 81 |
| Resource-free workloads, time | reference | 8% less (geometric mean of 20; 4% to 15%) | 9% less (3% to 16%) |
| Programs of a few instructions, low-level API, time | reference | 5% to 11% less | 0% to 11% less |
| Ferret's own benchmarks, 290 of them, time | reference | 6.9% less | 7.2% less |
| Heap kept by a pooled VM after one run with 100,000 resources | 18.6 MB | 7.1 MB | none |
| Release order over 200 identical runs | varies | fixed | fixed |
| Ferret's own tests failing | 0 | 3 | 38 |

The last row is the cost of the transition, not a defect count. 36 of the 38
are tests whose fixtures return a resource and expect the runtime to find it:
they pass again on the transition build, which keeps the two mechanisms that
find closers. White-box tests of internals that a prototype deletes were
removed with them and are not counted.

Two things about these numbers should be known before they are used:

- **Most of the speed comes from removing the baseline's tracking**, which
  `P1` does as well. The cleanup list is not what makes `P2` fast; it is what
  makes it correct at no extra cost.
- **The first version of the prototype was wrong in two ways that the
  experiments built for it did not detect.** Debugging sessions ran without a
  cleanup list, and programs of about 100 ns were about a fifth slower than
  the baseline. Ferret's own tests and benchmarks found both. Both were fixed
  and everything was measured again; the record is in
  [counterexamples.md](counterexamples.md#defects-found-in-the-prototype).

The full argument is in [recommendation.md](recommendation.md). What is known
to be weak is in [counterexamples.md](counterexamples.md).

## Documents

Read in this order.

| Document | Content |
| --- | --- |
| [baseline.md](baseline.md) | The revision studied, and how a query runs in it |
| [problem.md](problem.md) | What actually needs managing, with source evidence |
| [invariants.md](invariants.md) | Lifetime rules, how each is enforced, and where enforcement stops |
| [prior-art.md](prior-art.md) | How other runtimes do it, from primary sources |
| [alternatives.md](alternatives.md) | Eight candidate architectures compared |
| [experiments.md](experiments.md) | Prototypes, the cleanup matrix, benchmarks, and how to reproduce them |
| [recommendation.md](recommendation.md) | The proposed model, in detail |
| [counterexamples.md](counterexamples.md) | Attempts to break the proposal |

The comparison with the contemporary implementation, the migration analysis
and the list of decisions for the maintainers are added by later commits.

[experiments/](experiments) holds the source of every experiment, the prototype
patches and the raw results.

## Method

### Two phases, separate commits

The investigation was required to reach its conclusions before looking at
Ferret's current ownership implementation or at any earlier research on the
subject.

1. **Independent assessment.** Everything from `baseline.md` to
   `counterexamples.md` was written from a historical revision and committed
   and pushed first.
2. **Comparison.** Only then is the contemporary implementation read and
   measured, and the comparison, migration and decision documents written.

After the first commit the eight assessment documents are append-only.
Additions are marked "Post-comparison". This index is the exception: it is
updated as documents are added. `git log` on this directory shows the order.

### The baseline revision

| | |
| --- | --- |
| Revision | `e11ab2346763e0e873b0bea35af2b45122571aee` (2026-12-04, `v2.0.0-alpha.64-10`) |
| Why | It is the parent of the first commit of the current ownership work on `main`. It contains no comprehensive lifecycle management, and it is the API that the `contrib` modules are written against |
| What it does have | A deliberately narrow tracking layer from March 2026, treated here as one more existing decision to question |

### What was not read

Before the first commit: no content from any revision after the baseline.

At no point: earlier ownership research documents, their evidence directories,
related branches and worktrees, pull request and issue discussions, commit
message bodies of the ownership series, and notes from earlier sessions.

### What was seen anyway

Independence was a procedure, not isolation. This is what leaked through:

- Finding the baseline meant listing commits on `main`. The **subjects** of the
  ownership commits and the **paths** they touch were visible, including words
  such as "ledger", "acquisition", "call context" and "operation-local". No
  content was read. Two of these words also occur here, and a reader should
  know it: the experiment harness calls its test recorder a ledger, meaning a
  list of open and close events, and the proposal speaks of acquisition.
- Branch names and a worktree directory name that refer to earlier research
  appeared in `git` listings, as did the file names of earlier research
  documents.
- The name of the working directory assigned to this session hints at the
  current work: it contains the words "factory", "revocation" and "error".
- Maintainer documentation at the baseline revision was read, as part of the
  baseline.
- Older trees were read for history: early v2 before any tracking, and the v1
  branch.
- The `contrib` repository was read as evidence of how real modules hold
  resources against the baseline API. Nothing in it was changed.

### Evidence standards

- A statement about behaviour is backed by a scenario that was run, or is
  labelled as reasoning.
- Benchmarks compare builds in interleaved rounds. The baseline is measured
  twice in every round, and the difference between its two series is reported
  as the noise floor.
- Unfavourable results are reported next to favourable ones:
  [experiments.md](experiments.md#failed-and-unfavourable-results).

## Reproducing

All experiments are driven by one Go program:

```bash
cd docs/maintainers/architecture/own-x1/experiments
```

```bash
go run ./cmd/ownx1 -work "$HOME/own-x1-work" setup
```

```bash
go run ./cmd/ownx1 -work "$HOME/own-x1-work" matrix
```

`-work` names a scratch directory outside the repository. The program exports
the baseline revision there, applies the prototype patches and builds each
variant. The remaining commands are listed in
[experiments.md](experiments.md#reproducing).

The experiments are a separate Go module. They are not part of Ferret's build,
tests or lint.

## Restrictions observed

- No production code, public contract or language semantics were changed.
  Prototypes exist only as patches, applied to exported copies of the baseline.
- No existing research document was read or modified.
- No dependency was added to Ferret.
- No hosted benchmark run was requested: no benchmark label, no manual
  dispatch. Pushing the branch and opening the pull request start the
  repository's ordinary build checks, which cannot be avoided when publishing.
