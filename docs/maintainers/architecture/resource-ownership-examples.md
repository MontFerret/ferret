# Writing a resource-producing function

The [Beta ownership specification](resource-ownership.md) defines these examples. The callback signatures, direct-call adapter and native acquisition handle are implemented. The SDK factory helpers and host resource wrapper belong to 2.7f. Managed admission currently requires an isolated Ferret invocation. Production execution continues to use legacy cleanup through the 2.7e cutover. The blocks form one Go package. An application supplies the path, an externally managed file, a channel of available slot numbers, and a source of exclusive, independently acquired grants when it registers the functions. A slot is a native Ferret value representing an independent lease. Its factory knows how to return the slot to the pool.

## Ordinary functions and external values

Scalar and identity functions require no ownership annotations. A mutator can return its input, even when it contains resources. The file supplied to `Module` belongs to the application, which must keep it open for every borrower.

```go
package example

import (
	"context"
	"errors"
	"os"

	"github.com/MontFerret/ferret/v2/pkg/module"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func answer(runtime.CallContext) (runtime.Value, error) {
	return runtime.Int(42), nil
}

func identity(_ runtime.CallContext, v runtime.Value) (runtime.Value, error) {
	return v, nil
}

func appendItem(ctx runtime.CallContext, v, item runtime.Value) (runtime.Value, error) {
	list, ok := v.(runtime.List)
	if !ok {
		return runtime.None, errors.New("expected a list")
	}
	if err := list.Append(ctx, item); err != nil {
		return runtime.None, err
	}
	return v, nil
}
```

## Native acquisitions and low-level adoption

A reusable native resource type binds its release operation at creation. An ordinary function author can then call `sdk.Acquire` with the native factory. Copying the slot preserves its handle. Two separate leases may have the same slot number at different times.

```go
type Slot struct {
	number runtime.Int
	lease  *runtime.Acquisition
}

func (s *Slot) String() string                    { return s.number.String() }
func (s *Slot) Hash() uint64                      { return s.number.Hash() }
func (s *Slot) Copy() runtime.Value               { return s }
func (s *Slot) Acquisition() *runtime.Acquisition { return s.lease }
func (s *Slot) ResourceID() uint64                { return s.lease.ResourceID() }
func (s *Slot) Close() error                      { return s.lease.Close() }

// TakeSlot acquires an independent lease from an application-owned pool.
func TakeSlot(ctx context.Context, pool chan runtime.Int) (*Slot, error) {
	// The application keeps its fixed-capacity pool open while leases exist.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case n := <-pool:
		lease := runtime.NewAcquisition(func() error {
			pool <- n
			return nil
		})
		return &Slot{number: n, lease: lease}, nil
	}
}

func acquireSlot(pool chan runtime.Int) runtime.Function0 {
	return func(ctx runtime.CallContext) (runtime.Value, error) {
		s, err := sdk.Acquire(ctx, func() (*Slot, error) { return TakeSlot(ctx, pool) })
		if err != nil {
			return runtime.None, err
		}
		return s, nil
	}
}

// The queue owner offers independent leases it already holds. A receive
// transfers exclusive producer custody to this callback, even on rejection.
func offerSlot(offers <-chan *Slot) runtime.Function0 {
	return func(ctx runtime.CallContext) (runtime.Value, error) {
		select {
		case <-ctx.Done():
			return runtime.None, ctx.Err()
		case s, ok := <-offers:
			if !ok || s == nil {
				return runtime.None, errors.New("no slot offered")
			}
			if err := ctx.Adopt(s); err != nil {
				return runtime.None, errors.Join(err, s.Close())
			}
			return s, nil
		}
	}
}
```

An application can obtain an independent lease with `TakeSlot(context.Background(), pool)`, then send it on the offers channel. The transfer example receives that previously opened slot. It can close on rejection because the application gave the callback exclusive custody. The application remains responsible for offers left in its queue. In an adapter handed a reference of unknown provenance, propagate the rejection and leave cleanup to its owner. Use the reserved factory for fresh opens intended for Ferret. If the factory itself fails partway, it rolls back before returning an error or unwinding.

## Files, multiple acquisitions and opaque storage

Each successful factory call commits before control returns to `files`. A failure opening the second file leaves the first with the execution, even when the caller recovers. The same two acquisitions can be published inside a native array or hidden inside an opaque Go value. Neither container needs a close method.

```go
func openFile(ctx runtime.CallContext, path string) (*sdk.HostResource[*os.File], error) {
	return sdk.AcquireHost(ctx, func() (*os.File, error) { return os.Open(path) })
}

func files(path string, opaque bool) runtime.Function0 {
	return func(ctx runtime.CallContext) (runtime.Value, error) {
		a, err := openFile(ctx, path)
		if err != nil {
			return runtime.None, err
		}
		b, err := openFile(ctx, path)
		if err != nil {
			return runtime.None, err
		}
		if opaque {
			return sdk.NewHostValue([2]runtime.Value{a, b}), nil
		}
		return runtime.NewArrayWith(a, b), nil
	}
}

// This host-local file never leaves the callback.
func fileSize(path string) runtime.Function0 {
	return func(_ runtime.CallContext) (value runtime.Value, err error) {
		f, err := os.Open(path)
		if err != nil {
			return runtime.None, err
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		info, err := f.Stat()
		if err != nil {
			return runtime.None, err
		}
		return runtime.Int(info.Size()), nil
	}
}

func Module(path string, external *os.File, pool chan runtime.Int, offers <-chan *Slot) module.Module {
	borrowed := sdk.NewHostValue(external)
	return sdk.NewModule("resource_examples", func(b module.Bootstrap) error {
		ns := b.Host().Library().Namespace("resources")
		return sdk.RegisterFunctions(ns,
			sdk.Func("answer", runtime.Function0(answer)),
			sdk.Func("identity", runtime.Function1(identity)),
			sdk.Func("append_item", runtime.Function2(appendItem)),
			sdk.Func("external", runtime.Function0(func(runtime.CallContext) (runtime.Value, error) {
				return borrowed, nil
			})),
			sdk.Func("slot", acquireSlot(pool)),
			sdk.Func("offer_slot", offerSlot(offers)),
			sdk.Func("file", runtime.Function0(func(ctx runtime.CallContext) (runtime.Value, error) {
				f, err := openFile(ctx, path)
				if err != nil {
					return runtime.None, err
				}
				return f, nil
			})),
			sdk.Func("files", files(path, false)),
			sdk.Func("opaque_files", files(path, true)),
			sdk.Func("size", fileSize(path)),
		)
	})
}
```

Use a raw result while reading a returned resource. Its close ends the managed lifetime. Returning an externally managed file keeps the application's existing lifetime agreement. The name of the FQL function, its arity and its return type carry no ownership policy.
