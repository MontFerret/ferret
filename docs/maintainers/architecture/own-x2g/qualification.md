# Behavioral evidence

X2f is the reference. X, R (Stage A) and G (final) were generated, built and tested together on this host. X2f's pinned scripts, inventory tool and API checker ran unchanged from the pinned checkout. [Frozen sources](evidence/sources.txt) show the seven inherited trees have the digests X2f recorded.

## Nothing inherited was edited

Between X and G, exactly three inherited files differ and six files are new. Every inherited test, fixture and helper is byte-identical.

| File | Change |
|---|---|
| `pkg/internal/lifetime/boundary.go`, `acquire.go` | Stage A, then Stage B |
| `pkg/vm/guard.go` | Stage B: four anchored edits to the traversal carrier |
| `pkg/internal/lifetime/seal_test.go`, `pkg/xqualification/x2g_test.go` | Added by Stage A |
| `pkg/internal/lifetime/layout_test.go`, `scope_test.go`, `enter_test.go`, `pkg/xqualification/x2g_guard_test.go` | Added by Stage B |

The stage diffs, [X to R](evidence/stage-a.diff) and [R to G](evidence/stage-b.diff), are generated output. The driver refuses any other overlay collision.

## Focused suite

| Tree | Top-level passes | All cases | Race, three repetitions |
|---|---:|---:|---|
| X | 46 | 184 | pass, 132 top-level results |
| R | 57 | 207 | pass, 165 |
| G | 67 | 217 | pass, 195 |

[X](evidence/X/qualification.txt) · [R](evidence/R/qualification.txt) · [G](evidence/G/qualification.txt) · race [X](evidence/X/race.txt) · [R](evidence/R/race.txt) · [G](evidence/G/race.txt) · compatibility rerun [G](evidence/G/compat.txt)

[Case comparison](evidence/focus-G.txt): all 184 X cases, including subtests, exist in G with the same outcome. G adds 33 passing cases and nothing else differs. [R](evidence/focus-R.txt) adds 23. The race selection omits LiveChurn and Retention, as X2f's did. Both ran normally. The compatibility rerun passed its four tests on each tree.

## New witnesses

Tests that acquire keep physical counters for factory starts, live and peak resources and releases, apart from the ledger. Forced orders use `testing/synctest` or channels. No test sleeps. The first group came with Stage A. The second was added for Stage B after [review](review.md).

| Transition | Test | What it observes |
|---|---|---|
| First root acquisition, seal wins | `TestRootSealWins` over stop-then-detach, detach and end | The request is parked in a context method, after lookup and before reservation. The terminal completes and returns the exact limit. On resume the acquisition fails as expired. No account exists and no factory started. A repeated disposal finds nothing. |
| `Stop` is only the barrier | `TestStopSealsIdleRoot` | Both acquisition and checked transfer are refused after `Stop` alone, with zero starts. `Detach` then returns the exact limit, and a second `Detach` returns nothing. |
| First root acquisition, admission wins | `TestRootAdmissionWins` over the same three terminals | The factory is blocked after admission, with the root engaged and its account present. The terminal seals and then stays blocked through factory return and through the blocked rollback of the commit it refused. One start, one release, and nothing is handed off. |
| First acquisition, unscheduled | `TestFirstAcquisitionRacesTerminal` | 3,000 competitions with a varied head start. Whoever wins: at most one start, peak at most one, exactly one release if admitted, a committed publication present in the handoff, none live. No assertion depends on the winner. The final ordinary run admitted 947 and the race runs 2,634 to 2,715. |
| First checked transfer, both orders | `TestFirstTransferOrders` | Accepted first: the source is refused afterwards and policy close releases once. Terminal first: the transfer is refused and the source still releases exactly once. |
| First checked transfer, unscheduled | `TestFirstTransferRacesTerminal` | 3,000 competitions. Exactly one custodian and exactly one release each time. The final ordinary run accepted 1,050 and the race runs 2,632 to 2,680. |
| Concurrent terminals, never admitted | `TestIdleTerminalsHandOffOnce` | 2,000 rounds of four concurrent terminals on an idle root, one of them sometimes stopping first. Exactly one takes the limit, the others get nothing, and the root is ended with no account. |
| Resumed account | `TestResumedAccountIsEngaged` | A conversion root built from a policy that already holds a duty never takes the empty path: its terminal returns that account, the count is one and close releases it. |
| Refused admission | `TestRefusedAdmissionEngages` | An admission refused by the limit still engages the root. The terminal takes the joining path and hands off the unused account with nothing to release. |
| Changed terminal | `TestDisposalDetachesOnce` | Two disposals of a root holding one publication. One caller takes custody and waits for the blocked release callback. The other returns before that callback finishes. The callback runs once. |
| Retained authority, VM reuse | `TestEmptyRunAuthorityExpires` at None, Basic and Full | A resource-free run keeps its root context and an unused private context. After the run, after result close, and during and after a later acquiring run of the same VM, every acquisition, grant and transfer through the old contexts is refused as expired, and pairing the old private context with the new run's request is refused as an invalid claim. Zero opens. This is a contract witness: it passes on X too. |
| Layout | `TestScopeLayout` | Root and scope stay within 48 bytes on 64-bit targets and the limit stays a full `int`. |
| Scope-owned first admission | `TestScopeFirstAdmission`, eager and lazy, three terminals | The first admission of a root comes from a scope, or from a lazy read below it. Seal wins: expired, zero starts, nothing reaches the ledger. Admission wins: the root terminal stays blocked until the scope's factory returns, then releases it once. |
| Early release through a scope | `TestScopeEarlyRelease` | The root and a sibling scope are refused the claim. The owning scope releases once and a second release is refused. With a limit of one, the next acquisition succeeds only because the budget was freed. An ended scope is refused as expired. |
| Sibling unlink | `TestSiblingUnlink`, eight orders | Three sibling scopes end from the head, the middle and the tail. Each end releases only its own record, the count drops by one, and the root terminal releases whatever is left exactly once. |
| Second root terminal during a drain | `TestRootTerminalsShareOneDrain` | While the custodian is blocked in a private release, a second terminal also stays blocked. It then returns with nothing. One release. |
| Entered storage | `TestEnterNestsUnderEnclosing`, `TestEnterKeepsDestinationRule`, `TestUnenteredScope` | The structurally enclosing scope is the parent whatever the context carries, and it drains the nested scope first. Destination work is accepted only by storage entered as a destination, with the same error an opened scope gives. Storage never entered is inert. |
| Guard exit on a failed open | `TestOpeningFailureUnwindsGuard` at None, Basic and Full, single and nested | A source acquires privately and then fails in `Iterate`. The run returns that error, everything acquired by it and by the enclosing traversal is released once before the run returns, the saved contexts are expired, and the same VM runs again. The test observes the outcome, not which exit released the guard: the terminal unwind would release it as well. |
| Guard nesting | `TestNestedTraversalIsEnclosed` at None, Basic and Full | Two nested host traversals each acquire privately. The VM gives both the same request context, so only the guard's own stack makes the inner a scope of the outer. While the inner holds its duty, an early release through the outer context is refused as busy. Each resource is then released once. |

Result behavior needed no new case. `TestFirstConversionPublication`, `TestResultProtectedDuringConversion`, `TestCX09Conversion`, `TestResultConversionBarrier`, `TestMixedAttempts` and `TestEmbeddingRefusal` already start from a result with no prior ledger, and they pass unchanged.

The six Stage B witnesses that do not name the new entry method were also run unchanged against X, as the oracle for existing behavior. [They pass there](evidence/oracle-X.txt).

### Do the witnesses detect a broken transition?

[`cmd/mutate`](cmd/mutate/main.go) applies ten defects, one at a time, to a scratch copy of the final G and runs the focused suite. [All ten are detected](evidence/mutations.txt).

| Mutation | Detected by |
|---|---|
| Admission proceeds without engaging the root | 2 new and 14 inherited tests |
| A resumed account starts idle | `TestResumedAccountIsEngaged` and 4 inherited tests |
| `Stop` seals an engaged root without the lock | `TestScopeFirstAdmission`, `TestEmptyRunAuthorityExpires` and 8 inherited tests |
| An empty `Detach` hands off the limit every time | `TestRootSealWins`, `TestIdleTerminalsHandOffOnce`, `TestDisposalDetachesOnce` |
| A scope claims any private record | `TestScopeEarlyRelease` |
| A middle sibling's unlink drops the tail | `TestSiblingUnlink` |
| `Enter` ignores the enclosing scope | `TestEnterNestsUnderEnclosing`, `TestNestedTraversalIsEnclosed` |
| The guard passes no enclosing scope | `TestNestedTraversalIsEnclosed` |
| Unentered storage is not guarded in `End` | `TestUnenteredScope` |
| A lost engagement is ignored after a seal | `TestFirstAcquisitionRacesTerminal`, in most runs |

Read the lists with two cautions. Several mutations end in a panic or a deadlock that aborts the rest of their package, so a list names the tests that failed first, not every test that would. And the last detection is by chance. No deterministic test reaches the engagement step losing after the liveness check passed, because no provider hook lies between them. The unscheduled loop reaches it in most runs, four of six when tried, and then finds an unused account left on an ended root. That account is the mutation's only effect: the inherited liveness checks refuse a sealed root with the same error before any reservation or factory start.

From the fourth row down, no inherited test failed, subject to the first caution. The guard's use of the enclosing scope had no witness in either suite until the second review pass asked for one.

### Paths still not executed

Two lines of the changed guard run in no test of G, by [merged coverage](review.md#second-pass) of the focused and VM packages. One refuses a traversal whose context carries no authority, which a VM run always supplies. The other is the carrier reporting no scope, which happens only when scopes are disabled. Both are inherited logic with a renamed call. The second runs in the scopes-disabled control on every host traversal, where the fixtures' physical assertions and the reviewer's VM trace pass.

## Broader regression selection

| Run | Top pass / fail / skip | Leaf pass / fail / skip |
|---|---:|---:|
| B0, eight packages | 956 / 0 / 1 | 7,177 / 0 / 16 |
| X, same selection | 870 / 87 / 1 | 6,886 / 293 / 16 |
| G, same selection | 870 / 87 / 1 | 6,886 / 293 / 16 |
| M, migrated subset on X | 19 / 0 / 0 | 122 / 0 / 1 |
| MG, migrated subset on G | 19 / 0 / 0 | 122 / 0 / 1 |

Equal totals are not the evidence. [`cmd/regress`](cmd/regress/main.go) compared the raw X and G runs case by case: [7,743 cases identical](evidence/regress-suite.txt) in identity, outcome and normalized failure text, zero differences. The [migrated runs](evidence/regress-migrated.txt) match on all 133 cases. X2f's pinned inventory tool, run on G's raw output, reproduces [X2f's committed inventory](https://github.com/MontFerret/ferret/blob/bf7fc3f25af78b77f440b6dac0f16007ea09a05f/docs/maintainers/architecture/own-x2f/evidence/regressions.tsv) byte for byte, as it does for the local X run. No platform drift appeared between X2f's Linux record and this host.

G therefore fixes none of X2f's 87 failing top-level tests and adds none. X2f's dispositions of those failures stand unchanged. Raw output: [X](evidence/X/X.jsonl.gz) · [G](evidence/G/X.jsonl.gz) · [M](evidence/X/M.jsonl.gz) · [MG](evidence/G/M.jsonl.gz).

## Public surface

X2f's pinned checker ran against alpha.64, B0 and each candidate. [The G report](evidence/api-G.txt) equals [the X report](evidence/api-X.txt) except for test durations.

* The compiled export digest of G is identical to X's: 1,759 entries, `cabf2bc3…eaae12`.
* The only removals relative to alpha.64 are still `Result.AdoptValue`, `Result.AdoptCloser` and `Materialized[T].Closers`.
* The released author examples and the cooperation catalog compile and pass against G.
* The minimum language version is unchanged. `go.mod` is not touched by either stage.

Every change is inside `pkg/internal/lifetime` and the unexported VM guard. No error value, message or author obligation changed.

## Other targets and static checks

* **Linux/386:** production packages build, the affected packages vet, and their test binaries compile for X and for G. The tests were not executed on a 32-bit target. `Root` holds an `int`, pointers, a mutex and an `atomic.Uint32`, with no 64-bit atomic, so it has no alignment requirement that 32-bit targets could break.
* **Vet:** the generated G tree reports the same four findings as X in the packages X2f checked, all in inherited debugger sources.
* **Research module:** `go test -count=1 ./...` and `go vet ./...` pass. The analyzer test reproduces three of X2f's committed summaries from X2f's committed raw samples, byte for byte.

## Skipped or limited

* No test ran on a 32-bit target, and no Linux run of G exists.
* The race detector ran the focused selection only, as in X2f.
* The debugger, streams, arbitrary bytecode and broader provider migration remain outside the evaluated routes, exactly as X2f left them.
