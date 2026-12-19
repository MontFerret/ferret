# Reconstruction from the pre-initiative baseline

> **Status: research.** This report answers a requirement that was added
> while the comparison with `main` was being made. It is separate from the
> independent assessment, which is unchanged, and from
> [comparison.md](comparison.md). Nothing here changes production code, and
> nothing here proposes or starts a rollback of the repository.

The requirement: take `e11ab2346763e0e873b0bea35af2b45122571aee` as the
primary engineering and performance baseline that precedes the December
ownership work; find out whether the recommended architecture can be built
directly on it, without the infrastructure added since; separate the older
ownership mechanisms in that revision from the December ones; say which
December changes remain necessary, which could be replaced and which could go;
and assess rebuilding resource management from that revision against
refactoring what `main` has now.

## Short answers

| Question | Answer |
| --- | --- |
| Is `e11ab234` the baseline? | It already was. The independent assessment, every prototype and every measurement in this bundle are built on it |
| Can the recommended architecture be built on it directly? | Yes, and it has been: prototype `P2` is a patch against it of 508 added and 552 removed lines. It uses nothing from the December work |
| Does it need the December infrastructure? | No. Beyond `P2` it needs a patch of 96 added lines: two fixes that the December work also made, one that it made in part, and one for a regression of the prototype itself |
| Which December changes remain necessary? | Five behaviours, all small, listed [below](#the-december-changes-one-by-one) |
| Which could be replaced? | The ledger and everything that exists to reach it: about 2,400 lines |
| Which could be eliminated? | The changed parameter type of every host function, the budget, the permit per host call, the query and destination variants, and the old tracker that still runs beside the new code |
| Is reconstruction preferable to refactoring? | For the contract this investigation recommends, yes: it is the shorter path and the only one measured end to end. For the contract the December work implements, no: its extra guarantees would have to be built again. Which contract Ferret wants is the maintainers' decision, and it is cheapest to take before the December interfaces are released |
| What is not covered? | The connected December design, which does not exist at this revision; the second half of the in-place route; and the items under [Incomplete coverage](#incomplete-coverage) |

## Revisions

| Role | Revision | Notes |
| --- | --- | --- |
| Baseline, primary | `e11ab2346763e0e873b0bea35af2b45122571aee`, 2026-12-04, `v2.0.0-alpha.64-10` | Ten commits after the `alpha.64` tag, so it has the compiler, runtime and test work that followed it. Its first child is the first commit of the December work |
| Contemporary | `6c656a22056df37da4103596ba31510b4801c0f6`, 2026-12-11, `v2.0.0-alpha.64-20` | Baseline plus nine ownership commits plus one unrelated fix (#1187) |
| Independent assessment | Commit `51931d5d` of this branch | Written and pushed before the contemporary revision was read. Not modified since |

The baseline named in the requirement is the revision that
[baseline.md](baseline.md) chose on its own, for the same reason: it is the
last revision before the comprehensive work. Both comparison revisions are
kept. No measurement had to be repeated on a different base; what this report
adds is listed under [What was added](#what-was-added-for-this-report).

Evidence that the bundle is built on that revision:

- The runner's constant `baseline` in
  [experiments/cmd/ownx1/main.go](experiments/cmd/ownx1/main.go).
- The experiments module pins Ferret at the pseudo-version
  `v2.0.0-alpha.64.0.20261204184527-e11ab2346763` in
  [experiments/go.mod](experiments/go.mod).
- Every prototype patch in [experiments/patches](experiments/patches) applies
  to an export of that revision and to nothing else; the runner's `setup`
  command checks it.

## Three layers

Ferret's handling of resources has been built in three layers. The second is
present in the baseline. The third is the December work.

| Layer | When | Commits | What it added |
| --- | --- | --- | --- |
| 1. Services | September 2026 | #1024 | A registry of engine-level services that are closed with the engine (`pkg/engine/internal/resource`, 122 lines). Not per execution |
| 2. Register tracking | March to October 2026 | #890, #896, #1058 | Inference of ownership from register writes, and release at the end of the run |
| 3. December work | 4 to 7 December 2026 | #1147, #1148, #1164, #1165, #1180 and three fixes | A ledger filled at the acquisition site, built beside layer 2 |

Layer 1 is outside the question. It owns things that outlive executions, and
both the independent proposal and the December work leave it alone.

### Layer 2, present in the baseline

| Part | File at the baseline | Lines | Added by |
| --- | --- | --- | --- |
| Resources owned by a frame | `pkg/vm/internal/mem/owned_resources.go` | 221 | #890, 2026-03-13 |
| Live result with `Close`, `AdoptValue`, `AdoptCloser` | `pkg/vm/result.go` | 146 | #896, 2026-03-18 |
| Aliases of a tracked value | `pkg/vm/internal/mem/alias_tracker.go` | 69 | #896 |
| Closers deferred to the end of the run | `pkg/vm/internal/mem/deferred_closers.go` | 50 | #896 |
| Set of closers for a result | `pkg/vm/internal/mem/closer_set.go` | 97 | #896 |
| Identity of a closer | `pkg/vm/internal/mem/resource_key.go` | 98 | #896 |
| `runtime.Resource`: a closer with an ID | `pkg/runtime/resource.go` | 12 | #896 |
| Discovery of closers while a result is encoded | `pkg/internal/encodingownership`, `pkg/engine/internal/session/output_resources.go` | 35 and 92 | #1058, 2026-10-16 |
| The calls that feed all of the above | `pkg/vm/state.go`, 917 lines, with 19 retire calls at container stores | | #890, #896 |

[baseline.md](baseline.md) and [problem.md](problem.md) describe what this
layer does and where it fails: it finds a resource only when the value in a
register is itself a closer, loses it when it is stored in a container, and
closes values that the host only lent.

### Layer 3, added in December

[comparison.md](comparison.md#what-main-contains) lists it in full. In short:
3,333 lines of production code added and 853 removed in 241 files, 11,270
lines of tests added, 83 exported identifiers added and 208 existing
signatures changed. The largest parts are a ledger (1,051 lines), the files
built around it (about 1,400 lines), and one changed parameter type in 185
files of the standard library.

### How the layers relate on `main`

- **Layer 2 still runs every execution.** `state.go`, the per-frame tracking,
  the alias tracker, the deferred closers and the encoder discovery are
  identical in both revisions. Three of its files changed: one identity rule,
  one panic-safe close, one switch in the encoder context.
- **Layer 3 is built and mostly not connected.** Under the engine its
  acquisition functions refuse (probes `M1` and `M2` in
  [comparison.md](comparison.md#measurements)). Comments name a later
  activation step that connects it and removes layer 2.
- **None of layer 3 is in a tagged release.** The newest tag, `alpha.64`,
  precedes the baseline. Modules in the sibling `contrib` repository pin
  `alpha.64` or `alpha.62` and do not mention `CallContext`.

The last point matters for everything that follows: at this moment the
December interfaces can still be changed or withdrawn without breaking a
released API.

## Building the recommended architecture on the baseline

This is what the independent assessment did before it knew what layer 3
looked like. Its three prototypes are patches against `e11ab234`:

| Prototype | Patch | What it does to layer 2 |
| --- | --- | --- |
| `P1` | +163 −410 in 6 files | Replaces per-frame tracking, alias tracking and deferred closers with one set per run, fed by the same inference |
| `PT` | +631 −433 in 7 files | Adds the scope and `runtime.Own`; keeps inference and encoder discovery as a fallback |
| `P2` | +508 −552 in 8 files | The scope alone. No inference, no encoder discovery |

`P2` by file: `pkg/runtime/scope.go` is new (308 lines); `pkg/vm/state.go`
goes from 917 to 671 lines; `output_resources.go` (92 lines) is deleted; the
rest are small edits to `vm.go`, `result.go`, `call_udf.go`, `frame.go` and
the session's `output.go`.

**Nothing from layer 3 is used.** The patches contain none of its identifiers
(`CallContext`, `Acquisition`, `ManagedResource`, `CursorGrant`,
`AcquireHost`, or the packages `ownership`, `invocation` and
`materialization`); a search of the patch files returns no match. This is by
construction: the patches were finished and committed before layer 3 was
read.

**What `P2` keeps from layer 2:** `vm.Result` with `Close`, `AdoptValue` and
`AdoptCloser`, which now register with the scope, and `runtime.Resource`,
whose ID is no longer needed for tracking. **What it stops using:** the five
files of `pkg/vm/internal/mem` listed above (535 lines) and the encoder
discovery. The prototype leaves those files in place unused; a production
change would delete them with their tests.

### Matched measurements

The same experiments on every build. `P1`, `PT`, `P2` and `RC` are patches
against the baseline. `RC` is `P2` with the fixes of the
[next section](#what-the-prototype-was-missing). `I3` is the contemporary
revision, and `P2m` is the scope carried onto it, described
[further down](#route-b-as-far-as-it-was-measured).

| | `I0` | `P1` | `PT` | `P2` | `RC` | `I3` | `P2m` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Built on | Baseline | Baseline | Baseline | Baseline | Baseline | `main` | `main` |
| Cleanup matrix, clean of 149 | 82 | 104 | 112 | 147 | 147 | 88 | 147 |
| Debugging sessions, clean of 83 | 49 | 60 | 63 | 81 | 82 | 53 | 82 |
| Release order the same in every run | No | Yes | Yes | Yes | Yes | No | Yes |
| Heap retained by a pooled VM after one run with 100,000 resources | 18.6 MB | 7.1 MB | None | None | None | 18.6 MB | None |
| Left open or closed twice, of 2.4 million opened | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| Data races reported | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| Ferret's own tests that fail | 0 | 3 | 4 | 38 | 38 | 0 | 31, and two packages do not build |

The cleanup matrix by group:

| Group | Runs | `I0` | `P1` | `PT` | `P2` | `RC` | `I3` | `P2m` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| R: multiple references | 10 | 8 | 10 | 10 | 10 | 10 | 8 | 10 |
| N: nested in arrays and objects | 12 | 0 | 12 | 12 | 12 | 12 | 0 | 12 |
| F: returned from native functions | 12 | 4 | 4 | 4 | 12 | 12 | 4 | 12 |
| X: between execution contexts | 20 | 11 | 11 | 11 | 20 | 20 | 11 | 20 |
| G: retained by native code | 6 | 4 | 4 | 4 | 6 | 6 | 4 | 6 |
| E: escaping through results | 17 | 9 | 15 | 15 | 17 | 17 | 9 | 17 |
| H: host containers | 8 | 6 | 6 | 6 | 8 | 8 | 6 | 8 |
| I: iteration and streams | 22 | 16 | 16 | 20 | 22 | 22 | 20 | 22 |
| P: errors, cancellation, panics | 18 | 18 | 18 | 18 | 18 | 18 | 18 | 18 |
| C: reentrant and concurrent use | 8 | 2 | 2 | 2 | 6 | 6 | 2 | 6 |
| L: cleanup failures | 6 | 2 | 2 | 6 | 6 | 6 | 4 | 6 |
| V: providers | 6 | 0 | 0 | 0 | 6 | 6 | 0 | 6 |
| O: release order | 4 | 2 | 4 | 4 | 4 | 4 | 2 | 4 |

`PT` is shown with modules that have not migrated. With migrated modules it
reaches 132 ([experiments.md](experiments.md#results)).

The operation probes that separate the builds; the full table for `I0`, `I3`
and `P2` is in [comparison.md](comparison.md#operations-that-open-or-borrow-an-iterator):

| Probe | `I0` | `P1` | `PT` | `P2` | `RC` | `I3` | `P2m` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `OP3`: `ForEach` whose callback panics | Left open | Left open | Left open | Left open | Closed once | Closed once | Closed once |
| `OP4`: `ForEach` over a cursor whose `Close` panics | Panic escapes | Panic escapes | Panic escapes | Panic escapes | Error | Error | Error |
| `OP9`: `ToList` over a cursor it opened | Left open | Left open | Left open | Left open | Closed once | Left open | Left open |
| `OP10`: one closer adopted twice by a live result | Once | Once | Once | **Twice** | Once | Once | **Twice** |
| `OP13`, `OP15`: `FOR` and `COUNT` over a registered resource that is its own iterator | Twice | Twice | Twice | Twice | Twice | Twice | Twice |
| `OP16`: the same behind a handle that closes through its registration | | | | Once | Once | | Once |

An empty cell means that the build has no registration to close through.

Time per run on the workloads of
[experiments.md](experiments.md#resource-free-executions): geometric mean of
the change, ten interleaved rounds of all five builds in one session, the
baseline measured twice per round. The four columns named after a build
compare it with `I0`. In brackets: how many workloads differ significantly;
where one direction is given, none differs in the other.

| Workloads | `I0` against itself | `P2` | `RC` | `I3` | `P2m` | `RC` against `P2` | `P2m` against `I3` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Open nothing, 0.2 to 2 ms, 20 | 0.0% (0) | −9.5% (20 faster) | −9.2% (20 faster) | +1.3% (4 slower) | −7.8% (20 faster) | +0.4% (3 slower, 1 faster) | −9.0% (20 faster) |
| A few instructions, 85 to 520 ns, 12 | −0.1% (0) | −3.1% (6 faster) | −2.7% (5 faster) | +0.7% (0) | −0.8% (4 faster, 2 slower) | +0.4% (1 slower) | −1.4% (4 faster, 1 slower) |
| Open resources, 22 | +0.3% (0) | −28.6% (17 faster) | −28.5% (17 faster) | +1.5% (6 slower) | −26.4% (17 faster) | +0.1% (2 slower) | −27.5% (17 faster) |
| All 54 | +0.1% (0) | −16.6% (43 faster) | −16.3% (42 faster) | +1.2% (10 slower) | −14.5% (41 faster, 2 slower) | +0.3% (6 slower, 1 faster) | −15.5% (41 faster, 1 slower) |

- **The fixes in `RC` cost almost nothing.** `RC` gains 9.2% where `P2`
  gains 9.5%. Compared directly, six of the 54 workloads are significantly
  slower on `RC`, by 0.6% to 2.3%, and one is faster. Five of the six
  evaluate the same expression, `i * 2 + 1`. The code that `RC` changes is
  not on that path as far as reading shows, so an effect of code layout is
  likely. It was not verified.
- **The scope gains on `main` what it gains on the baseline**: 9.0% against
  `I3` on workloads that open nothing, and 9.5% against `I0`.
- **One workload is slower on `P2m` than on `main`**: a single host call
  through the low-level API, 132 to 143 ns, with one allocation of 16 bytes
  more. `main` skips its call context when the execution runs under
  `context.Background()`, and an execution that carries a scope never does.
  It is the allocation `main` already makes under every other context;
  through the engine the same workload does not differ.
- **`main` is 1.2% slower than the baseline in this session**, with ten
  workloads significantly slower and none faster. The comparison's session
  gave 1.7% and thirteen.
- **The machine was quiet.** No block was discarded, and the two series of
  the baseline differ significantly on none of the 54 workloads.

Ferret's own benchmarks: eight interleaved rounds of the same five builds in
one session, with the flags of
[comparison.md](comparison.md#ferrets-own-benchmarks). `P2` and `RC` are
compared on the 265 benchmarks that are like for like. `P2m` is compared on
223 of them: the tests of two of the four packages do not compile on it.

| | `I0` against itself | `P2` | `RC` | `I3` | `P2m` | `RC` against `P2` | `P2m` against `I3` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Benchmarks compared | 300 | 265 | 265 | 300 | 223 | 265 | 223 |
| Geometric mean of the change | +0.5% | −6.2% | −6.6% | +4.7% | −3.3% | −0.4% | −7.8% |
| Significantly slower | 1 | 2 | 0 | 151 | 36 | 0 | 0 |
| Significantly faster | 0 | 171 | 180 | 1 | 100 | 5 | 180 |
| `test/benchmarks`, 190 | +0.2% | −8.0% | −8.3% | +5.6% | −4.1% | −0.3% | −9.1% |
| `pkg/vm`, 54; 42 on `P2` and `RC` | +1.5% | −3.0% | −4.4% | +3.6% | Does not compile | −1.5% | |
| `pkg/engine`, 44; 33 like for like | +0.9% | +0.6% | +0.5% | +1.5% | +1.4% | −0.1% | +0.2% |
| `pkg/engine/internal/session`, 12 | +0.9% | Not run | Not run | +6.9% | Does not compile | | |
| Programs under 200 ns | +0.4% | −3.9% | −4.5% | +7.7% | +1.7% | −0.5% | −5.6% |

The last row takes the time on the first build of each pair, so it holds
between 87 and 104 benchmarks depending on the column.

- **`RC` is not slower than `P2` here.** Five of the 265 benchmarks are
  significantly faster on `RC` and none is slower. The 0.3% on the workloads
  is not confirmed.
- **`main` is 4.7% slower than the baseline in this session**: 151 of 300
  benchmarks are significantly slower and one is faster. The comparison's
  session gave 3.5% and 94. This session was the quieter one: the two series
  of the baseline differ on one benchmark of 300, against five there.
- **`P2m` is 7.8% faster than `main`, with 180 of 223 benchmarks faster and
  none slower.** Against the baseline it is 3.3% faster, and 36 benchmarks
  are slower. 34 of the 36 are programs under 300 ns that call a host
  function. They allocate one object more than on the baseline, the call
  context that `main` creates per execution, and are 2.5% to 15% slower. On
  `main` the same 34 are 9% to 22% slower.
- **Carrying the scope onto `main` removes the cost of layer 2 and keeps the
  cost of the December call context.**
- **One benchmark fails on `P2`, `RC` and `P2m`** and has no samples there:
  its fixture returns a resource and expects the runtime to find it.

Raw, in [experiments/results/reconstruction](experiments/results/reconstruction):
`benchstat-workloads.txt` and `benchstat-workloads-aa.txt`,
`benchstat-ferret.txt` and `benchstat-ferret-aa.txt`, the samples beside
them, `bench-ferret-unbuilt.txt` and `bench-ferret-failures.txt`. The matrix
output of `I0`, `P2` and `I3` is in
[experiments/results/contemporary](experiments/results/contemporary).

### What the prototype was missing

Reading layer 3 and probing around it showed three gaps in `P2`. All are
small, and none depends on a ledger.

- **An operation that opens an iterator for its own use and does not let go
  of it.** On the baseline `runtime.ForEach` closes the iterator it opened
  only when its callback returns, and the conversions `ToList`, `ToMap`,
  `ToInt` and `ToFloat` never close it. `P2` inherits both, because it leaves
  those helpers alone. The December work fixes `ForEach` for every producer,
  and the conversions for producers that declare a fresh cursor (`OP3`,
  `OP9`, `OP11`).
- **A debugging session that fails while converting its last event leaves its
  result open** (`P11`). The December work closes it with three lines.
- **A regression of the prototype.** A live result that is asked to adopt the
  same closer twice closes it twice on `P2`. The baseline's result recognises
  it (`OP10`). The independent assessment did not test this.

A build that closes the three gaps was made for this report. It is called
`RC`, for reconstruction candidate: `P2` plus
[rc-fixes.patch](experiments/patches/rc-fixes.patch), seven files, 96 lines
added and 14 removed. It is written in the baseline's terms and contains no
identifier of layer 3.

| Fix | Where | Lines added |
| --- | --- | --- |
| A traversal releases the iterator it opened: `ForEach` on every exit, including a panic; the conversions, unless the iterator is the source itself. A closer that panics becomes an error | `pkg/runtime`: `iterator.go`, `value_helpers.go`, `int.go`, `float.go` | 56 |
| A result registers a closer it adopts once | `pkg/runtime/scope.go`, `pkg/vm/result.go` | 37 |
| The debugger closes its result on every path | `pkg/debugger/session.go` | 3 |

What `RC` was measured to do:

- **Cleanup matrix: 147 of 149, as `P2`. Debugging sessions: 82 of 83**, one
  more than `P2`, which is `P11`. The failure that remains is `C1`.
- **Operation probes: `OP3`, `OP4`, `OP9` and `OP10` are clean.** `OP13` and
  `OP15` are not, on any build.
- **Ferret's own tests: the same 38 fail as on `P2`**, none more and none
  fewer. 36 of them are fixtures that return a closer and rely on inference.
- **No data race, no leak, no second close, no retained heap.**
- **Time per run: as `P2`.** 0.3% more over the 54 workloads and 0.4% less
  over Ferret's 265 benchmarks. Against the baseline that is 9.2% less on
  workloads that open nothing and 6.6% less on Ferret's benchmarks, with 180
  of them faster and none slower.

One variant was built and withdrawn. It treated an iterator that is the
source itself as not opened by the traversal, in `ForEach` and in `FOR` as
well as in the conversions. That fixes `OP13` and `OP15`. It also fails seven
more of Ferret's tests, all in `pkg/stdlib/random`: their fixture is a cursor
whose `Iterate` returns itself, and they assert that the traversal closes it.
The baseline pins that behaviour and `main` keeps it for producers that
declare nothing. The record is in
[rc-identity-rule-withdrawn.txt](experiments/results/reconstruction/rc-identity-rule-withdrawn.txt).
`RC` applies the rule only in the conversions, which closed nothing before.

## The December changes, one by one

"Necessary" means: the behaviour is needed under the recommended
architecture as well. "Replaceable" means: the recommended architecture
provides the same behaviour by other means. "Eliminable" means: the
recommended architecture does not need the behaviour, and what is lost is
named.

### Necessary

| Change | Size on `main` | On the baseline with `P2` |
| --- | --- | --- |
| A subscription is released once however many values share it | 37 lines in `stream.go` | Already holds: `I7` and `I8` are clean on `P2` |
| A closer that panics does not stop the others, and is reported | About 35 lines | Already holds: `L3` is clean on `P2`. The December error type keeps the panic value and its stack, which is worth copying; `RC` does not have that yet |
| A debugging session closes its result on every path | 3 lines | Missing in `P2`; in `RC`, 3 lines |
| A traversal releases an iterator it opened, on every exit | 112 lines added and 40 removed in four files of `pkg/runtime`. `ForEach` always does; the conversions do when the producer declares a fresh cursor | Missing in `P2`; in `RC`, 56 lines. `RC` does not ask the producer: the conversions release what they opened unless it is the source itself |
| One test for the end of an iterator, used everywhere | `IsIteratorEOF`, about 10 lines | Not ownership. The baseline's VM uses a weaker test in two places. Worth taking as it is |

### Replaceable

| Change | Size on `main` | Replaced by | What changes for a module author |
| --- | --- | --- | --- |
| The ledger: account, owner, permit, reservation, acquisition | 1,051 lines | The scope, 308 lines | Nothing visible; it is internal in both |
| `sdk.Acquire`, `sdk.AcquireHost` | 78 lines | `runtime.Own` after acquiring | Acquire then register, instead of register around a factory. A helper with the factory shape is ten lines on either base |
| `sdk.HostResource`, a value that closes through its acquisition | 107 lines | A value that holds its `Lease` | The module writes the three-line `Close` itself, or the SDK offers the same wrapper over a lease |
| `CallContext.Adopt` | 80 lines plus the issued contexts, 98 lines | `runtime.Own(ctx, closer)` | Authority comes from the context's values, not from its type |
| Handoff of the ledger to the result, and the staged materializer | 92 and 40 lines | The result holds the scope; `Result.Context` | Nothing |
| Private scopes for cursors and subscriptions, with publish | 355 and 125 lines | The operation defers a release; a cursor that must outlive the operation is registered | Nothing for a consumer |
| Producer declarations: borrowed or fresh cursor, borrowed or fresh subscription | Part of the above; live in `FOR` and `ForEach` | A convention: what is handed out with `Close` is the consumer's to close, and a lender hands out a view without it (probes `OP5` to `OP8`) | A lender wraps instead of declaring. The declaration is more explicit; the convention needs no interface. This is a real choice |
| Rollback of a closable destination that a standard library function was filling | 174 lines | The factory registers what it opens; the scope releases it at settlement | Release is later, at the end of the run, unless the function also releases early |

### Eliminable

| Change | Size on `main` | What is lost |
| --- | --- | --- |
| `runtime.CallContext` as the first parameter of every host function | 190 signatures in the standard library, 18 in `runtime` and `sdk`; 203 host functions in `contrib` would follow | A compile-time statement that a function runs under Ferret. At run time on `main` today it is one allocation per execution that calls a host function, and a method that always refuses |
| A budget on live resources per execution, and reservation before the factory runs | Most of `reservation.go` and `permit.go`, 426 lines | A limit on how many resources one execution holds. No code in Ferret or `contrib` was found that needs one. If it is wanted, a counter in the scope gives the limit; refusing before the factory runs needs a second call |
| Revocation of admission when a host call returns | The permit, and 35 ns and two allocations on every host call once connected | A worker that outlives its call can no longer register. Under the scope it can, until the execution settles, and is refused afterwards |
| A marker for contexts derived from a call context, and refusal of operations that carry it | `origin.go` and its checks, about 60 lines | Detection of a lost capability. It exists only because authority is tied to the context's type |
| `ManagedQueryable` and the three `DefaultQuery…With` functions | 65 lines | Nothing: a `Queryable` receives a context already |
| Destination grants | Part of `collections_build.go` | Reservation before a destination opens; needed only with a budget |
| Layer 2, which `main` still carries | 535 lines in `mem`, 246 in `state.go`, 127 for encoder discovery | Inference. Both designs intend to remove it. `P2` already has |

### What cannot be judged from here

- **The requirements behind the extra guarantees.** The budget, the
  revocation and the typed capability may be requirements of a contract that
  this investigation deliberately did not read. The tables above say what
  the code and the modules show a need for. They cannot say what was agreed.
- **The connected mechanism.** Layer 3 does not run executions at this
  revision, so its behaviour end to end could be probed only through the test
  scope it ships.

## Reconstruction or refactoring

Three routes lead from where Ferret is to one mechanism instead of two.

| | A. Reconstruct from `e11ab234` | B. Keep the December contract, replace the mechanism | C. Complete the December design |
| --- | --- | --- | --- |
| Starting point | The baseline, plus #1187. On `main` this is the reverse of the December series | `main` | `main` |
| What is built | The scope and the fixes in `RC` | The scope behind `CallContext`, `Acquire` and `AcquireHost` | The activation that the comments describe |
| What is removed | Layer 2 | Layer 2, the ledger, permits and reservations | Layer 2 |
| December code that survives | The five behaviours listed as necessary, re-expressed in about 100 lines | The public interfaces and the fixes: roughly a third | All of it |
| Guarantees | Those in [invariants.md](invariants.md) | The same, plus whichever of budget, revocation and handle identity are kept | Budget, revocation, handle identity, declared grants |
| Change for modules | Acquisition sites only | Every host function signature, then acquisition sites | Every host function signature, acquisition sites, and a declaration on every iterable that opens a cursor |
| Measured here | End to end: cleanup matrix, operation probes, Ferret's tests, workloads and Ferret's benchmarks | Partly: the scope carried onto `main` (`P2m`, below). The bridge to `Acquire` was not built | No: it does not exist at this revision. Its parts were probed and benchmarked in isolation |
| Mechanism to maintain afterwards | About 300 lines | About 300 lines plus the kept interfaces | About 2,400 lines |
| Cost per host call, no resources | None | None, if the permit goes with the ledger | 35 ns and 2 allocations, by the revision's own benchmark, if every call is admitted the way the staged code does it |
| Main risk | Discards unreleased work and its tests; needs its own contract text | Two designs' assumptions meet in one code base | The step that changes behaviour for every module is still ahead and is described as a single switch |

### Route A in detail

Reconstruction is not a rollback of the repository. It is a branch that
starts at the baseline and does not contain layer 3:

1. Start from `e11ab234`. Take #1187, which is unrelated to ownership and
   applies to the baseline as it is: `git apply --check` of its three-file
   change succeeds on the baseline and on the `P2` and `RC` trees.
2. Replace layer 2's tracking with one set per run (`P1`). No API change.
3. Add the scope, `runtime.Own` and `Lease`, with inference as a fallback
   (`PT`). Modules migrate one acquisition site at a time.
4. Add the fixes in `RC`.
5. When modules have migrated, remove inference and encoder discovery
   (`P2`).

Steps 2 to 5 are what [recommendation.md](recommendation.md#transition)
already proposes; each was built and measured. What route A adds is the
statement that they start from the baseline and not from `main`.

**How route A would reach `main`.** As an ordinary forward change, not as a
rewrite of history: the reverse of the December code changes, followed by
steps 2 to 5. The reverse of the whole series applies to the tip of `main`
without conflict and leaves #1187 in place. This was checked with
`git apply --check` on an export of `main`; it was not applied, built or
tested, and nothing was pushed. The two December commits that contain only
documents need not be reversed for the code to be.

What route A gives up:

- About 3,300 lines of production code and 11,300 lines of tests that exist,
  are reviewed and pass. Few of the tests carry over: most of them test the
  ledger's interfaces.
- The specification that the December work implements. Route A needs its own;
  [invariants.md](invariants.md) and
  [recommendation.md](recommendation.md#contract-for-native-functions) are a
  draft of one, not a reviewed contract.
- The guarantees listed as eliminable above.

### Route B, as far as it was measured

To see whether choosing the scope forces a return to the baseline, `P2` was
carried onto the contemporary revision. This build is called `P2m`.

[p2m-core.patch](experiments/patches/p2m-core.patch) is the `P2` patch made
again for the contemporary revision: 8 files, 507 lines added and 552
removed. It replaces layer 2 with the scope and leaves layer 3 as it is. The
December interfaces are still there and still refuse.

| | `I3` | `P2m` | `P2`, for reference |
| --- | --- | --- | --- |
| Cleanup matrix, clean of 149 | 88 | 147 | 147 |
| Debugging sessions, clean of 83 | 53 | 82 | 81 |
| Probes of the December test scope, `MS1` to `MS13` | As in [comparison.md](comparison.md#the-december-api-as-far-as-it-can-be-exercised) | Identical to `I3` | |
| `M3`: under the engine, a resource made with the December SDK is returned into a variable | Closed once, by layer 2 | **Left open** | |
| Data races reported | 0 | 0 | 0 |
| Heap retained by a pooled VM | 18.6 MB | None | None |
| Ferret's own tests that fail | 0 | 31, and two packages do not build | 38 |
| Time per run on workloads that open nothing, against the baseline | +1.3% | −7.8% | −9.5% |
| The same, against `I3` | | −9.0%, all 20 faster | |
| Time per run on Ferret's benchmarks, against the baseline | +4.7%, of 300 | −3.3%, of 223 | −6.2%, of 265 |
| The same, against `I3` | | −7.8%, 180 of 223 faster, none slower | |

What this shows:

- **The scope does not need the baseline.** The same change, with the same
  result in the cleanup matrix, can be made on `main`. Which mechanism to
  use and which revision to start from are separate questions.
- **Replacing layer 2 without connecting layer 3 opens a gap** (`M3`). A
  resource made through the December SDK is then registered nowhere:
  inference is gone, and `Adopt` still refuses. On route B the bridge has to
  land with the replacement, or inference has to stay as a fallback until it
  does.
- **`P2m` passes `P11`** where `P2` does not, because `main` has the
  debugger fix.
- **The gain in time carries over, less one cost.** Against `main`, `P2m`
  is 9.0% faster on workloads that open nothing and 7.8% faster on Ferret's
  benchmarks. It keeps the call context that `main` allocates per execution,
  so small programs that call a host function stay 2.5% to 15% slower than on
  the baseline ([matched measurements](#matched-measurements)).
- **Ferret's tests were not adapted for `P2m`.** Two packages test deleted
  internals from the inside and do not compile. In six others 31 tests fail.
  Their first messages read like those of `P2`: fixtures that return a closer
  and expect the runtime to find it. They were not classified one by one.

Route B was not built beyond this. Behind `CallContext.Adopt` and
`sdk.Acquire` the scope would need an adapter that was not written, and
`sdk.AcquireHost` goes through the ledger's reservation, so its
implementation would change. The estimate that this is small rests on reading
the code, not on a build.

### Route C, as far as it can be assessed

Route C is the continuation of work that this investigation has only partly
seen. What can be said from the code:

- The parts exist and behave as their comments say in every probe that was
  run (`MS1` to `MS13`).
- The step that remains is the one with the most risk in any route: it
  changes what happens to resources in every existing module. On route A that
  step was prototyped with a fallback and measured on Ferret's own tests (38
  fail without the fallback, 4 with it). On route C it has not happened yet at
  this revision.
- Three things would be worth doing on route C whatever else is decided; they
  are listed in [comparison.md](comparison.md#what-this-changes-in-the-independent-assessment):
  an early release in the public API, a fallback during the transition, and a
  second look at the cost of a permit per host call.

### Assessment

**The model is not in dispute.** The December ledger and the independent
proposal are the same idea: one list per execution, filled where a resource is
acquired, emptied in reverse order after the result is materialized, with no
tracking of values. Rebuilding would not change the architecture. It would
change how much surrounds it.

**Reconstruction is feasible, and was done.** `RC` is the recommended
architecture on the baseline: 604 lines of production code added and 566
removed in two patches, no identifier from the December work, 147 of 149
scenario runs clean, the four operation probes that `P2` failed now clean,
and the same 38 changed expectations in Ferret's tests as `P2`. It is a
prototype, not production code.

**For the minimal contract, reconstruction is the better route.** It is
shorter: about 300 lines of mechanism against about 2,400. It is the only
route measured end to end. It changes modules only where they acquire. It
does not depend on the step that `main` has not taken yet. Of the December
work it needs five small behaviours.

**For the December contract, reconstruction is the worse route.** A budget
that refuses before a factory runs, revocation per call and identity by
handle are most of what the ledger is. A reconstruction that wanted them
would build it again.

**Routes A and B end in nearly the same tree.** Both end with the scope and
without layer 2. `P2m` reaches the same result on `main` as `P2` on the
baseline, so nothing technical forces the choice of starting revision. The
two differ in whether the December public interfaces stay in front of the
scope, and in their history: A reverses unreleased work and builds again; B
rewrites in place. What decides between them is whether the authority to
register should be a type ([decisions.md](decisions.md#3-how-a-host-function-reaches-its-execution)).

**The choice between the contracts is not a question of feasibility. Both are
feasible.** It is whether Ferret needs the extra guarantees. This
investigation found no code in Ferret or in `contrib` that depends on them,
and its guiding principle is to pay only for complexity that is needed. Its
recommendation is therefore the minimal contract, and with it route A, or
route B if the typed call context is wanted for its own sake. That
recommendation is made without the specification, which is its main
weakness.

**What reconstruction costs that the tables do not show.** About 3,300 lines
of reviewed production code and 11,300 lines of tests would be set aside. The
people who wrote and reviewed them know requirements that this investigation
did not read. A second change of direction within a month has a cost to
contributors that no benchmark measures.

**The decision is cheaper now than later, on any route.** No release contains
the December interfaces and no module uses them. After a release, withdrawing
`CallContext` is a second breaking change for every module. Meanwhile `main`
carries both mechanisms, is slower than the baseline on executions that open
nothing, and still has the baseline's defects
([comparison.md](comparison.md#measurements)).

The decisions themselves are listed in [decisions.md](decisions.md).

## What was added for this report

| Addition | Where |
| --- | --- |
| The contemporary revision as a build, `I3`, with a one-line adapter for the changed parameter type | Runner; `callctx_*.go` in the harness, the workloads and the matrix |
| Probes of the December acquisition API, `M1` to `M3` and `MS1` to `MS13` | [experiments/matrix/contemporary_test.go](experiments/matrix/contemporary_test.go) |
| Probes of operations that open or borrow an iterator, `OP1` to `OP16` | [experiments/matrix/operation_test.go](experiments/matrix/operation_test.go) |
| Benchmarks of the prototype's scope in the shape of the December ledger's own benchmarks | [experiments/scope](experiments/scope) |
| The reconstruction candidate `RC` | [experiments/patches/rc-fixes.patch](experiments/patches/rc-fixes.patch) |
| The scope carried onto the contemporary revision, `P2m` | [experiments/patches/p2m-core.patch](experiments/patches/p2m-core.patch) |
| Raw results for `I0`, `P2` and `I3`, measured again in one session | [experiments/results/contemporary](experiments/results/contemporary) |
| Raw results for `P1`, `PT`, `RC` and `P2m`, and the workloads and Ferret's benchmarks on all five builds in one session | [experiments/results/reconstruction](experiments/results/reconstruction) |

Nothing of the first commit was changed except the runner and the harness,
which gained the builds and the adapter, and two README files. The eight
assessment documents were only appended to. The prototype patches and the
result files of the first commit are byte for byte the same.

## Incomplete coverage

What this report did not cover, or covered only in part.

| Gap | Consequence |
| --- | --- |
| The connected December design does not exist at the contemporary revision | Route C could not be measured end to end. Its parts were probed through the test scope it ships and timed with its own benchmarks |
| The bridge of route B, from `CallContext.Adopt` and `sdk.Acquire` to the scope, was not built | Route B is measured for its first step only. Probe `M3` shows what is missing after that step. The estimate that the bridge is small rests on reading the code |
| The tests of `P2m` were not adapted | Two packages do not compile on it, and 31 tests fail in six others. The failures were read from their first messages and not classified one by one. Ferret's benchmarks ran on `P2m` in the two packages that compile: 223 of the 265. The 42 benchmarks of `pkg/vm` have no figure for `P2m` |
| `RC` was measured on top of `P2`, not on the fallback build `PT` | The order of route A's steps 3 and 4 is reasoned. The fixes do not touch inference, so no interaction is expected |
| Amendments 4 and 5 of the recommendation are not in `RC` | The SDK helpers and the panic's value and stack are sketched, not built or measured |
| Two sessions give different sizes for `main`'s slowdown | 1.7% and 1.2% on the workloads, 3.5% and 4.7% on Ferret's benchmarks. They agree on the direction, on the benchmarks most affected and on the cause that was established. The size is known only to that precision |
| The comparison's run of Ferret's benchmarks has seven rounds, not eight | An eighth was abandoned when other work loaded the machine. The seven are complete for every series. The run for this report has eight, with no block discarded |
| The 0.3% that `RC` loses to `P2` on the workloads has no established cause | Six of 54 workloads, by 0.6% to 2.3%. Ferret's benchmarks do not show it |
| `RC` makes the conversions release by a rule that `main` does not use | `main` leaves an undeclared cursor open in a conversion. `RC` closes it unless it is the source itself. Ferret's tests pass with either. `contrib` was not searched for a module that depends on the difference |
| A registered resource that is its own iterator is closed twice | Open on every build, `RC` included. The one attempt to fix it was withdrawn |
| Rollback of a partly built destination collection was not probed | That the scope covers it, by releasing at settlement, is reasoned |
| A run that mixes migrated and unmigrated modules | Not measured, as in the first commit |
| `contrib` was read, not built against any design | The size of a module migration is an estimate |
| The reverse of the December series was checked for conflicts, not applied | Route A's first step is shown to be mechanically possible. The resulting tree was not built or tested as such; `RC` is built from an export of the baseline |
| The December specification and research were not read | The classification says what the code shows a need for, not what was agreed |
| Branches other than `main` were not examined | Work in progress may already contain the activation, or may change these findings |
| One machine, shared with other work | As for every measurement in this bundle: interleaved rounds, the baseline twice per round, a load gate |
