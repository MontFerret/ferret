# Public author migration

[Compiled export report](evidence/api2.txt) checks the root, runtime, sdk, module, vm, engine, encoding and uapi using go list export data and go/types, including exported fields, pointer and value method sets. Alpha.64 and B0 match at 1,733 entries. X has 1,759 entries after three authorized removals and 29 additions, counting aliases and method sets separately. No FQL, binder, registration, capability or native signature changes. The checker is an export inventory on linux/amd64. It does not establish semantic compatibility for existing acquiring implementations.

| Removed member | Replacement |
|---|---|
| Result.AdoptValue | An ordinary value stays borrowed. Register the physical action with the producer, or transfer the source's existing grant. Never traverse the return graph. |
| Result.AdoptCloser | Create one sdk.NewGrant at the owning source and check vm.TransferToResult before conversion. |
| Materialized[T].Closers | Acquire or transfer through vm.MaterializeContext during conversion. Each accepted duty remains with the raw result on later failure. |

Additions are runtime.Grant and sdk.Grant aliases with Publish and Release on both method sets, sdk.Custody with Published, Private and Destination, five resource errors, Acquire, AcquireGrant, AcquirePrivate, NewGrant, Transfer, Scope, Standalone, vm.WithResourceLimit, TransferToResult and MaterializeContext. The default VM limit here is 256. A standalone owner requires an explicit capacity. These are experimental names and defaults.

[Ordinary authors](testdata/partner/ordinary_test.go) compile against all three exports. [The external catalog](testdata/partner/catalog_test.go) uses its own Resolve capability and a forwarded optional Label method. Ordinary borrowing needs no ownership annotation. Ordinary Go containers need no registration.

An eager cursor uses the context passed to Iterate. For a lazy cursor save that context at Iterate and use the actual request on first read.

```go
// openCursor(ctx) returns the cursor, its release action and an error.
it, _, err := sdk.AcquireGrant(ctx, sdk.Private, openCursor)

```

```go
// In the serialized first Next call on a lazy cursor.
it, err := sdk.AcquirePrivate(cursor.saved, request, openCursor)
```

An escaping row requires an independent lease, a copy or a lender guarantee. Use sdk.Acquire for an independent publication. A host List.New can acquire scratch with sdk.Private and one backing with sdk.Destination. The consumer completes only the staged backing. If a private resource must become externally visible early, check grant.Publish(ctx) before exposing it. Partial factory failure must return an action for already opened state. Protect unreturned state locally on panic.

For a single exclusive source deciding to settle a refused transfer immediately, the embedding pattern is

```go
g := sdk.NewGrant(file.Close)
if err := vm.TransferToResult(ctx, res, g); err != nil {
    return errors.Join(err, g.Release(ctx))
}
```

A competitor that lost the same claim cannot assume it still owns it. Do not issue a replacement grant for an alias. When converting to an independent value, close the raw result on every path and retain the close error.

```go
func collect(ctx context.Context, res *vm.Result) (data []byte, err error) {
    defer func() { err = errors.Join(err, res.Close()) }()
    return vm.MaterializeContext(ctx, res,
        func(op context.Context, v runtime.Value) ([]byte, error) {
            h, err := sdk.Acquire(op, openEncoder)
            if err != nil { return nil, err }
            return h.EncodeCopy(op, v)
        })
}
```

The snippets use provider-defined factories. [The generated qualification cases](testdata/overlay/pkg/xqualification/corrected_test.go) and the pinned Astra embedding tests exercise the corresponding operations. Keep the original result pointer. Serialize raw value use against close. A busy refusal during conversion leaves the owner responsible for closing after the callback.
