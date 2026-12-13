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

The research has three parts, written in this order:

1. **An independent assessment**, made from a revision that precedes the
   current ownership work and committed before that work was read.
2. **A comparison** with the contemporary implementation on `main`.
3. **A reconstruction study**, added on request: whether resource management
   could be rebuilt from the pre-initiative revision instead of refactoring
   what `main` has.

### What the independent assessment found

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

### What the comparison found

- **`main` and the independent proposal are the same model.** The December
  work builds a ledger per execution, filled where a resource is acquired and
  drained in reverse order after the result is materialized. It tracks no
  values. The two were arrived at separately.
- **`main` is an intermediate state.** The new mechanism is built and tested,
  and it refuses under the engine. The old tracker still runs every
  execution, with its defects.
- **`main` is slower than the baseline on executions that open nothing.**
  Two sessions gave 1.7% and 1.2% over this research's workloads, and 3.5%
  and 4.7% over Ferret's own benchmarks. Programs under 300 ns that call a
  host function are 9% to 22% slower: `main` allocates one object more for
  each execution of them.
- **`main` is better than the proposal in ten respects.** It fixes a leak
  that this research had not looked for, and its SDK makes two common
  mistakes impossible. The final recommendation adopts five of them.
- **The December contract promises more than the proposal does**: a budget,
  revocation per host call, identity by handle, declared loans and a typed
  call context. No code that needs them was found in Ferret or in `contrib`.
  The specification was not read, so this is a finding about code and not
  about requirements.
- **The comparison found three gaps in the prototype**, all small and all
  closed in a further build, and one defect that no build fixes.

### What the reconstruction study found

- **The revision named for the study, `e11ab234`, is the baseline that this
  research already used.** Every prototype and measurement was built on it.
- **The recommended architecture can be built on it directly, and was.** The
  reconstruction candidate `RC` is two patches of production code against
  it, 604 lines added and 566 removed, and uses nothing from the December
  work.
- **Of the December changes, five small behaviours remain necessary.** The
  ledger and what exists to reach it can be replaced by the cleanup list. The
  new parameter type on every host function, the budget and the permit per
  host call can go, at the price of the guarantees they give.
- **Rebuilding is the better route for the smaller contract and the worse
  one for the December contract.** Which contract Ferret wants is the
  decision that settles the route, and it is cheapest to take before a
  release contains the December interfaces.
- **The cleanup list does not need the baseline.** Carried onto `main`
  (`P2m`), it passes the same scenarios and is 8% to 9% faster than `main`.
  Mechanism and starting revision are separate choices.

All five builds, measured in one session:

| | Baseline | `main` | `P2` | `RC` | `P2m` |
| --- | --- | --- | --- | --- | --- |
| Built on | | | Baseline | Baseline | `main` |
| Cleanup scenarios clean, of 149 | 82 | 88 | 147 | 147 | 147 |
| The same in debugging sessions, of 83 | 49 | 53 | 81 | 82 | 82 |
| Workloads that open nothing, time | reference | 1.3% more | 9.5% less | 9.2% less | 7.8% less |
| Ferret's own benchmarks, time | reference | 4.7% more | 6.2% less | 6.6% less | 3.3% less |
| Heap kept by a pooled VM after one run with 100,000 resources | 18.6 MB | 18.6 MB | none | none | none |
| Release order over 200 identical runs | varies | varies | fixed | fixed | fixed |
| Ferret's own tests failing | 0 | 0 | 38 | 38 | 31, and two packages do not compile |

The two time rows are from the session that measured all five builds. The
benchmark row compares 300 benchmarks for `main`, 265 for `P2` and `RC`, and
223 for `P2m`. The 38 are the cost of the transition, as above. For `P2m`
no test was adapted, and its 31 failures were not classified one by one;
their first messages read the same way.

The full argument is in [recommendation.md](recommendation.md). What is known
to be weak is in [counterexamples.md](counterexamples.md). What the
maintainers have to decide is in [decisions.md](decisions.md).

## Documents

Read in this order.

| Document | Content | Written |
| --- | --- | --- |
| [baseline.md](baseline.md) | The revision studied, and how a query runs in it | Before the comparison |
| [problem.md](problem.md) | What actually needs managing, with source evidence | Before |
| [invariants.md](invariants.md) | Lifetime rules, how each is enforced, and where enforcement stops | Before |
| [prior-art.md](prior-art.md) | How other runtimes do it, from primary sources | Before |
| [alternatives.md](alternatives.md) | Eight candidate architectures compared | Before |
| [experiments.md](experiments.md) | Prototypes, the cleanup matrix, benchmarks, and how to reproduce them | Before; one section appended |
| [recommendation.md](recommendation.md) | The proposed model, in detail, and the final recommendation | Before; one section appended |
| [counterexamples.md](counterexamples.md) | Attempts to break the proposal | Before; one section appended |
| [comparison.md](comparison.md) | `main` beside the proposal: what it contains, measurements, where each is better | After |
| [reconstruction.md](reconstruction.md) | Rebuilding from the pre-initiative revision: the layers, feasibility, which December changes are necessary, and rebuilding against refactoring | After |
| [migration.md](migration.md) | Routes from two mechanisms to one, with steps, costs and risks | After |
| [decisions.md](decisions.md) | What the maintainers have to decide | After |

[experiments/](experiments) holds the source of every experiment, the prototype
patches and the raw results.

## Method

### Separate phases, separate commits

The investigation was required to reach its conclusions before looking at
Ferret's current ownership implementation or at any earlier research on the
subject.

1. **Independent assessment.** Everything from `baseline.md` to
   `counterexamples.md` was written from a historical revision, and committed
   and pushed first, as commit `51931d5d`.
2. **Comparison.** Only then was the contemporary implementation read and
   measured.
3. **Reconstruction study.** Added while the comparison was being made, and
   reported in a document of its own.

After the first commit the eight assessment documents are append-only.
Additions are under a heading "Post-comparison"; `git diff 51931d5d` shows no
removed line in any of them. This index is the exception: it is updated as
documents are added. `git log` on this directory shows the order.

### The revisions

| | Revision | Notes |
| --- | --- | --- |
| Baseline | `e11ab2346763e0e873b0bea35af2b45122571aee` (2026-12-04, `v2.0.0-alpha.64-10`) | The parent of the first commit of the current ownership work on `main`. It contains no comprehensive lifecycle management, and it is the API that the `contrib` modules are written against. It does have a deliberately narrow tracking layer from March 2026, treated here as one more existing decision to question |
| Contemporary | `6c656a22056df37da4103596ba31510b4801c0f6` (2026-12-11, `v2.0.0-alpha.64-20`) | The tip of `main` when it was fetched. The baseline plus nine ownership commits and one unrelated fix |

The request for the reconstruction study named `e11ab234` as the
pre-initiative baseline. It is the revision this research had chosen on its
own, so nothing had to be measured again on a different base.

### What was not read

Before the first commit: no content from any revision after the baseline.

After it: the code, tests and code comments of the contemporary revision,
and nothing else of the ownership work.

At no point: earlier ownership research and specification documents, their
evidence directories, related branches and worktrees, pull request and issue
discussions, commit message bodies of the ownership series, and notes from
earlier sessions. Two of the nine ownership commits contain only such
documents and were not opened. The consequence is that the intent behind the
contemporary implementation is inferred from its code.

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
- Comments in the contemporary code name tasks of a plan ("Task 2.7e" and
  others). They were read as part of the code.

### Evidence standards

- A statement about behaviour is backed by a scenario that was run, or is
  labelled as reasoning.
- Benchmarks compare builds in interleaved rounds. The baseline is measured
  twice in every round, and the difference between its two series is reported
  as the noise floor.
- Unfavourable results are reported next to favourable ones:
  [experiments.md](experiments.md#failed-and-unfavourable-results), and for
  the later phases [counterexamples.md](counterexamples.md#post-comparison)
  and [reconstruction.md](reconstruction.md#incomplete-coverage).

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
the baseline and the contemporary revision there, applies the prototype
patches and builds each variant. The remaining commands are listed in
[experiments.md](experiments.md#reproducing), and those of the later phases
in [experiments.md](experiments.md#post-comparison).

The experiments are a separate Go module. They are not part of Ferret's build,
tests or lint.

## Restrictions observed

- No production code, public contract or language semantics were changed.
  Prototypes exist only as patches, applied to exported copies of the baseline
  and of the contemporary revision.
- No existing research document was read or modified.
- No dependency was added to Ferret.
- No rollback of the repository was started. Reversing the December changes
  was checked for conflicts on an exported copy and applied nowhere.
- No hosted benchmark run was requested: no benchmark label, no manual
  dispatch. Pushing the branch and opening the pull request start the
  repository's ordinary build checks, which cannot be avoided when publishing.
