// The resource ownership guide uses this complete external-package example.
package sdk_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/engine"
	"github.com/MontFerret/ferret/v2/pkg/module"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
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

type Slot struct {
	lease  *runtime.Acquisition
	number runtime.Int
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

// Module registers the resource examples for an application.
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

func TestResourceProducingFunction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}

	scope := sdktest.NewManagedScope(t, 1)
	open := sdk.Bind0(func(ctx runtime.CallContext) (*sdk.HostResource[*os.File], error) {
		return openFile(ctx, path)
	})

	value, err := scope.Invoke(t.Context(), open)
	if err != nil {
		t.Fatal(err)
	}

	file := value.(*sdk.HostResource[*os.File]).Target()
	if info, err := file.Stat(); err != nil || info.Size() != 5 {
		t.Fatalf("opened file: %v, %v", info, err)
	}

	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected the managed file to be closed, got %v", err)
	}
}

func TestResourceAuthoringExamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}

	external, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := external.Close(); err != nil {
			t.Error(err)
		}
	}()

	pool := make(chan runtime.Int, 2)
	pool <- 1
	pool <- 2
	offers := make(chan *Slot, 1)
	harness := sdktest.New(t, engine.WithModules(Module(path, external, pool, offers)))

	output, err := harness.Run(t.Context(), `RETURN [
		resources::identity(resources::answer()),
		resources::append_item([1], 2),
		resources::external() == resources::external()
	]`)
	if err != nil {
		t.Fatal(err)
	}

	content, err := output.Collect(t.Context())
	if err != nil || string(content.Data) != "[42,[1,2],true]" {
		t.Fatalf("scalar example = %v, %v", content, err)
	}

	scope := sdktest.NewManagedScope(t, 6)
	native, err := scope.Invoke(t.Context(), acquireSlot(pool))
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := native.(*Slot); !ok {
		t.Fatalf("native slot result = %T", native)
	}

	offer, err := TakeSlot(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	offers <- offer

	transferred, err := scope.Invoke(t.Context(), offerSlot(offers))
	if err != nil || transferred != offer {
		t.Fatalf("transferred slot = %v, %v", transferred, err)
	}

	list, err := scope.Invoke(t.Context(), files(path, false))
	if err != nil {
		t.Fatal(err)
	}

	opaque, err := scope.Invoke(t.Context(), files(path, true))
	if err != nil {
		t.Fatal(err)
	}

	var returned [4]runtime.Value
	for i := range 2 {
		returned[i], err = list.(*runtime.Array).At(t.Context(), runtime.Int(i))
		if err != nil {
			t.Fatal(err)
		}
	}
	pair := opaque.(*sdk.HostValue[[2]runtime.Value]).Target()
	copy(returned[2:], pair[:])

	size, err := scope.Invoke(t.Context(), fileSize(path))
	if err != nil || size != runtime.Int(5) {
		t.Fatalf("host-local example = %v, %v", size, err)
	}

	if len(pool) != 0 {
		t.Fatal("accepted leases returned before scope close")
	}
	for _, value := range returned {
		target := value.(*sdk.HostResource[*os.File]).Target()
		if _, err := target.Stat(); err != nil {
			t.Fatalf("contained file unavailable before close: %v", err)
		}
	}

	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}

	if len(pool) != 2 {
		t.Fatalf("returned leases = %d", len(pool))
	}
	for _, value := range returned {
		target := value.(*sdk.HostResource[*os.File]).Target()
		if _, err := target.Stat(); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("contained file open after close: %v", err)
		}
	}
	if _, err := external.Stat(); err != nil {
		t.Fatalf("external borrowed file closed: %v", err)
	}
}
