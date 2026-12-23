# Writing a resource-producing function

Ferret manages explicitly acquired resources. Passing, storing, copying, or
returning a value preserves its existing ownership.

The [complete extension and tests](../../../pkg/sdk/resource_examples_test.go)
compile as an external Go package. Use `sdktest.ManagedScope` for isolated
callbacks. The [OWN.X3a draft](own-x3a.md) also supports host acquisition
through an opt-in raw `vm.Run`. The default VM refuses managed opens.

## Ordinary functions and external values

A scalar or identity function needs only its ordinary callback signature. A
mutator can return its input even when that input contains resources.

```go
func answer(context.Context) (runtime.Value, error) {
	return runtime.Int(42), nil
}

func identity(_ context.Context, v runtime.Value) (runtime.Value, error) {
	return v, nil
}
```

An application-owned file can be exposed with `sdk.NewHostValue(external)`.
The application holds the file open for its borrowers and closes it at the
end of the agreed lifetime.

## Native acquisitions and authorized transfers

A reusable native resource type binds its underlying release action when
it is created. The example's `Slot` returns a lease to the pool on release.
Its `Copy`, `Acquisition`, `ResourceID`, and `Close` methods keep each alias
attached to the same handle. The callback can use the native factory directly.

```go
func acquireSlot(pool chan runtime.Int) runtime.Function0 {
	return func(ctx context.Context) (runtime.Value, error) {
		s, err := sdk.AcquireManaged(ctx, func() (*Slot, error) { return TakeSlot(ctx, pool) })
		if err != nil {
			return runtime.None, err
		}
		return s, nil
	}
}
```

The example also shows a queue of pre-existing leases. A receive transfers
exclusive custody to the callback, which offers the lease via
`sdk.Transfer(ctx, s)`. The callback can close on rejection because the sender granted
it that authority. When the caller supplied only a borrowed reference, leave
cleanup to the current owner. Use the reserved factory for fresh opens.
A factory rolls back its own partial work when it returns an error or panics.

## Files and containers

```go
func openFile(ctx context.Context, path string) (*sdk.HostValue[*os.File], error) {
	return sdk.Acquire(ctx, func(context.Context) (*sdk.HostValue[*os.File], func() error, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, nil, err
		}

		return sdk.NewHostValue(f), f.Close, nil
	})
}
```

The SDK reserves a slot before calling the factory. Returning the action
gives the SDK proof of fresh work to roll back on failure. Guard any partial
work until that point. A view can be published only after admission succeeds.
The application must never supply an external loan or a second action for
the same duty. Use `HostValue.Target` while the owner keeps the file live.

The complete example opens two independent files using two calls. It returns
them in a native array or inside an opaque host value. If opening the second
file fails, the first stays owned by the enclosing scope. A file used only
inside a single callback can use ordinary Go `defer`, as in `fileSize`.

## Choose a file lifetime

Ask who can still use the file when this operation returns. The
[three runnable callbacks](../../../pkg/sdk/file_lifetime_examples_test.go)
use `*os.File` to read the same byte privately, through a published view
or on loan. They share a one-slot
`sdktest.ManagedScope` to exercise admission and disposal in isolation.

| Obligation | What the producer does | Who closes the file |
| --- | --- | --- |
| Return a detached byte | Call `openFile(inner, path)` inside `sdk.WithPrivate(ctx, func(inner context.Context) error { … })`. Return only the byte. | The private scope settles before `WithPrivate` returns. |
| Return a live view or pass it to a setter that might save it | Call `openFile(ctx, path)` on the execution context before exposing the view. The setter may store it even if it returns an error. | The managed run drains on terminal failure. On success the caller closes the raw result, even for a scalar root. |
| Read a caller-owned file | Read the loan directly. Leave acquisition, transfer and close to its owner. | The lender closes it after the last use. |

A private open shares the run's budget. To reuse one slot over many reads,
put the private scope **inside** the loop. One private scope around the
whole loop holds every acquisition until the loop ends. Passing the outer
context to `openFile` publishes the file even inside a private callback.
A loan still works when all slots are occupied.

On a raw `vm.Run` with a positive `vm.WithResourceLimit`, unassigned
private cleanup faults go to `vm.WithCleanupReporter` before retry. They
preserve the work outcome. Ordinary Go-local work outside managed admission
can use `defer` and handle its own close error, as in `fileSize`.
The [lifetime tests and producer review](own-x3e3.md) show where each
choice releases the backing.

## Iterating with a cursor grant

This example exercises the isolated cursor contract. The draft raw host
path does not activate the broader traversal migration.

An iterable whose traversal needs an independent cursor declares it before
anything opens. The example's `Pages` takes one cursor slot from an
application pool per traversal. `CursorGrant` returns the fresh factory;
`Iterate` serves consumers that predate grants, which own the cursor they
receive.

```go
func (p *Pages) CursorGrant(context.Context) (runtime.CursorGrant, error) {
	return runtime.FreshCursor(p.open), nil
}

func (p *Pages) Iterate(ctx context.Context) (runtime.Iterator, error) {
	return p.open(ctx)
}
```

`runtime.ForEach`, the conversions, SDK decoding and the explicit codec
traversal resolve the grant with `runtime.OpenCursor`, reserve one slot of the
enclosing account under issued authority, run the factory, and settle the
cursor exactly once when the traversal ends, fails or panics. Outside any
issued scope the traversal is its own operation and settles the cursor before
returning. A callback that derives a Go context for I/O keeps its call context
for admission. Calling `runtime.OpenScopedCursor(ctx, derived, source)` reserves against
the callback's account and hands `derived` to the producer. A fresh traversal
given only the derived context returns `runtime.ErrOwnershipUnavailable` before
the factory runs. A producer that lends an existing iterator returns
`runtime.BorrowedCursor(iter)` instead and keeps responsibility for it. The
compiled test opens two cursors inside a one-slot scope and checks that the
second is refused before the pool is touched.

## Test a resource-producing function

This excerpt uses the same bound Go callback a module author can register.
The [test](../../../pkg/sdk/resource_examples_test.go) opens a five-byte file, checks it
while the scope is live, closes the scope, and checks that the file is closed.

```go
scope := sdktest.NewManagedScope(t, 1)
open := sdk.Bind0(func(ctx context.Context) (*sdk.HostValue[*os.File], error) {
	return openFile(ctx, path)
})

value, err := scope.Invoke(t.Context(), open)
if err != nil {
	t.Fatal(err)
}

file := value.(*sdk.HostValue[*os.File]).Target()
if info, err := file.Stat(); err != nil || info.Size() != 5 {
	t.Fatalf("opened file: %v, %v", info, err)
}

if err := scope.Close(); err != nil {
	t.Fatal(err)
}
```

Each invocation revokes the callback's authority when it returns or unwinds.
The scope retains accepted resources through callback errors and panics.
Explicit close returns cleanup errors, and test cleanup drains any scope still
open. A direct context rejects both acquisition helpers before the factory runs.
