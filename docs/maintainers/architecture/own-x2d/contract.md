# Contract

These are the authority and private lifetime semantics the candidate
implements and the experiments test. Tests named `own/…` are in
[`experiments/own`](experiments/own). Tests named `qual/…` run on the
candidate VM and are in [`experiments/qual`](experiments/qual). Those that
run FQL scenarios do so at every optimizer level. Six that exercise results,
conversion and blocked factories compile at the full level only.

## Authority

| Rule | Semantics | Test |
| --- | --- | --- |
| Scope of authority | An execution context may acquire from the start of `vm.Run` until that run's terminal seal. It is not limited to the callback that received it. | `qual/TestCX01RetainedContextWithinExecution` |
| Expiry | Authority ends at execution sealing, private scope termination, the end of result conversion and standalone disposal. An expired authority refuses with `ErrExpired` before the factory runs. | `own/TestExecutionExpiryAndStaleContextAfterReuse`, `own/TestRetainedExpiredScopeRefusesBeforeOpen`, `own/TestResultInheritsPolicyAfterAcquisitionFreeExecution`, `own/TestStandaloneExpiresAtDisposal` |
| No revival | A context retained from one execution cannot acquire against a later execution of the same VM, and the later execution's account is untouched. | `qual/TestStaleContextAfterVMReuse` |
| Begin | Management begins inside `vm.Run`, so engine and direct VM callers are covered alike. | Every `qual` test uses the raw VM. `bench` runs both paths |
| No authority | An acquiring helper called with a context that carries no authority refuses with `ErrUnmanaged` before opening. Direct Go use is explicit through `sdk.Standalone`. | `qual/TestUnmanagedAndStandalone` |
| Go context semantics | Values, deadlines, cancellation, causes and `AfterFunc` of the caller's context are preserved. | `own/TestStandardContextBehaviourIsPreserved`, `own/TestDeadlineIsTheParents` |
| Derivation | A derived context carries the same authority and cannot widen it. `context.WithoutCancel` and a fresh deadline do not bypass the cancellation of the execution or of any enclosing scope. Replacing the context loses the authority. | `own/TestWithoutCancelCannotBypassExecution`, `own/TestNestedScopeCancellationRefusesDescendants`, `qual/TestCX03DerivationAndCancellationBypass` |

Attribution of an acquisition to the callback that made it is not enforced
inside one execution. A retained execution context spends the same limited
account, and everything it acquires ends at the same terminal.

## Admission

A slot is reserved before the factory runs. A missing, expired or cancelled
authority and a full account all refuse before opening, through native
functions, getters, helpers, nested scopes and third-party interfaces
(`qual/TestAdmissionLimit`, `qual/TestCX12ThirdPartyInterface`). A refusal is
an ordinary recoverable failure (`qual/TestCX04LimitRefusalIsRecoverable`).

`sdk.Transfer` offers the release duty of a resource that is already open.
There can be no refusal before the open, so on any refusal custody stays with
the caller and the release action is not run
(`own/TestTransferRefusalLeavesCustodyWithCaller`).

Numeric limits remain undecided. The prototype has a limit mechanism and a
research default of unlimited.

## Private lifetimes and publication

A duty lands in the innermost authority of the context the producer used. That
one rule decides every case.

| Case | Context the producer uses | Lifetime | Test |
| --- | --- | --- | --- |
| Published producer, native or capability method | The context it received | Published. Ends at the execution's failed terminal or at result disposal | `qual/TestPublication` |
| Traversal-local cursor | The context `Iterate` received | Private to the traversal. Ends at loop exit, on every exit | `qual/TestTraversalPrivateLifetime` |
| Cursor opened lazily on the first `Next` | The context `Iterate` received, kept by the cursor | Private to the traversal | Same, case "lazy cursor opened after Iterate returned" |
| Independently acquired row | The context that `Next` received | Published. Outlives its cursor | Same, case "independently acquired rows outlive their cursor" |
| Dependent view of an owned resource | None. It registers nothing | Lives and dies with its parent | `qual/TestSingleReleaseAuthority`, case "wrapper aliases" |
| Borrowed value | None | Never released by Ferret | `qual/TestCX05BorrowedOutlivesResult` |
| External destination | The context `New` received | Private until population succeeds, then published. A failed or panicking population releases it at once | `qual/TestExternalDestination` |
| Temporary provider-local work | A scope the provider opens with `sdk.Scope` | Ends when the provider's function returns | `qual/TestTraversalPrivateLifetime`, case "LENGTH with provider-local temporary work" |
| Independent lease | The context it received, keeping the `Grant` | Published. `Grant.Release` ends it early, once | `qual/TestIndependentLease` |
| Private duty that must escape | A scope context, then `Grant.Publish` | Published from that call on. Survives later errors and panics of the operation | `own/TestScopeIsPrivateAndPublishSurvives`, `own/TestPublishSurvivesPanic` |

Publication must happen before any alias of the resource escapes the private
lifetime. `Publish` after the scope has ended is refused.

The release action the producer registered is the only release authority. On
the migrated paths a consumer never closes a value because it implements
`io.Closer` (`qual/TestSingleReleaseAuthority`, with witnesses whose release is
not idempotent). The paths that still close by type are listed in the
[manifest](experiments/MANIFEST.md#producers-and-paths-not-migrated).

## Who opens a scope

| Consumer | Scope around | Representation |
| --- | --- | --- |
| VM `FOR` | The traversal, from `Iterate` to loop exit | Embedded in the iterator wrapper |
| `runtime.ForEach`, `ToList`, `ToMap` | The traversal | Allocated |
| SDK decode | Each source traversal | Allocated |
| `REVERSE`, `MERGE`, `SHUFFLE` | Destination construction and population | Allocated |
| A module's own consumer of its own interface | Whatever it needs, with `sdk.Scope` | Allocated |

All of them go through the same exact mechanism (review finding F1). A few
direct traversals are not scoped in the prototype
([limitations](qualification.md#limitations)). A consumer opens no scope
around Ferret-owned values, whose `Iterate` and `New` do not acquire: the
runtime's arrays, objects and ranges, and in the VM also the values it builds
for object literals, loop results, `SORT` and `COLLECT`. A consumer that opens
no scope is still safe. What the producer acquires is then published and ends
at the terminal, later than it could.

## Settlement

A terminal seals, then waits for every admitted action in its range, then
releases: private work before publications, the newest scope first, and
within one lifetime in the reverse of the order in which duties entered it.
Custody moves to a result only after the same wait.

A duty that `Publish` or `Commit` moved enters the enclosing lifetime at that
moment. It is therefore released before duties that were published earlier,
including ones accepted after it was first acquired
(`own/TestPublishedDutyIsOrderedByPublication`). A resource that others depend
on should be published before its dependents are.

| Guarantee | Test |
| --- | --- |
| A factory in flight at a terminal is waited for and its product is rolled back, never published | `own/TestSettlementBarrier`, `qual/TestBlockedFactoryAtVMTerminal` |
| A rollback, an early release or a nested scope end that is still running finishes before the resource it depends on is released | `own/TestSettlementBarrier`, eight blocked scenarios |
| The tests detect a missing barrier | `own/TestSettlementBarrierNegativeControl` |
| Each release action is attempted exactly once | `own/TestReleaseIsAttemptedExactlyOnce`, `qual/TestSingleReleaseAuthority` |
| A failing or panicking release does not stop the others | `own/TestReleaseFaultsAreIsolated` |
| A release action that leaves through `runtime.Goexit` does not block later terminals | `own/TestGoexitInReleaseKeepsSettlementBalanced` |
| Exited private lifetimes settle before subsequent work after a caught failure | `qual/TestCaughtTraversalFailureSettlesExitedGuards` |

Waiting can block. A factory that never returns blocks the terminal that waits
for it, because cancellation cannot force Go code to unwind. This is the cost
of never releasing a parent under a running dependent. For the same reason a
factory or release action must not end the scope or execution it was admitted
through: it would wait for itself.

When two parties end the same private lifetime, for example a scope's own
`End` and the terminal of its execution, one of them settles it. The other
returns at once without waiting, and release errors go to the one that
settled.

A cleanup failure during a caught unwind is not absorbed by the catch. The
prototype fails the execution with the original and the cleanup error joined
(`qual/TestCleanupFailureDuringCaughtUnwindFailsTheRun`). The reporting policy
is a maintainer decision ([decisions](decisions.md#outstanding-decisions)).

## Result and conversion

| Rule | Test |
| --- | --- |
| A result owns the publications and the admission policy of the execution that produced it, including when that execution acquired nothing | `own/TestResultInheritsPolicyAfterAcquisitionFreeExecution`, `qual/TestResultConversionKeepsOriginalPolicy` |
| Conversion authority is one-shot and expires explicitly | Same |
| Private work of a conversion ends with the conversion | `own/TestConversionPrivateWorkEndsWithConversion` |
| Results are independent and close in any order | `qual/TestCX08IndependentResults` |
| Closing a result twice is inert | Every successful `qual` scenario closes twice |
| A close during a conversion is refused whole and can be repeated once the conversion has ended | `qual/TestResultCloseDuringConversionCanBeRepeated` |

## Authoring

Ordinary scalar functions and capability methods are unchanged and know
nothing about resources. The forms below are the whole producer surface.
Working versions are in [`experiments/fixture`](experiments/fixture) and
[`experiments/extmod`](experiments/extmod).

```go
// A published resource-producing function or capability method.
func open(ctx context.Context, name runtime.Value) (runtime.Value, error) {
    conn, err := sdk.Acquire(ctx, func(ctx context.Context) (*Conn, func() error, error) {
        c, err := dial(ctx, name.String())
        if err != nil {
            return nil, nil, err
        }

        return c, c.Shutdown, nil
    })
    if err != nil {
        return runtime.None, err
    }

    return conn, nil
}

// A fresh iterator. Acquiring through the context Iterate received is the
// declaration. A borrowed iterator registers nothing.
func (t *Table) Iterate(ctx context.Context) (runtime.Iterator, error) {
    cur, err := sdk.Acquire(ctx, t.openCursor)
    if err != nil {
        return nil, err
    }

    return cur, nil
}

// An external collection factory. The backing is private to the construction
// until the consumer commits it.
func (l *ExtList) New(ctx context.Context) (runtime.List, error) {
    backing, err := sdk.Acquire(ctx, l.openBacking)
    if err != nil {
        return nil, err
    }

    return &ExtList{backing: backing}, nil
}

// Temporary provider-local work.
func (p *Provider) Length(ctx context.Context) (n runtime.Int, err error) {
    err = sdk.Scope(ctx, func(ctx context.Context) error {
        cur, err := sdk.Acquire(ctx, p.openCountCursor)
        if err != nil {
            return err
        }

        n, err = cur.Count(ctx)

        return err
    })

    return n, err
}

// An independent lease with early release.
view, grant, err := sdk.AcquireGrant(ctx, open)
// ...
err = grant.Release()

// A third-party interface. It forwards the context and needs no counterpart
// interface in Ferret.
func (b *Backend) Fetch(ctx context.Context, id string) (*Session, error) {
    return sdk.Acquire(ctx, b.open(id))
}

// Raw result conversion that acquires.
ctx, end, err := result.ConversionContext(parent)
// ... convert with ctx ...
err = end()

// Direct Go use outside Ferret.
ctx, dispose := sdk.Standalone(context.Background())
defer dispose()
```

## Contractual, not enforced

| Obligation | Consequence of breaking it |
| --- | --- |
| A producer acquires with the context it was given | With an unrelated context: `ErrUnmanaged`, nothing opened. With a retained context of the same execution: the duty is published instead of private and ends at the terminal |
| A producer publishes before an alias of a private resource escapes | The alias refers to a released resource after the private lifetime ends |
| The listed Ferret-owned types do not acquire in `Iterate` or `New` | Their acquisitions would be published instead of private. Safe, and late |
| A factory given to `sdk.AcquireCloser` does not return a typed nil pointer with a nil error | A duty is registered whose release panics on the nil receiver. It is reported as a cleanup failure |
| A consumer that wants prompt release opens a scope | Release at the terminal. Capacity is held until then |
| Host code does not compare the context it receives with the caller's by identity | The comparison fails. Values and cancellation are unaffected |
