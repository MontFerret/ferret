# Proposed authority and lifetime contract

This is the contract tested in B4. Names, limits, diagnostics and release policy remain proposals. The [SDK surface](experiments/testdata/core/pkg/sdk/acquisition.go) and [raw VM entry points](experiments/testdata/core/pkg/vm/owner.go) exist only in exported trees.

## What callers can rely on

* A managed Go context identifies one live execution, private operation or conversion. A saved execution context can publish in a later callback of **that same run**. Callback provenance is contractual. Saving a child never extends its authority. Missing or expired authority refuses before invoking a factory.
* Preserve the supplied context chain for values, deadlines, cancellation and cause. A wrapper can have different identity. Admission checks cancellation of the request and every enclosing managed boundary within the same owner at reservation and commit, even across `context.WithoutCancel`. The protocol cannot observe an intermediate unmanaged parent deliberately erased before it reached a boundary. A new VM run, standalone owner, direct result admission or conversion starts a fresh root. Its parent contributes ordinary Go cancellation. The error is `ctx.Err()` of the canceled boundary. Go's cause remains available on the corresponding context.
* An acquired object and its release action may have unrelated types. Reserve one slot **before** opening. On success supply a non-nil action. On partial failure return a rollback with the error. Protect unreturned state inside the factory with a defer if it can panic. A late commit rolls back while still charged. A panic resumes after local cleanup. A producer that loses a handle before supplying its release action cannot be repaired by the VM.
* New publications belong to the execution or result immediately, even if a later mutation, callback or conversion fails or panics. A private grant belongs to its exact guard. Publish it through that guard before exposure. A failed publication leaves it there. A borrowed value adds no duty. Never infer a duty by inspecting an object, its children, aliases or methods.
* `sdk.NewGrant` represents **one** already-open, exclusively owned duty. Create it once at the source. Copies share the same claim. `sdk.Transfer` publishes to the current account. `vm.TransferToResult` offers the same kind of grant directly to a live raw result before conversion. Both return errors. An accepted offer moves custody. On refusal **custody is unchanged**. The producer can retry or settle a still-owned grant, even after cancellation. A duplicate offer never reassigns an already accepted duty. A losing concurrent offer cannot assume it owns the winning party's grant. Never mint a second grant for an alias.
* Release early only with exclusive knowledge that there are no users or dependents. The runtime checks owner, scope and pending work and can refuse with `ErrResourceBusy`. A callback error after the release attempt consumes the claim. Never retry a physical close. No arbitrary detachment or cross-account reparenting.
* Return or join dependent workers before leaving their owner. Pending opens, rollback, guard cleanup and early release hold the barrier until the action finishes. Independent checkouts require independent provider leases. The provider decides when the last lease can close the backend. A prototype limitation is that the cancellation check can call a custom context’s Err method while holding the ledger lock. Reentrant error access is unqualified. No release action or worker may wait for its own owner's disposal.

## Author examples

Ordinary authors can still use `sdk.Bind1(func(_ context.Context, n runtime.Int) (runtime.Int, error) { return n + 1, nil })` and `sdk.RegisterFunctions`. [Compiled external module](experiments/testdata/partner/ordinary_test.go) covers flat registration, variadic binding and fixed arities zero through four.

A publishing producer can return a scalar or view. Here `checkout` returns a lease and `lease.Release` ends this checkout. A getter and an unknown third-party interface can do exactly the same thing through their existing context argument. See the [external catalog](experiments/testdata/partner/catalog_test.go) and [two concurrent result lifetimes](experiments/testdata/tests/pkg/xqualification/vm_test.go).

```go
func open(ctx context.Context) (runtime.Value, error) {
    return sdk.Acquire(ctx, func(c context.Context) (runtime.Value, func() error, error) {
        lease, err := checkout(c)
        if err != nil {
            return nil, nil, err // no object opened
        }
        return lease.View, lease.Release, nil
    })
}
```

A fresh cursor can use `it, _, err := sdk.AcquireGrant(ctx, sdk.Private, openCursor)` inside `Iterate` and return `it, err`. A borrowed cursor can return `existing, nil` without acquiring. Lazy initialization in `Next` receives the same lifetime. A dependent view must finish before the cursor closes. Copy it or obtain an independent lease with `sdk.Acquire` before allowing it to escape. A traversal consumer cannot make ephemeral rows stable by inspecting them.

For private provider work, use ordinary local cleanup when possible. For a bounded nested operation, return `sdk.Scope(ctx, func(op context.Context) error { ... })` and use `sdk.AcquireGrant(op, sdk.Private, openScratch)` inside it. Join workers before returning. An external `List.New` called by `REVERSE` uses `sdk.Destination` for one unpublished backing and `sdk.Private` for scratch. The operation promotes just that backing on success. On a read, write, cancellation or panic failure, it drains both before returning or propagating. A producer exposing state earlier must publish before the first visible mutation. [Executable cursor, destination and setter examples](experiments/testdata/tests/pkg/xqualification/traversal_test.go).

Unmanaged scalar operations can run normally. Acquiring standalone Go code must ask for its own owner, for example `ctx, end := sdk.Standalone(parent, limit)` and `defer func() { err = errors.Join(err, end()) }()` in a function with a named error. Never silently replace a missing authority. The caller serializes terminal disposal.

## Raw result migration

| Old entry point | Proposed migration |
| --- | --- |
| `Result.AdoptValue(v)` | Keep loans borrowed. For a new value register the physical action at acquisition. For an existing duty offer its original grant. Never walk a value. |
| `Result.AdoptCloser(c)` | Create one `sdk.NewGrant(c.Close)` at the owning source and check `vm.TransferToResult`. |
| `Materialized[T].Closers` | Acquire or transfer as the conversion runs through `vm.MaterializeContext`. Do not defer admission until the callback returns. |

Example for an exclusive, already-open embedding resource. Refusal here chooses immediate producer cleanup. A producer wanting to retain it can instead return the error and keep the grant.

```go
g := sdk.NewGrant(file.Close)
if err := vm.TransferToResult(ctx, res, g); err != nil {
    return errors.Join(err, g.Release(ctx))
}
// res.Close now releases file, even if materialization fails.
```

Example for a conversion with a partial open. The caller owns the raw result and closes it on every exit. The bytes returned by `encodeCopy` are independent of the handle.

```go
func collect(ctx context.Context, res *vm.Result) (data []byte, err error) {
    defer func() { err = errors.Join(err, res.Close()) }()
    return vm.MaterializeContext(ctx, res, func(op context.Context, root runtime.Value) ([]byte, error) {
        h, err := sdk.Acquire(op, func(c context.Context) (*handle, func() error, error) {
            h, err := start(c)
            if h == nil {
                return nil, nil, err
            }
            return h, h.Release, err // rollback also supplied on partial failure
        })
        if err != nil {
            return nil, err
        }
        return encodeCopy(op, root, h)
    })
}
```

During conversion use `sdk.Transfer(op, g)` for an existing claim. Each offer commits individually. If the second fails, the first stays with the result and the second remains with its previous owner. A materializer that needs shorter scratch lifetime can bracket it with `sdk.Scope`. After callback return or panic the conversion authority expires and the result keeps committed duties until close. Cancellation blocks new admission. Producers still observe cancellation during work and return their own errors.

`vm.Materialize` and `Materialized[T].Value` remain for ordinary value-only conversion. Both conversion paths consume the same one shot, including a failed attempt. A closed or consumed result refuses new offers. Serialize use of the raw result, including close. An attempted reentrant close inside conversion returns busy. A retained expired context has no authority over the next user of a VM. [Refusal and panic checks](experiments/testdata/tests/pkg/xqualification/embedding_test.go) exercise the replacement without compatibility adapters.
