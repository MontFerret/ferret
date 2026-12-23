# OWN.X3 draft · host acquisition through raw disposal

This branch is a Go source migration preview. The [Beta specification](resource-ownership.md)
and release defaults remain unchanged. The implementation follows
[K1–K4 and F4/F5](https://github.com/MontFerret/ferret/blob/76c2c3116f0453cebab9b7ec9bd1b974e6e5f18c/docs/maintainers/architecture/own-x2k/README.md)
for an explicitly selected host path. It introduces no FQL syntax.

## Choosing the path

Use `vm.NewWith(program, vm.WithResourceLimit(n))` with a positive integer
to select managed host calls in normal `Run`. Choose the limit for the
application. Three is a test input. Each live run or detached result has its
own budget. Pending opens, private work, live publications and releases in
progress each hold their slot until settlement. The limit counts duties,
regardless of byte size, number of aliases or provider fan-out.

Without this option, callbacks receive a direct context and the default VM
retains its register and frame cleanup rules. The native engine and retained
debug execution stay on their existing paths. [OWN.X3b](#managed-traversal-in-ownx3b)
extends the opt-in path to compiled `FOR` loops and standard `count()`.
[OWN.X3c](#managed-event-waits-in-ownx3c) covers compiled event waits.
[OWN.X3d](#managed-collection-construction-in-ownx3d) covers four standard
collection builders. Other producers, provider migration, codecs, engine
delivery and bytecode migration remain separate. Activation and performance
decisions remain open. Do not enable this option for arbitrary unmigrated
modules. See the [ownership coverage report](own-x3e-coverage.md) for the
executable cases and integration limitations.

## Migrating producers

The Go signatures change across this draft, even with activation off.
`runtime.Function`, `Function0` through `Function4`, `sdk.Bind` and `Bind0`
through `Bind4` take ordinary `context.Context`. Keep the existing names,
overloads and registration. Pass the request through wrappers, including
compat adapters. A scalar or borrower needs no ownership call.

```go
func load(ctx context.Context, path string) (*sdk.HostValue[*os.File], error) {
    return sdk.Acquire(ctx, func(context.Context) (*sdk.HostValue[*os.File], func() error, error) {
        f, err := os.Open(path)
        if err != nil {
            return nil, nil, err
        }
        return sdk.NewHostValue(f), f.Close, nil
    })
}
```

The slot is reserved before the factory starts. Guard partial work until the
factory returns the action. The SDK rolls back a supplied action even if the
factory also returns an error. A successful call publishes the action before
the producer can return the view, invoke a setter or send a message. A setter
can store an alias and still fail. Publish before invoking it.

* For a fresh type that already supplies a canonical handle, rename the old
  two-result factory helper to `sdk.AcquireManaged`. `sdk.AcquireHost` still
  accepts fresh Go closers. Both leave a factory's partial work with its
  producer on error or panic. See the [compiled examples](resource-ownership-examples.md).
* Offer an existing exclusive handle with `sdk.Transfer(ctx, handle)`.
  Construct `runtime.NewAcquisition(release)` only once per independent duty.
  Copies share the claim. The numeric ID is diagnostic. Reoffering an
  accepted claim to its live owner is free even at capacity.
* Keep loans with their lender. The enabled path treats host return values as
  data, including closers at the root and inside arrays. An unchanged
  producer that opens a fresh file and simply returns it can leak the file.
  Neither a graph walk nor a finalizer repairs that producer.
* A plain direct call lacks authority. For explicit direct ownership use
  `ctx, end, err := sdk.Standalone(parent, n)`. Check the error, arm cleanup
  before invoking the producer and handle the first `end()` error.
  `sdktest.ManagedScope` retains its isolated, per-invocation test semantics.
* Check `sdk.ErrMissingAuthority`, `sdk.ErrExpiredAuthority` and
  `sdk.ErrResourceLimit` with `errors.Is`. Both authority errors also match
  `runtime.ErrOwnershipUnavailable`. Cancellation preserves the Go sentinel
  and distinct cause. None of these pre-open refusals starts a factory.

## Lifetime and handoff

Compared with [Beta's call capability](resource-ownership.md#runtime-and-sdk-interface),
the draft binds one execution permit at the first host call, fresh
cursor admission or event wait. A context saved during A can spend the last
slot during B in the same run. B then sees a full account. Use the current
request and join workers before returning.
Deriving a Go context can add cancellation restrictions. Masking request
cancellation cannot remove the issuer's cancellation. The issuer seals and
joins transfers, factories and their rollbacks before handoff or failure
cleanup. A blocked provider can therefore block completion.

A nested managed run inherits request values, deadline, cancellation and
cause, and supported `AfterFunc` behavior. Only registered callbacks receive
the inner execution permit. A property getter using its supplied context
receives `sdk.ErrMissingAuthority` from `sdk.Acquire` before the factory
starts, even after a registered callback has run. The getter cannot spend
the surrounding caller's slots. Fresh traversal still requires its original
capability.

On success the existing ledger and budget move together to the raw result,
including for an empty handoff or a scalar root. VM reuse and VM close leave
that account alone. Each managed result is independent even with the
benchmark-only handle reuse option. Keep external lenders alive through the
last dependent use and close each result yourself.

| Phase in the [file regression](../../../test/integration/vm/ownership_test.go) | Observable outcome |
| --- | --- |
| Attempt 1 | Open A, retain its view through an opaque write, return an error. |
| Retry | Read A, open B, discard its view and return 7. Two calls, one write. |
| Reuse | The same VM returns 8. Closing that result and the VM leaves A and B readable. The first run's permit stays expired. |
| Conversion | Open C. A fourth open starts zero times. Busy close keeps 7 visible. The converter returns its original error and no output. |
| Disposal | Invalidate the root, attempt C, B, A once each, leave the direct and wrapped loan live. Recursive and later close return nil. |

## Managed traversal in OWN.X3b

Compile source with a compiler that emits the [managed loop markers](runtime.md#resource-ownership).
Retain program metadata when caching programs. Older programs without
markers use legacy loop ownership until recompiled. Standard `count()`
needs no marker.

Declare a new checkout with `runtime.FreshCursor`. Its factory owns partial
work until a successful return. The traversal reserves a slot before the
factory starts and holds it through commit, rollback and physical release.
A canonical acquisition takes precedence over a plain `Close` method.
The traversal leaves foreign and already settled claims alone.

A declared `runtime.BorrowedCursor` and an undeclared `Iterate` result are
loans to managed loops and standard count, even through nested SDK wrappers.
Both work at capacity. The lender keeps the iterator alive and owns its
release. A measurable iterable still supplies its length without a scan.

A registered function can pass its original context as the scope of
`runtime.OpenScopedCursor(scope, request, source)` and use a derived I/O
request. Defer `cursor.Close()` on success and settle the cursor before
returning. A cursor the function abandons keeps its slot until the run ends.
Terminal cleanup then revokes admission and settles every committed cursor
still open, newest acquisition first, so one abandoned inside a loop body is
released before that loop's own cursor. Its release faults follow the
[terminal fault rules](#errors-and-reporting). A later `Close` returns nil.
A `Close` that races the settlement can return `ErrOwnershipUnavailable`,
as any settlement after a concurrent drain does; the release still happens
once. The issuer
still joins operations that are opening or rolling back. See the
[abandonment tests](../../../pkg/vm/managed_traversal_abandoned_test.go).
The original issuer and the request can each prevent admission.
Passing only a derived context as the scope loses the cursor capability.
Implicit `OpenCursor` and `ForEach` calls cannot use this VM capability.
The registered function can still use `sdk.Acquire` on its derived request.
Both requests charge the same account.

Managed `FOR`, count and the [shared traversal helpers](../../../pkg/internal/ownership/cursor.go)
isolate the request passed to `Length`, `CursorGrant`, factories, `Iterate`,
`Next` and predicates. This also applies to loans, ordinary Go context
wrappers and `sdk.WithPrivate` inside a managed VM call. Callbacks retain
request values, deadlines, cancellation and its cause. They cannot use the
host's or private operation's SDK authority. The private operation can
still use its own context for temporary acquisitions.

For example, a private `Includes` scan can call `collections.Count` from
its iterator's `Next`. The inner count borrows both declared and undeclared
loans even though its request is already isolated. The outer scan still
closes its own undeclared closable iterator once. Neither callback can spend
the private operation's slot. A fresh scan still needs the original VM
issuer. See the [nested traversal tests](../../../pkg/vm/managed_traversal_nested_test.go).

The VM rule stops at a direct call, an independent `sdk.Standalone` scope
or a result conversion. It covers only callbacks reached through the shared
helpers. For example, `sdk.ToSlice` passes its own context directly to
`Length` and its mapper.

```fql
LET a = (FOR x IN @src LIMIT 1 RETURN bodyx(x))
RETURN [a, keepx()]
```

With a one-slot limit, a fresh cursor holds that slot in `bodyx` and
during its own release. `keepx` can reuse the slot for a publication.
A row backed by reusable storage must be copied or independently leased
before it escapes. An explicit lease through `sdk.Acquire` in the body
requires a second slot and lives until result close, across VM reuse and
shutdown. Returning a closable row alone grants no lease.

An explicit close failure is an operation error even after ordinary EOF.
A cancellation sentinel returned only by close remains catchable while the
query is live. A catch preserves its FQL fallback and reports any known
cleanup fault that lost its return channel before continuing or retrying.
A cleanup handler that rethrows keeps the original diagnostic and span.
If the surrounding event subscription fails to close, its fault follows
the read and any cursor fault in physical release order, including when
the iterator was lent or the cursor closed successfully. A genuine catch reports these
unassigned faults once before the next attempt. See the
[cleanup order tests](../../../pkg/vm/managed_traversal_cleanup_test.go),
[loop and recovery tests](../../../pkg/vm/managed_traversal_test.go),
[scope and rethrow tests](../../../pkg/vm/managed_traversal_boundary_test.go)
and [capacity and lease tests](../../../pkg/vm/managed_traversal_capacity_test.go).

## Managed event waits in OWN.X3c

In a managed run, a single event wait and each arm of `ANY` or `ALL`
resolve the [stream grant](../../../pkg/runtime/stream_grant.go) once.
An observable without a declaration opens a fresh subscription through
`Subscribe`. A `runtime.FreshStream` factory or an undeclared subscription
requires a free slot before it starts. A `runtime.BorrowedStream` can run
at capacity. The lender keeps it alive and owns its release.

```fql
LET event = WAITFOR EVENT 'a' IN srcx() WHEN checkx(.)
RETURN event + keepx()
```

With one slot, a fresh subscription keeps the account full during setup,
the predicate and physical release. If the event is 5 and `keepx` publishes
7, the result is 12. The publication keeps that slot until result close.
A fresh count cursor, `FOR` cursor or second subscription inside the wait
requires a second slot. A denied factory never starts, including on retry.
See the [one-slot and recovery tests](../../../pkg/vm/managed_wait_recovery_test.go).

The producer receives the I/O request without SDK admission rights. Setup
is concurrent across arms. The trigger runs only after every arm is ready.
Reading starts after the trigger. A managed single wait passes a cancellable
child of the isolated request to `Read`. It keeps that reader through filtered
messages. A queued message can be received without starting a timer. The
receive still observes caller cancellation. If the queue is empty or another
reader wins the message, `Next` uses the full per-receive timeout.

On every exit, including retry, unwind and panic, the guard ends the read
before settlement. If the caller's `Done` has closed, the guard waits for
the reader to inherit the caller's error and exact cause. Otherwise it
cancels the reader locally, leaving the caller live. Neither path closes a loan.
See the [single-reader cancellation tests](../../../pkg/vm/managed_wait_single_cancellation_test.go).
The provider must stop its own forwarding workers when the read ends.
Ferret can signal them but cannot join them through the stream interface.

Groups share one deadline, `ANY` accepts the first qualifying event and
`ALL` returns values in declaration order. A matched `ALL` arm or exhausted
arm retires as soon as its reader exits. A loan also ends its local read.
If the caller's `Done` has already closed, group workers stop starting
receives. Before settlement, the guard waits for both worker exit and
reader cancellation. This preserves the deadline error, its cause and
queued loans even when child notification is delayed.
See the [deadline propagation test](../../../pkg/vm/managed_wait_deadline_test.go).

A single wait checks cancellation after registering the child, before
entering `Read`, and again before each receive. A group worker
checks before each receive, including after forwarding a message. If
cancellation has completed at those checks, the reader leaves the next
message with the lender. A receive that races a new cancellation follows Go's
select rules. A canceled single wait preserves the cancellation error and
its caller cause even when the next queued message carries an error.
See the [receive-boundary tests](../../../pkg/vm/managed_wait_canceled_receive_test.go).

Setup failure stops new starts and joins launched work. A late successful
factory retains its charge through rollback. Accepted fresh arms still live
at group exit settle newest commit first. Each uses its canonical acquisition
when present, otherwise its stream close. The reader shares this obligation.
Keep provider work cooperative with cancellation. Ferret cannot force a
blocked callback to return.

On caller cancellation during group setup, the coordinator skips canceled
admissions and adds the cancellation sentinel and cause only if missing from
the combined work errors. Providers can each return the same sentinel or
cause. Those occurrences remain in declaration order, and each independent
rollback or release failure survives even if it has the same identity.

An ordinary subscription close failure can select the operation's error
handler. During recovery, secondary release faults follow the original work
diagnostic on rethrow or reach the reporter before retry or fallback. Each
attempt contributes at most once, even if two releases return the same error.
See the [commit and rollback tests](../../../pkg/vm/managed_wait_setup_test.go),
[single-reader tests](../../../pkg/vm/managed_wait_single_test.go),
[recovery boundaries](../../../pkg/vm/managed_wait_single_boundary_test.go),
[caller recovery](own-x3e-coverage.md#caller-recovery-in-ownx3e4),
[group reader tests](../../../pkg/vm/managed_wait_reader_test.go) and
[close and cancellation tests](../../../pkg/vm/managed_wait_close_test.go).

## Managed collection construction in OWN.X3d

For `collections::reverse`, `random::shuffle`, `object::merge` and
`object::merge_deep`, declare independently closable backing with
[`runtime.ManagedDestination`](runtime.md#collection-construction-and-migration).
This also covers `reverse`, `merge` and `merge_recursive` and both merge
argument forms. The first map supplies the destination factory. String
reversal, an empty list of maps and mutable merges need no destination grant.

Only the registered builders project the original callback's execution
permit into `runtime.BuildCollection`. An arbitrary host calling that helper
directly cannot start a managed opener, even with its original request.
The host can still call `sdk.Acquire` before or after the build, but not
inside its declaration, opener or population. The builder passes isolated I/O
requests to argument inspection, declarations, openers and collection
methods. A custom `ForEach` can supply per-item values and cancellation
without giving the next copy or write callback access to a saved host
binding. A provider that detaches its request can delay a blocking write.
The execution still checks its own cancellation before publication.

Reserve once before the declared opener. The factory owns partial work on
open failure. After it succeeds, the builder keeps the slot through private
population and any rollback. Publication moves the same duty to the execution
before the destination escapes. Keep borrowed sources and elements alive
independently. Even a scalar result retains the published duty until disposal.
See the [file and cancellation tests](../../../pkg/vm/managed_construction_test.go).

In the [overlap test](../../../pkg/vm/managed_construction_overlap_test.go),
a cursor and a subscription already occupy two slots. A third admits the
managed list. After the predicate accepts event 5, the subscription and
cursor release, so two host calls can each publish 7. The result is 19
and conversion sees a full account. Disposal releases both publications
newest first and then the list. With two slots the managed opener never
starts and a plain list still succeeds. On a failed write, rollback precedes
subscription and cursor cleanup. The [recovery tests](../../../pkg/vm/managed_construction_recovery_test.go)
cover reporting before retry or fallback and reuse after a fault.

## Migrating result consumers

`Result.AdoptValue`, `Result.AdoptCloser` and `Materialized[T].Closers` are
removed on this branch. Update keyed and positional literals. A pure
converter returns `vm.Materialized[T]{Value: v}, nil`. Its caller gets
`v, nil` from `vm.Materialize` on success or the zero value and error on
failure. The default encoder and test harness use `vm.TrackLegacy` only
for legacy results. Managed results reject that operation.

For a held resource, call `vm.TransferToResult(ctx, result, handle)` before
conversion. On rejection the offering source retains any release right it
still holds. A competing owner might already have won. Only the authorized
source can settle an unaccepted offer via `handle.Close()`. Handle invalid,
settled, foreign, full, busy and closed outcomes explicitly.

For fresh conversion work, use the context supplied to the converter.
For example, with a caller-owned result and the producer above, the following
reads from result-scoped backing and returns an independent scalar.

```go
size, err := vm.MaterializeContext(ctx, result,
    func(call context.Context, root runtime.Value) (int64, error) {
        v, err := load(call, path)
        if err != nil {
            return 0, err
        }
        info, err := v.Target().Stat()
        if err != nil {
            return 0, err
        }
        return info.Size(), nil
    })
```

Both entry points share one attempt, including cancellation, error and panic.
Accepted work survives conversion failure. The conversion permit expires at
exit. A conflicting close during transfer or conversion returns
`sdk.ErrResourceBusy` and the caller must close later. Serialize borrowed
access. Copy data or obtain an independent lease to outlive disposal.

## Errors and reporting

After FQL recovery is exhausted, a failed run returns no result. The primary
diagnostic precedes physical cleanup failures. In an active managed run the
first branch of a joined host error determines the diagnostic and source
span. For example, if an opener fails and its rollback times out, the
diagnostic still describes the opener. Ordinary runs and retained debugging
use the [whole host error](runtime.md#vm-execution) for classification.

In every mode the returned error preserves the complete host aggregate,
including cancellation causes and factory rollback failures. Terminal
drain faults follow separately.
Raw close returns its own errors. Zero occurrences yield nil, a sole occurrence
keeps its identity and multiple errors retain duplicates and aggregate
boundaries. Each release panic becomes a `*runtime.CleanupPanic` carrying
the payload and stack.
Disposal continues after a fault. A release attempt consumes the duty even
if the provider fails to reclaim the resource.

Use `sdk.WithPrivate` for temporary work that never escapes the callback.
Its acquisitions use the same account. Its unassigned cleanup failures go
to `vm.WithCleanupReporter` promptly, preserving successful work and FQL
recovery. When a work panic propagates, settlement precedes a single ordered
report for each faulting drain. The same panic then continues. Successful
drains and faults with a return destination produce no report.

The sink is bound at entry and follows the result through conversion. Keep it
prompt, concurrency-safe and independent of the owner. A missing or panicking
sink triggers one guarded standard-log attempt with the error type. A sink
that writes before panicking can cause duplicate external records. Durable
delivery depends on the sink. VM close never replays an assigned run fault.
