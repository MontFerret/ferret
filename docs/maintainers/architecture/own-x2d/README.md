# OWN.X2d: minimal context architecture

**Status: research. Nothing here is decided or scheduled, and no production
source is changed.**

OWN.X2d is a bounded experiment. It builds one minimal integrated prototype of
context-based resource management from the two independent OWN.X2c studies,
[Astra `28b435d2`](https://github.com/MontFerret/ferret/tree/28b435d20e949083ca788b8cbdfd6c7b8ae15e5c/docs/maintainers/architecture/own-x2c)
and
[Fable `83f60f7c`](https://github.com/MontFerret/ferret/tree/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c),
and asks whether Ferret can keep its released signatures and method sets while
managing resource lifetimes correctly, deterministically and cheaply.

## Recommendation

**ACCEPT WITH AMENDMENTS.**

The architecture is viable. The integrated candidate, build B4, holds the
experimental lifecycle contract on every counterexample and scenario of the
brief, changes no released declaration, and adds no ownership work to ordinary
function and capability dispatch. It is not a plain ACCEPT, because four
bounded costs and several contract decisions need the maintainer's approval,
and because the prototype migrates consumers and not producers.

| Question | Finding | Detail |
| --- | --- | --- |
| Are the released interfaces preserved? | Yes. No declaration of `pkg/runtime`, `pkg/sdk` or `pkg/vm` is removed or changed against alpha.64. Twelve additive SDK helpers. A third-party interface participates through a standard context | [architecture](architecture.md), [API oracle](experiments/evidence/apidiff.txt) |
| Is the lifecycle correct? | On the candidate: all twelve OWN.X2c counterexamples, all fourteen scenarios of the brief and review findings F1 to F6, under the race detector. The FQL scenarios run at all three optimizer levels, and the VM tests in each of four scope representations. Six VM tests of results, conversion and blocked factories run at the full level only | [qualification](qualification.md) |
| Is there an inexpensive exact private scope? | Yes in the VM: a scope embedded in the iterator wrapper costs no allocation, and none exists for Ferret-owned values. Partly in helpers: one 48-byte allocation per operation over a host collection is the minimum found | [scopes](scopes.md) |
| What does ordinary dispatch pay? | No ownership allocation, lookup or lock per call, by count. The candidate adds no ownership code to call dispatch. Within the noise floor of the tracker-free control | [performance](performance.md#ordinary-dispatch-and-ferret-owned-traversal) |
| What does an execution pay? | About 32 ns, 64 B and one allocation. +36% on a 90 ns raw-VM `RETURN 1`, +2% through the engine, +3% through a reused session | [performance](performance.md#fixed-execution-cost) |
| What does the legacy tracker cost today? | Up to 35% on resource-free programs, and about nothing on `RETURN 1`. With it removed, the candidate is faster than the baseline on every measured workload except short programs, where the fixed cost shows, and host traversal and construction, which are up to 3% slower | [performance](performance.md#the-legacy-tracker-and-the-net-effect) |

## What needs approval

Costs. The measurements are in [performance](performance.md#what-needs-a-decision).

| Cost | Kind |
| --- | --- |
| About 32 ns, 64 B and one allocation per execution | Fixed per execution. The brief allows an explicit exception |
| One 48-byte allocation and about 25 ns for each runtime-helper traversal, SDK decode or stdlib construction over a host collection. +18% to +32% against the tracker-free control on workloads of nothing else, at most +3% against the baseline | Recurring, host collections only. The brief assumes no exception |
| About 30 ns and 48 B, without an allocation, for each VM `FOR` loop over a host collection. +15% against the tracker-free control on one-element loops, at most +3% against the baseline | Recurring, host collections only. The brief assumes no exception |
| About 1 ns per context poll in a native function, because the context is one forwarding level deeper | Recurring, proportional to polls |

Contract. The full list is in [decisions](decisions.md#outstanding-decisions).

| Decision | Proposed |
| --- | --- |
| Host code receives a context that is not identical to the caller's | Accept. One baseline fixture depends on identity |
| A terminal waits for in-flight factories, so a factory that never returns blocks disposal | Accept, as the price of never releasing a parent under a running dependent |
| A cleanup failure during a caught unwind fails the execution | Accept |
| The Ferret-owned types that receive no scope are a fixed list | Accept, and pin the list with a test, which the prototype does not have |
| A release duty is an explicit action, not `Close` on a closer | Accept. A closer helper remains |

## Remaining blockers

None of these is an architectural conflict. Each is work or a decision that
reconstruction needs before it can rely on the candidate.

| Blocker | State |
| --- | --- |
| Producer migration | Not done. The candidate removes the legacy tracker and closer inference, and 48 baseline tests fail on it because their fixtures are plain closers that rely on being discovered. They are classified, not migrated and rerun ([manifest](experiments/MANIFEST.md)) |
| Paths the prototype did not migrate | Debugger sessions, stream subscriptions, engine output and materialization, collectors and sorters, benchmark-result mode. A debug run begins no execution at all ([limitations](qualification.md#limitations)) |
| Remaining unscoped consumers | `runtime.ToInt` and `runtime.ToFloat` over a collection, the codec iterator and `POP`. Safe and late |
| Numeric admission limits | Mechanism tested. No value chosen |
| Research-only surface | The protocol is an importable package in the prototype, with switches and counters. It belongs under `internal` |

## Fundamental and correctable

| Fundamental to a context-carried design | Correctable in an implementation |
| --- | --- |
| The context host code receives is a new object, so identity with the caller's context is lost | Defects found by independent review of this prototype, all fixed and regression-tested: a result closed during a conversion leaked its duties; a narrow race could detach a live account; a release that exited its goroutine left a terminal waiting |
| An exact private lifetime needs its own context object. Where a consumer has no allocation to put it in, it costs one | The first prototype promoted the context's methods from an embedded interface, which cost 10 ns per call. Writing them out removed it |
| A terminal that never releases under a running dependent has to wait for that dependent | The result's size class, the unscoped consumers above, and the research surface |
| Every producer must register its release. Nothing is discovered | |

## Risks

| Risk | Note |
| --- | --- |
| The classification of the 48 failing baseline tests is an argument, not a rerun | An earlier audit restored the removed mechanisms on scratch copies and saw the attributed tests pass. Later assertions of those tests are unobserved |
| One machine, no hosted campaign | Darwin on arm64. Percentages are for synthetic single-kind workloads |
| The lock-free scope end is tested in both orders but has no negative control | [scopes](scopes.md#exactness-of-the-lock-free-end) |
| Engine output and materialization are measured and regression-tested, not qualified by this study's scenarios | [limitations](qualification.md#limitations) |

## Documents

| Document | Content |
| --- | --- |
| [architecture](architecture.md) | The minimal integrated context and ownership model |
| [contract](contract.md) | Proposed authority and private lifetime semantics, with the test for each rule |
| [scopes](scopes.md) | Exact scope alternatives and findings |
| [performance](performance.md) | Matched build comparisons and cost attribution |
| [qualification](qualification.md) | Counterexamples, regression results and limitations |
| [decisions](decisions.md) | Proposed OWN.X2 amendments and outstanding decisions |
| [experiments](experiments/README.md) | The prototype, patches, tests, driver and raw evidence |

## Revisions

| Input | Revision |
| --- | --- |
| alpha.64, the API oracle | `e48730424a7c1466c81b4fb34c826180b9c65be3` |
| Reconstruction baseline of the experimental trees | `e11ab2346763e0e873b0bea35af2b45122571aee` |
| `main` at the start of this study | `6c656a22056df37da4103596ba31510b4801c0f6` |
| OWN.X2 | `281c49c996467968961f163693d415c55792fe04` |
| OWN.X2c, Astra | `28b435d20e949083ca788b8cbdfd6c7b8ae15e5c` |
| OWN.X2c, Fable | `83f60f7c4c3a42411465ca01e7db3046da068d9a` |
| OWN.X1, Fable | `a2a0860cea0aec1d92f0e7b704aba87663e0bdd6` |
| OWN.X1-A.1, Astra | `a85c9530e2868ebe4bdf988d6c270102ad9e3a83` |
| OWN.R3c | `dbd33875a8588b5f17cf185a7295cb94066c4168` |

The prior studies are referenced, not copied. Their branches and directories
are unchanged. OWN.X3 is not started.
