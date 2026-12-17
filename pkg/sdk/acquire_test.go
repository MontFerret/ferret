package sdk_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

type (
	factoryCloser struct {
		release func() error
	}

	factoryManaged struct {
		handle func() *runtime.Acquisition
		id     func() uint64
		close  func() error
	}

	arrayCloser [1]func() error

	fakeCallContext struct {
		context.Context
	}
)

var (
	_ runtime.Value            = (*sdk.HostResource[*factoryCloser])(nil)
	_ runtime.ManagedResource  = (*sdk.HostResource[*factoryCloser])(nil)
	_ runtime.Equatable        = (*sdk.HostResource[*factoryCloser])(nil)
	_ runtime.DebugInspectable = (*sdk.HostResource[*factoryCloser])(nil)
)

func (c *factoryCloser) Close() error                 { return c.release() }
func (c *factoryCloser) String() string               { return "closer" }
func (c *factoryCloser) Unwrap() any                  { return "host data" }
func (c *factoryCloser) MarshalJSON() ([]byte, error) { return []byte(`"closer"`), nil }

func (m *factoryManaged) Acquisition() *runtime.Acquisition { return m.handle() }
func (m *factoryManaged) ResourceID() uint64                { return m.id() }
func (m *factoryManaged) Close() error                      { return m.close() }

func (c arrayCloser) Close() error { return c[0]() }

func (fakeCallContext) Adopt(runtime.ManagedResource) error {
	panic("a fabricated context cannot authorize acquisition")
}

func TestAcquireKeepsNativeType(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	calls, releases, wrapperCloses := 0, 0, 0
	h := runtime.NewAcquisition(func() error { releases++; return nil })
	native := &factoryManaged{
		handle: h.Acquisition,
		id:     h.ResourceID,
		close:  func() error { wrapperCloses++; return h.Close() },
	}

	invokeManaged(t, scope, func(ctx context.Context) {
		target, err := sdk.AcquireManaged(ctx, func() (*factoryManaged, error) {
			calls++
			return native, nil
		})
		if err != nil || target != native {
			t.Fatalf("Acquire = %v, %v", target, err)
		}

		requireAcquisitionError(t, h.Close(), runtime.ErrAcquisitionOwned)
	})

	if calls != 1 || releases != 0 {
		t.Fatalf("before close: factories = %d, releases = %d", calls, releases)
	}

	requireAcquisitionError(t, scope.Close(), nil)
	requireAcquisitionError(t, scope.Close(), nil)

	if releases != 1 || wrapperCloses != 0 {
		t.Fatalf("canonical releases = %d, wrapper closes = %d", releases, wrapperCloses)
	}
}

func TestAcquireHostPreservesValueAndCanonicalIdentity(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	factories, released, borrowedReleased := 0, 0, 0
	target := &factoryCloser{release: func() error { released++; return nil }}
	borrowed := sdk.NewHostValue(&factoryCloser{release: func() error { borrowedReleased++; return nil }})
	var resource, alias *sdk.HostResource[*factoryCloser]

	result, err := scope.Invoke(t.Context(), func(ctx context.Context) (runtime.Value, error) {
		return sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
			factories++
			return target, nil
		})
	})
	requireAcquisitionError(t, err, nil)
	resource = result.(*sdk.HostResource[*factoryCloser])
	alias = resource.Copy().(*sdk.HostResource[*factoryCloser])

	if alias == resource || alias.Target() != target || resource.Target() != target {
		t.Fatal("shallow copy lost its typed target or reused the wrapper")
	}
	if alias.ResourceID() == 0 || alias.ResourceID() != resource.ResourceID() || alias.Hash() != resource.Hash() {
		t.Fatal("copy lost wrapper or canonical identity")
	}

	plain := sdk.NewHostValue(target)
	for _, value := range []*sdk.HostResource[*factoryCloser]{resource, alias} {
		data, err := value.MarshalJSON()
		requireAcquisitionError(t, err, nil)

		if value.String() != plain.String() || runtime.TypeName(value.Type()) != runtime.TypeName(plain.Type()) ||
			value.DebugInfo() != plain.DebugInfo() || value.Unwrap() != plain.Unwrap() || string(data) != `"closer"` {
			t.Fatalf("host presentation: %q, type %v, debug %+v, unwrapped %v, JSON %s",
				value.String(), value.Type(), value.DebugInfo(), value.Unwrap(), data)
		}
	}

	equal, err := resource.Equal(t.Context(), alias)
	if err != nil || !equal {
		t.Fatalf("resource equality = %v, %v", equal, err)
	}

	equal, err = plain.Equal(t.Context(), resource)
	if err != nil || equal {
		t.Fatalf("distinct wrapper equality = %v, %v", equal, err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = resource.Equal(canceled, alias)
	requireAcquisitionError(t, err, context.Canceled)
	requireAcquisitionError(t, alias.Close(), runtime.ErrAcquisitionOwned)

	if _, managed := any(borrowed).(io.Closer); managed {
		t.Fatal("borrowed wrapper exposes cleanup")
	}
	if factories != 1 || released != 0 {
		t.Fatalf("before close: factories = %d, releases = %d", factories, released)
	}

	requireAcquisitionError(t, scope.Close(), nil)
	requireAcquisitionError(t, alias.Close(), nil)

	if released != 1 || borrowedReleased != 0 {
		t.Fatalf("managed releases = %d, borrowed releases = %d", released, borrowedReleased)
	}

	requireAcquisitionError(t, borrowed.Target().Close(), nil)
}

func TestHostResourceHandleSurvivesReordering(t *testing.T) {
	scopes := [2]*sdktest.ManagedScope{sdktest.NewManagedScope(t, 1), sdktest.NewManagedScope(t, 1)}
	var resources [2]sdk.HostResource[*factoryCloser]
	var releases [2]int

	for i, scope := range scopes {
		invokeManaged(t, scope, func(ctx context.Context) {
			resource, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
				return &factoryCloser{release: func() error {
					releases[i]++

					return nil
				}}, nil
			})
			requireAcquisitionError(t, err, nil)
			resources[i] = *resource
		})
	}

	first := resources[0].Acquisition()
	id := first.ResourceID()
	slices.Reverse(resources[:])
	if got := first.ResourceID(); got != id {
		t.Errorf("retained handle ID after reversal = %d, want %d", got, id)
	}

	requireAcquisitionError(t, scopes[0].Close(), nil)
	requireAcquisitionError(t, first.Close(), nil)
	requireAcquisitionError(t, resources[0].Close(), runtime.ErrAcquisitionOwned)

	if releases != [2]int{1, 0} {
		t.Fatalf("after first scope close: releases = %v", releases)
	}

	requireAcquisitionError(t, scopes[1].Close(), nil)
	if releases != [2]int{1, 1} {
		t.Fatalf("after both scopes close: releases = %v", releases)
	}
}

func TestHostResourceNilPresentation(t *testing.T) {
	var resource *sdk.HostResource[*factoryCloser]
	var host *sdk.HostValue[*factoryCloser]
	encoded, err := resource.MarshalJSON()
	requireAcquisitionError(t, err, nil)

	if resource.Target() != nil || runtime.TypeOf(resource) != runtime.TypeOf(host) ||
		resource.DebugInfo() != host.DebugInfo() || resource.Unwrap() != nil ||
		resource.String() != host.String() || string(encoded) != "null" ||
		resource.Hash() != host.Hash() || resource.Copy() != runtime.None {
		t.Fatal("typed-nil host resource lost opaque host value behavior")
	}

	equal, err := resource.Equal(t.Context(), host)
	if err != nil || !equal {
		t.Fatalf("nil wrapper equality = %v, %v", equal, err)
	}
	equal, err = host.Equal(t.Context(), resource)
	if err != nil || !equal {
		t.Fatalf("reverse nil wrapper equality = %v, %v", equal, err)
	}

	requireAcquisitionError(t, resource.Close(), runtime.ErrInvalidAcquisition)
}

func TestAcquireHostReusesDynamicManagedHandle(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	releases, arbitraryCloses, inspections := 0, 0, 0
	h := runtime.NewAcquisition(func() error { releases++; return nil })
	native := &factoryManaged{
		handle: func() *runtime.Acquisition { inspections++; return h },
		id:     h.ResourceID,
		close:  func() error { arbitraryCloses++; return h.Close() },
	}

	invokeManaged(t, scope, func(ctx context.Context) {
		wrapped, err := sdk.AcquireHost(ctx, func() (io.Closer, error) { return native, nil })
		requireAcquisitionError(t, err, nil)
		copy := wrapped.Copy().(*sdk.HostResource[io.Closer])

		if copy.Target() != native || copy.ResourceID() != h.ResourceID() || inspections != 1 {
			t.Fatalf("target/handle mismatch, native accessors called %d times", inspections)
		}

		requireAcquisitionError(t, h.Close(), runtime.ErrAcquisitionOwned)

	})

	requireAcquisitionError(t, scope.Close(), nil)

	if releases != 1 || arbitraryCloses != 0 {
		t.Fatalf("canonical releases = %d, arbitrary closes = %d", releases, arbitraryCloses)
	}
}

func TestAcquisitionRequiresIssuedAuthorityAndCapacity(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	calls := 0
	factory := func() (*runtime.Acquisition, error) {
		calls++

		return runtime.NewAcquisition(func() error { return nil }), nil
	}
	var retained context.Context

	for _, ctx := range []context.Context{nil, runtime.NewDirectCallContext(t.Context()), fakeCallContext{t.Context()}} {
		result, err := sdk.AcquireManaged(ctx, factory)
		requireAcquisitionError(t, err, runtime.ErrOwnershipUnavailable)

		if result != nil {
			t.Fatalf("unauthorized result = %v", result)
		}

		host, err := sdk.AcquireHost(ctx, factory)
		requireAcquisitionError(t, err, runtime.ErrOwnershipUnavailable)

		if host != nil {
			t.Fatalf("unauthorized host result = %v", host)
		}
	}

	invokeManaged(t, scope, func(ctx context.Context) {
		retained = ctx

		_, err := sdk.AcquireManaged(runtime.NewDirectCallContext(ctx), factory)
		requireAcquisitionError(t, err, runtime.ErrOwnershipUnavailable)

		_, err = sdk.AcquireManaged(ctx, factory)
		requireAcquisitionError(t, err, nil)

		host, err := sdk.AcquireHost(ctx, factory)
		requireAcquisitionError(t, err, runtime.ErrAcquisitionLimit)

		if host != nil {
			t.Fatalf("over-budget result = %v", host)
		}
	})

	_, err := sdk.AcquireManaged(retained, factory)
	requireAcquisitionError(t, err, runtime.ErrOwnershipUnavailable)
	requireAcquisitionError(t, scope.Close(), nil)

	invokeManaged(t, scope, func(ctx context.Context) {
		_, err := sdk.AcquireManaged(ctx, factory)
		requireAcquisitionError(t, err, runtime.ErrOwnershipUnavailable)
	})

	if calls != 1 {
		t.Fatalf("factory called %d times, want 1", calls)
	}
}

func TestAcquireRefundsFailedFactoryAndAccessor(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	failure := errors.New("factory failure")
	var releases atomic.Int32
	partial := runtime.NewAcquisition(func() error { releases.Add(1); return nil })

	invokeManaged(t, scope, func(ctx context.Context) {
		result, err := sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) { return partial, failure })
		if result != nil || err != failure {
			t.Fatalf("failed result = %v, %v", result, err)
		}

		host, err := sdk.AcquireHost(ctx, func() (io.Closer, error) { return partial, failure })
		if host != nil || err != failure || releases.Load() != 0 {
			t.Fatalf("failed host = %v, %v, releases = %d", host, err, releases.Load())
		}

		var payload = errors.New("factory or accessor panic")
		requireAcquirePanic(t, payload, func() {
			_, _ = sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) { panic(payload) })
		})
		requireAcquirePanic(t, payload, func() {
			_, _ = sdk.AcquireHost(ctx, func() (io.Closer, error) {
				return &factoryManaged{
					handle: partial.Acquisition,
					id:     func() uint64 { panic(payload) },
					close:  func() error { panic("arbitrary Close called") },
				}, nil
			})
		})

		wrapped, err := sdk.AcquireHost(ctx, func() (arrayCloser, error) {
			return arrayCloser{func() error { releases.Add(1); return nil }}, nil
		})
		requireAcquisitionError(t, err, nil)

		if wrapped == nil || releases.Load() != 0 {
			t.Fatal("reused reservation failed or released partial factory output")
		}
	})

	requireAcquisitionError(t, scope.Close(), nil)

	if releases.Load() != 1 {
		t.Fatalf("scope releases = %d", releases.Load())
	}

	requireAcquisitionError(t, partial.Close(), nil)

	if releases.Load() != 2 {
		t.Fatalf("producer releases missing, observed = %d", releases.Load())
	}
}

func TestAcquireRejectsMalformedOutputWithoutCleanupAuthority(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	releases, arbitraryCloses := 0, 0
	h := runtime.NewAcquisition(func() error { releases++; return nil })
	replacement := runtime.NewAcquisition(func() error { releases++; return nil })
	mutating := *h
	badCloser := func() error { arbitraryCloses++; return nil }

	invokeManaged(t, scope, func(ctx context.Context) {
		for name, candidate := range map[string]runtime.ManagedResource{
			"nil interface": nil,
			"typed nil":     (*factoryManaged)(nil),
			"zero handle":   &factoryManaged{func() *runtime.Acquisition { return nil }, h.ResourceID, badCloser},
			"mismatched ID": &factoryManaged{h.Acquisition, func() uint64 { return h.ResourceID() + 1 }, badCloser},
			"changed handle": &factoryManaged{mutating.Acquisition, func() uint64 {
				mutating = *replacement
				return h.ResourceID()
			}, badCloser},
		} {
			value, err := sdk.AcquireManaged(ctx, func() (runtime.ManagedResource, error) { return candidate, nil })
			if value != nil || !errors.Is(err, runtime.ErrInvalidAcquisition) {
				t.Errorf("%s: Acquire = %v, %v", name, value, err)
			}
		}

		for _, candidate := range []io.Closer{nil, (*factoryCloser)(nil), (*factoryManaged)(nil)} {
			value, err := sdk.AcquireHost(ctx, func() (io.Closer, error) { return candidate, nil })
			if value != nil || !errors.Is(err, runtime.ErrInvalidAcquisition) {
				t.Errorf("AcquireHost(%T) = %v, %v", candidate, value, err)
			}
		}
	})

	requireAcquisitionError(t, scope.Close(), nil)

	if releases != 0 || arbitraryCloses != 0 {
		t.Fatalf("invalid output was closed: canonical = %d, arbitrary = %d", releases, arbitraryCloses)
	}

	requireAcquisitionError(t, h.Close(), nil)
	requireAcquisitionError(t, replacement.Close(), nil)
}

func TestAcquireRejectsForeignAndSettledOutput(t *testing.T) {
	owner := sdktest.NewManagedScope(t, 2)
	borrower := sdktest.NewManagedScope(t, 1)
	releases := 0
	h := runtime.NewAcquisition(func() error { releases++; return nil })

	invokeManaged(t, owner, func(ctx context.Context) {
		_, err := sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) { return h, nil })
		requireAcquisitionError(t, err, nil)

		duplicate, err := sdk.AcquireHost(ctx, func() (io.Closer, error) { return h, nil })
		if duplicate != nil || err != runtime.ErrAcquisitionOwned || releases != 0 {
			t.Fatalf("already accepted result = %v, %v, releases = %d", duplicate, err, releases)
		}
	})

	invokeManaged(t, borrower, func(ctx context.Context) {
		value, err := sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) { return h, nil })
		if value != nil || err != runtime.ErrAcquisitionOwned {
			t.Fatalf("foreign result = %v, %v", value, err)
		}
	})

	parent, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	cause := errors.New("foreign factory canceled")
	_, err := borrower.Invoke(parent, func(ctx context.Context) (runtime.Value, error) {
		_, err := sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) {
			cancel(cause)

			return h, nil
		})

		return runtime.None, err
	})
	requireAcquisitionError(t, err, context.Canceled)
	requireAcquisitionError(t, err, cause)

	if errors.Is(err, runtime.ErrAcquisitionOwned) || releases != 0 {
		t.Fatalf("canceled foreign acquisition reported cleanup or was released: %v, releases = %d", err, releases)
	}

	requireAcquisitionError(t, owner.Close(), nil)
	invokeManaged(t, borrower, func(ctx context.Context) {
		value, err := sdk.AcquireHost(ctx, func() (io.Closer, error) { return h, nil })
		if value != nil || err != runtime.ErrAcquisitionSettled {
			t.Fatalf("settled result = %v, %v", value, err)
		}
	})

	requireAcquisitionError(t, borrower.Close(), nil)

	if releases != 1 {
		t.Fatalf("physical releases = %d", releases)
	}
}

func invokeManaged(t *testing.T, scope *sdktest.ManagedScope, callback func(context.Context)) {
	t.Helper()

	_, err := scope.Invoke(t.Context(), func(ctx context.Context) (runtime.Value, error) {
		callback(ctx)

		return runtime.None, nil
	})
	requireAcquisitionError(t, err, nil)
}

func requireAcquisitionError(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}

func requireAcquirePanic(t *testing.T, want any, callback func()) {
	t.Helper()

	defer func() {
		if got := recover(); got != want {
			t.Errorf("panic = %v, want %v", got, want)
		}
	}()

	callback()
}
