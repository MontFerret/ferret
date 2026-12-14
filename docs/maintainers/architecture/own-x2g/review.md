# Independent review

One reviewer with no part in the implementation examined the work in two passes: the frozen generated trees before any final timing, then the fixes and the performance attribution after it. It did not run during timing, and it ran no timing of its own. The candidate was the uncommitted generated X, R and G trees of the [pre-review freeze](evidence/pre-review/sources.txt). The policy base was `REVIEW.md` at main `6c656a22056df37da4103596ba31510b4801c0f6`, section "VM, runtime, lifecycle, values, or host bounds".

The reviewer was given the two stage diffs, the transition table, the X2f contract documents and ten rules to verify against the code. It was not given the author's conclusions. It worked on copies and wrote its own tests.

## First pass: the change

**No material defect** in state transitions, Stage B equivalence, tests, retention or public surface. Four minor findings and three notes. Each was fixed or recorded as a limit, and the affected qualification was rerun on a new freeze. The pre-review [qualification log](evidence/pre-review/G-qualification.txt), [case comparison](evidence/pre-review/focus-G.txt) and stage diffs are retained.

| # | Finding | Resolution |
|---|---|---|
| F1 | The two unscheduled race loops claimed to see both winners. In an ordinary build the seal won almost every time: 0 to 3 admissions per 3,000. Only the race build mixed them. | The competitor's head start now ranges from nothing to a yielded processor. The final ordinary run saw 947 admissions and 1,050 accepted transfers per 3,000, and the race runs about 2,600 to 2,700. The comment no longer claims more than the logged counts show. |
| F1 | No deterministic witness reaches the engagement step losing after the liveness check passed. No provider hook exists between the two. | Not fixable without a test hook in the implementation, which was not added. The branch is reached only by a real race. It is recorded as a limit. |
| F2 | The retry of the empty path under the root lock in `detach` was unreachable. Once the first attempt fails the root is engaged and can never be idle or sealed again. The comment and the architecture text described an interleaving that cannot happen. | Removed in both stages. The comment and [the transition table](architecture.md#linearization-points) now state the actual argument. |
| F3 | Scope storage that was never entered diverged from X on a call sequence no consumer makes: a second `End`, or `Complete` after `End`, panicked on a nil root where X returned nil and the expired error. | Both now return what X returned. `TestUnenteredScope` asserts it, and removing the guard makes that test fail. |
| F4 | Several rewritten paths had no execution in any suite: early `Release` through a scope, unlinking a non-head sibling, a second root terminal arriving during a drain, the guard's failed-`Iterate` exit, `Enter` returning false, and a scope-owned or lazy first admission against the root seal. | Eight witnesses were added, listed in [the qualification report](qualification.md#new-witnesses). Those that do not name the new entry method were first run against X, unchanged, as the oracle, and passed there. Three items of this finding stayed open until the second pass: concurrent terminals on an idle root, and two guard lines with no execution. |
| N1 | The root context's dynamic type is now `*lifetime.Root`. | Visible only through `%T` on a context from an internal package. X2f calls interface identity incidental. No change. |
| N2 | `TestEmptyRunAuthorityExpires` also passes on X, and one assertion accepted any error. | Correct: it is a contract witness for reuse, not a Stage A discriminator, and the report now says so. The assertion now requires the exact claim error, which X returns too. |
| N3 | Factory starts and opens were counted in one function, so they were not independent observations. | The comment no longer says independent. Tests that separate admission from opening use their own factories and channels. |

## What the reviewer ran

These are the reviewer's own checks, on its copies of the pre-review trees. They are not committed and are not part of the replay.

* A seeded sequential differential harness over the lifetime API, with failing, panicking and nested factories and releases: 100,000 seeds of 150 operations produced identical observable traces for X, R and G. A 40,000-seed variant also logged every provider context call in order and tried the root mutex inside every provider callback, factory and release: identical traces, and no callback ran under a root lock.
* A concurrent stress test of 300,000 iterations per tree with up to four workers against up to three concurrent terminals on fresh, result and resumed roots. It checked that no factory starts after a terminal returns, that nothing is in flight at return, one account custodian, one limit handoff and exactly-once release. It also ran under the race detector at two processor settings.
* A VM trace over seven queries, three optimization levels and two limits: byte-identical across X, R and G, and identical between X2f's scopes-disabled control and this one.
* The reviewer confirmed its harnesses detect a wrong watch order, a dropped result-custody check, a wrong unlink parent, a resumed root left idle and an engagement without the compare-and-swap.
* `go doc -all` over every non-internal package is identical for X and G.

## Second pass

The reviewer was given the final trees of the [campaign freeze](evidence/campaign-freeze/sources.txt), the report drafts, the raw samples and the summaries. It was read-only on everything committed and ran no timing. It recomputed the numbers with its own implementation of the pairing and quartiles, disassembled the timed executables, and repeated its harnesses on copies.

**The fixes are correct, and every reported number reproduces from the raw samples**: all 233 summary rows and all follow-up rows, with no mismatch. The recommendation was not challenged. The attribution text had one material problem and several minor ones. All are corrected in the report as it stands.

| # | Finding | Resolution |
|---|---|---|
| P1 | The scope decomposition did not decompose the campaign premium. Both of its rows included the deferred end, which the scopes-disabled control also pays, so "11 of 18 ns" and "under half" did not follow. It timed no 64-byte allocation, so it did not show why smaller was not faster. Its tool was missing from the freeze. | The claims were withdrawn. The diagnostic gained the control's baseline and a 64-byte allocation, was rerun at lower load and is frozen. [The section](performance.md#where-the-empty-scope-premium-is) now says the allocation is roughly half the premium or more, not isolated, and cites the campaign's own allocation-free scopes. Chunked placement is rejected on retention and shared state, not on size. |
| P2 | Stage B's gain on constant execution was given as its largest estimate, with a cause that does not execute on that path. | Reported as 3 to 7 ns across the five available estimates. The only executed source difference is the root's size class, and the cause is not isolated from code placement. |
| P3 | The scope premium on COUNT scan 8 is higher in G in two build sets. The follow-up paragraph omitted the duplicate run, which was slower in 14 of 16 rounds. The range was the campaign's only. | All three are now stated. The scan-row premium rose because the path without a scope got faster. The borrowed-row difference is described as specific to this pair of executables, with the opposite sign in the screens. The range is 15 to 21 ns. |
| P4 | The same-executable control does not bound differences between builds, which reach about 3% on short rows with no relevant source change. | [The method section](performance.md) now separates the two kinds of noise. [Second estimates](evidence/replicates.tsv) from the campaign's own samples are cited for the main claims, which they support. |
| P5 | "3% to 7%" on acquired paths overstated a single pair of builds with unexamined causes. | Now "2% to 7% in this pair of builds", with the causes not examined. |
| P6 | Stage A's saving was attributed to two locks only, and the reused session does resolve it. | Both corrected. |
| P7 | The load was recorded once per round, not per process. | Corrected in the report and the replay guide. |
| A1 | Stage B lost two inlinings on the scope path, which the report did not mention. | Now [stated](architecture.md#escape-and-generated-code) as an unisolated confound and bounded by observation. It was not repaired, because that would need a third freeze and a second campaign for about a nanosecond per scope. It is the first thing to try for whoever takes Stage B further. |
| T1 | Passing no enclosing scope from the guard went undetected by every suite. | `TestNestedTraversalIsEnclosed` added. It passes on X unchanged and fails under that mutation. |
| T2–T4 | One witness comment claimed more than it observed. One step of `TestScopeEarlyRelease` could not fail. The mutation table said "only" where a panic had hidden other tests, and could not be replayed. | The comment now says what is observed. The limit in that test is one. [`cmd/mutate`](cmd/mutate/main.go) replays the mutations, and the table carries the caution. |
| D1 | Three items of the first pass's F4 were still open, and the change record said four findings were fixed. | `TestIdleTerminalsHandOffOnce` covers concurrent terminals on an idle root. The two unexecuted guard lines are [recorded](qualification.md#paths-still-not-executed). The record now says three fixed and one a limit. |
| D2 | A tool missing from the freeze, and "each test keeps physical counters" was too broad. | Both corrected. |

The second pass also repeated the first pass's harnesses on the fixed trees: 60,000 seeds with identical traces for X, R and G, 200,000 stress iterations per tree, the race variants, and a VM trace equal to the first pass's. It confirmed that the engagement-loss branch now runs in ordinary builds.

## After the fixes

Only test files changed after the campaign, plus research tools and report text. The [final freeze](evidence/sources.txt) was requalified in full: the [focused suite](evidence/G/qualification.txt), [race selection](evidence/G/race.txt), broader comparison, migrated subset, API check, Linux/386 compilation, vet comparison, [ten mutations](evidence/mutations.txt) and the [oracle run on X](evidence/oracle-X.txt). Its timed executables, rebuilt at the campaign's path, have [the same hashes](evidence/rebuild.txt) as those measured, so no timing was repeated.

The second-pass corrections and the two witnesses they added have had the author's review only. The reviewer was not asked for a third pass.
