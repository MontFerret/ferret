package sdktest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

type recordedScopeTest struct {
	testing.TB
	cleanup  func()
	fatal    string
	reported []string
}

func (t *recordedScopeTest) Cleanup(cleanup func()) { t.cleanup = cleanup }
func (t *recordedScopeTest) Errorf(format string, args ...any) {
	t.reported = append(t.reported, fmt.Sprintf(format, args...))
}
func (t *recordedScopeTest) Fatalf(format string, args ...any) {
	t.fatal = fmt.Sprintf(format, args...)
	panic(t)
}

func TestManagedScopeRetainsAcceptedResourcesThroughErrorsAndPanics(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 3)
	callbackError := errors.New("callback failed")
	callbackPanic := errors.New("callback panicked")
	closeError := errors.New("release failed")
	closePanic := errors.New("release panicked")
	var order []int
	var saved []context.Context

	factory := func(id int, release func() error) func() (*runtime.Acquisition, error) {
		return func() (*runtime.Acquisition, error) {
			return runtime.NewAcquisition(func() error {
				order = append(order, id)

				return release()
			}), nil
		}
	}

	first, err := scope.Invoke(t.Context(), func(ctx context.Context) (runtime.Value, error) {
		saved = append(saved, ctx)
		_, err := sdk.AcquireManaged(ctx, factory(1, func() error { return closeError }))
		if err != nil {
			return runtime.None, err
		}

		return runtime.Int(42), callbackError
	})
	if first != runtime.Int(42) || err != callbackError {
		t.Fatalf("callback result = %v, %v", first, err)
	}

	func() {
		defer func() {
			if got := recover(); got != callbackPanic {
				t.Fatalf("callback panic = %v", got)
			}
		}()

		_, _ = scope.Invoke(t.Context(), func(ctx context.Context) (runtime.Value, error) {
			saved = append(saved, ctx)
			for _, build := range []func() (*runtime.Acquisition, error){
				factory(2, func() error { panic(closePanic) }),
				factory(3, func() error { return nil }),
			} {
				if _, err := sdk.AcquireManaged(ctx, build); err != nil {
					t.Fatal(err)
				}
			}

			panic(callbackPanic)
		})
	}()

	for _, ctx := range saved {
		_, err := sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) {
			t.Fatal("retained callback opened a resource")

			return nil, nil
		})
		if !errors.Is(err, runtime.ErrOwnershipUnavailable) {
			t.Fatalf("retained callback error = %v", err)
		}
	}
	if len(order) != 0 {
		t.Fatalf("resources closed before scope boundary: %v", order)
	}

	err = scope.Close()
	var cleanupPanic *runtime.CleanupPanic
	if !errors.Is(err, closeError) || !errors.Is(err, closePanic) ||
		!errors.As(err, &cleanupPanic) || cleanupPanic.Payload != closePanic || len(cleanupPanic.Stack) == 0 {
		t.Fatalf("scope cleanup = %v, panic = %#v", err, cleanupPanic)
	}

	if repeated := scope.Close(); repeated != nil || !slices.Equal(order, []int{3, 2, 1}) {
		t.Fatalf("repeat close = %v, physical release order = %v", repeated, order)
	}
}

func TestManagedScopeCleanupBoundary(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "automatic"
		if explicit {
			name = "explicit"
		}

		t.Run(name, func(t *testing.T) {
			recorder := &recordedScopeTest{TB: t}
			scope := sdktest.NewManagedScope(recorder, 1)
			releases := 0
			failure := errors.New("release sentinel")
			_, err := scope.Invoke(t.Context(), func(ctx context.Context) (runtime.Value, error) {
				_, err := sdk.AcquireManaged(ctx, func() (*runtime.Acquisition, error) {
					return runtime.NewAcquisition(func() error { releases++; return failure }), nil
				})

				return runtime.None, err
			})
			if err != nil || releases != 0 || recorder.cleanup == nil {
				t.Fatalf("invoke = %v, releases = %d, cleanup registered = %v", err, releases, recorder.cleanup != nil)
			}

			if explicit {
				if err := scope.Close(); !errors.Is(err, failure) {
					t.Fatalf("explicit close = %v", err)
				}
			}

			recorder.cleanup()

			wantReports := 1
			if explicit {
				wantReports = 0
			}
			if releases != 1 || len(recorder.reported) != wantReports {
				t.Fatalf("releases = %d, cleanup reports = %q", releases, recorder.reported)
			}
			if !explicit && !strings.Contains(recorder.reported[0], failure.Error()) {
				t.Fatalf("automatic cleanup report lost release error: %q", recorder.reported[0])
			}
		})
	}
}

func TestManagedScopeRejectsInvalidCapacity(t *testing.T) {
	recorder := &recordedScopeTest{TB: t}
	defer func() {
		if got := recover(); got != recorder || !strings.Contains(recorder.fatal, "capacity must be positive") || recorder.cleanup != nil {
			t.Fatalf("invalid capacity: fatal = %q, registered cleanup = %v", recorder.fatal, recorder.cleanup != nil)
		}
	}()

	sdktest.NewManagedScope(recorder, 0)
}
