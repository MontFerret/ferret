# Qualification

Three bodies of evidence, reported per build: the protocol's own tests, the
VM-level scenarios, and the baseline's own regression suites. Only B4 is
a candidate. B1, B2 and B3 are diagnostic controls, and their failures are
enumerated, not presented as passes.

| Build | Protocol tests | VM scenarios, race detector | Baseline suites, 84 packages |
| --- | --- | --- | --- |
| B0 | n/a | n/a | 84 pass |
| B1 | n/a | 13 of 21 pass | 83 pass, 1 test fails |
| B2 | n/a | 18 of 21 pass | 83 pass, 1 test fails |
| B3 | n/a | n/a | 79 pass, 18 tests fail, 49 not run |
| B4 | 44 pass | 21 of 21 pass, in each of S0 to S3. 13 of 21 with scopes off | 74 pass, 48 tests fail, 49 not run |

The protocol tests are independent of the build
([output](experiments/evidence/own-tests.txt)). Scenario output is
[`qual-b1.txt`](experiments/evidence/qual-b1.txt),
[`qual-b2.txt`](experiments/evidence/qual-b2.txt) and
[`qual-b4.txt`](experiments/evidence/qual-b4.txt), with the counts in
[`tests-summary.txt`](experiments/evidence/tests-summary.txt). Suite output is
`experiments/evidence/regress-b*.txt`, summarized in
[`regress-summary.txt`](experiments/evidence/regress-summary.txt). Every
failing and every excluded test is listed by name and cause in the
[manifest](experiments/MANIFEST.md).

## Method

Witness resources are not idempotent. Every release attempt is counted and a
second one is recorded in an ordered event log, so a duplicate close cannot be
absorbed. Assertions are on physical state and on the order of events, for
example that `release:cursor` precedes `probe:after`, and not on totals alone.
Concurrency tests use channel barriers: the test holds an action inside its
factory or release and observes what the rest of the system does meanwhile.
A negative control removes the settlement barrier and requires the same
witnesses to report the violation.

The FQL scenarios run at optimizer levels none, basic and full. Six VM tests
run at the full level only: counterexamples 3, 5 and 8, result close during a
conversion, result policy, and the blocked factory at a VM terminal. Tests
named `own/…` are below the VM and have no optimizer level or scope mode. On
B4 the VM tests run once per scope representation: S3 by default, and S2, S1 and S0 through
`OWNX2D_SCOPE`. With scopes switched off they must fail, which is the negative
control for the scenarios themselves
([summary](experiments/evidence/tests-summary.txt)).

## Required scenarios

| Scenario | Outcome on B4 | Test |
| --- | --- | --- |
| Concurrent unrelated acquisition during traversal initialization | Not captured and not released by the traversal. It stays published and ends with the result | `qual/TestConcurrentUnrelatedAcquisitionDuringIterate`, `own/TestConcurrentUnrelatedAcquisitionIsNotCaptured` |
| Nested scope cancelled while the execution remains active | Descendant admission refused before opening, including through `WithoutCancel` | `own/TestNestedScopeCancellationRefusesDescendants` |
| Acquisition through a retained expired scope | Refused before opening | `own/TestRetainedExpiredScopeRefusesBeforeOpen`, `qual/TestCX01RetainedContextWithinExecution` |
| Empty traversal scope followed by lazy cursor acquisition | Supported. The scope stays open for the whole loop, so a cursor opened on the first `Next` is private to the traversal | `qual/TestTraversalPrivateLifetime`, `own/TestLazyAcquisitionThroughOpenScope` |
| Borrowed closable self-iterator | Never closed by a traversal, in `FOR`, `COUNT`, `TO_ARRAY`, SDK decode or as a result | `qual/TestSingleReleaseAuthority` |
| Fresh non-idempotent closer | Exactly one release attempt | Same |
| Independently acquired row escaping a cursor | Usable after cursor disposal, released with the result | `qual/TestTraversalPrivateLifetime` |
| Failed external destination population | Released at the failure, before subsequent work, also after partial mutation, for `REVERSE`, `MERGE` and `RANDOM::SHUFFLE`. A panic fails the execution, and the destination is released once before `Run` returns | `qual/TestExternalDestination`, `own/TestFailedPopulationRollsBackPromptly` |
| Blocked dependent rollback during handoff | Handoff waits. The parent stays open until the rollback returns | `own/TestSettlementBarrier` |
| Blocked early release during final disposal | Disposal waits, then releases in reverse order | Same |
| Caught nested traversal failure | Exited guards settle innermost first and before subsequent work. Enclosing traversals stay open | `qual/TestCaughtTraversalFailureSettlesExitedGuards` |
| Result conversion after an acquisition-free execution | Admitted against the original limit after the default changed and the VM was reused | `qual/TestResultConversionKeepsOriginalPolicy` |
| Stale context after VM reuse | `ErrExpired`, no factory started, later account untouched | `qual/TestStaleContextAfterVMReuse` |
| Unknown third-party interface | Acquires, lends and scopes through a standard context with no counterpart interface and no VM dispatch | `qual/TestCX12ThirdPartyInterface` |

## OWN.X2c counterexamples

The twelve counterexamples are defined in the
[Fable study](https://github.com/MontFerret/ferret/blob/83f60f7c4c3a42411465ca01e7db3046da068d9a/docs/maintainers/architecture/own-x2c/counterexamples.md).
All twelve hold on B4.

| # | Counterexample | Test on B4 |
| --- | --- | --- |
| 1 | Context saved by one callback, used by another | `qual/TestCX01RetainedContextWithinExecution` |
| 2 | Retained context used after completion and VM reuse | `qual/TestStaleContextAfterVMReuse` |
| 3 | Derivation and cancellation bypass | `qual/TestCX03DerivationAndCancellationBypass` |
| 4 | Nested indirect acquisition at exhausted capacity | `qual/TestAdmissionLimit`, `qual/TestCX04LimitRefusalIsRecoverable` |
| 5 | Borrowed application resource from a custom capability | `qual/TestCX05BorrowedOutlivesResult`, `qual/TestSingleReleaseAuthority` |
| 6 | Fresh and borrowed cursors on normal and exceptional exits | `qual/TestTraversalPrivateLifetime`, `qual/TestCaughtTraversalFailureSettlesExitedGuards`, `qual/TestCX06CancelledTraversal` |
| 7 | Published acquisition followed by a setter error or panic | `qual/TestPublication` |
| 8 | Independent raw results disposed in either order | `qual/TestCX08IndependentResults` |
| 9 | Conversion acquiring after VM reuse | `qual/TestResultConversionKeepsOriginalPolicy` |
| 10 | Blocked dependent factory racing terminal disposal | `qual/TestBlockedFactoryAtVMTerminal`, `own/TestSettlementBarrier` |
| 11 | Expired authority retaining large parent data | `own/TestExpiredExecutionContextRetainsNoLedger` and [`retention.txt`](experiments/evidence/retention.txt) |
| 12 | External custom interface acquiring resources | `qual/TestCX12ThirdPartyInterface` |

Counterexample 6 changed status. In OWN.X2c a cursor was released at loop exit
only "where the consumer brackets" and a caught failure released late. On B4
every evaluated consumer scopes, and a caught failure settles before the
program continues.

## Review findings

| Finding | Resolution on B4 | Evidence |
| --- | --- | --- |
| F1 Inconsistent traversal attribution | One mechanism in the VM, `ForEach`, `ToList`, `ToMap`, SDK decode, `COUNT`, nested traversal, `REVERSE`, `MERGE` and `SHUFFLE`. `ToMap` is scoped by the patch and not exercised by a scenario. Sequence capture does not exist in the protocol | `qual/TestTraversalPrivateLifetime`, `qual/TestExternalDestination` |
| F2 Nested cancellation | Admission checks every enclosing authority's own parent context | `own/TestWithoutCancelCannotBypassExecution`, `own/TestNestedScopeCancellationRefusesDescendants`, `own/TestCancellationDuringFactoryRollsBack` |
| F3 Incomplete settlement barrier | Pending actions are counted per account and per scope. Terminals seal, wait, then release | `own/TestSettlementBarrier` with eight blocked scenarios, its negative control, `qual/TestBlockedFactoryAtVMTerminal` |
| F4 Duplicate cleanup | No consumer closes by `io.Closer` on the evaluated paths. B2, which still does, records the double releases | `qual/TestSingleReleaseAuthority` passes on B4 and fails 11 cases on B2 |
| F5 External destination rollback | Private until `Commit`. A failure releases at once. A panic fails the execution and releases before `Run` returns | `qual/TestExternalDestination` |
| F6 Result policy preservation | Policy word copied at handoff | `own/TestResultInheritsPolicyAfterAcquisitionFreeExecution`, `qual/TestResultConversionKeepsOriginalPolicy` |

## Control builds

B1 has no private scopes. It fails the eight scenario groups that need one:
traversal lifetime, caught failures, cleanup failure during a caught unwind,
single release authority, destination rollback, concurrent attribution,
retained scope contexts and scoped standalone traversal. B4 with scopes
switched off fails the same eight. This is the expected behaviour of execution authority
alone: safe, and late.

B2 fails three groups, all because the legacy mechanisms still run beside the
new owner. Closer inference releases registered cursors a second time and
closes borrowed self-iterators. A failure caught across a UDF frame leaves the
exited traversal to the legacy deferred queue, which runs at the end of the
execution. And a cleanup failure during a caught unwind is reported only by
B4's traversal guards, which B2 does not have. Removing the superseded
mechanisms is what makes B4 pass.

## Baseline regression suites

The baseline's 84 packages run on every build. Tests are never deleted and no
assertion was changed. On B3 and B4 the suites are built with the tag
`ownx2d_stripped`, which excludes 49 functions, 48 tests and one benchmark,
that reference removed tracker symbols.

| Build | Result | Cause of the failures |
| --- | --- | --- |
| B1, B2 | 1 test fails | The fixture compares the context it receives with the caller's by identity |
| B3 | 18 tests fail, 49 functions not run | Every failure asserts that a host closer was closed. Nothing closes it once the tracker is gone. The 49 are white-box tests of the removed tracker types |
| B4 | 48 tests fail, 49 functions not run | The 18 of B3, the identity test, and 29 tests whose fixture cursor, destination or explicitly closed value was released only by closer inference |

B4 fails more baseline tests than B3 because it removes a second mechanism.
The baseline's fixtures are plain closers that rely on being discovered. B4
migrates the consumers and leaves the fixtures as they are, so each of these
failures is a producer that has not been migrated, not a resource that the
candidate mishandles. Two checks on an earlier revision of B4, which failed 44
of the 48, support that reading. Restoring the removed inference closes on a
scratch copy fixed the tests attributed to them in the six packages that
contain a test failing only on B4. And fixtures that register through `sdk.Acquire` were released
exactly once on those paths. Three failures are different in kind: the
debugger test and the two stream tests exercise paths the prototype did not
migrate. They fail on B3 as well, so the evidence does not separate them from
the tracker's removal. The remaining four tests execute `OpClose` on a plain
closer in hand-written bytecode and pass again with the type-based arm
restored.

This is a classification, not a pass. No failing baseline test was migrated
and rerun, and the candidate's behaviour on those 48 tests' later assertions
is unobserved.

The [manifest](experiments/MANIFEST.md) lists every failing test with its
cause and every function that was not run.

The size of this list is itself a finding. Reconstruction has to migrate every
producer that today relies on discovery, including test fixtures across ten
packages ([decisions](decisions.md#outstanding-decisions), E6).

## Limitations

| Area | Limitation |
| --- | --- |
| Debugger | Not migrated and not qualified. A debug run begins no execution, so an acquiring producer fails with `ErrUnmanaged` under the debugger, and a traversed cursor has no release path there |
| Streams | Not migrated. A subscription is released only by an executed `OpClose`, so it is not released on cancellation or on a read panic. A subscription that also registers receives two release signals on success |
| Engine output and materialization | Not qualified by this study's scenarios. The scenarios run on the raw VM. The engine appears in the benchmarks and in the baseline suites only |
| Collectors and sorters | No longer closed. They hold no resources in the baseline. Not qualified for a host collector that would |
| Remaining direct traversals and constructions | `runtime.ToInt` and `runtime.ToFloat` over a collection, the codec iterator and `POP` are not scoped. What a producer acquires there is published and released with the result, not at the end of the operation |
| Factories | Qualified for `REVERSE`, `MERGE` and `RANDOM::SHUFFLE` through the fixture's external list and map. Other stdlib constructions are untested |
| Panics | A panic in a host function is not catchable in FQL and fails the execution. Its cleanup is therefore the abort, tested at the protocol level and for a panicking destination. A panicking cursor inside a caught range is not a separate case |
| Release order after publication | A published or committed duty is ordered by when it entered the enclosing lifetime, not by its first acceptance ([contract](contract.md#settlement)) |
| Fast-path exactness | Tested in both orders deterministically and by an undirected race. There is no negative control that breaks the fast path and shows the tests detect it |
| Providers | Qualified with the study's fixtures and one stand-in third-party module. No real provider was migrated |
| Coverage lost to exclusion | Cell-handle preservation, tail-call window reuse and pool behaviour were covered by white-box tests that also needed tracker symbols. They are not run on B3 and B4 |
| First failed assertion | A failing baseline test stops at its first failure. Later assertions in those tests are unobserved on B4 |
| Audit runs | The revert experiments and positive controls behind the classification were run on scratch copies and are not committed evidence |
| Race detector | The protocol tests and the VM scenarios run under it. The baseline suites in `regress` do not |
| Platform | One machine, Darwin on arm64, Go 1.27. No hosted campaign |
| Limits | The admission mechanism is tested. No numeric limit was chosen or evaluated |
