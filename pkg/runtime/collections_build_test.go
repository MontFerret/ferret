package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func fill(values ...runtime.Value) func(context.Context, runtime.List) error {
	return func(ctx context.Context, destination runtime.List) error {
		for _, value := range values {
			if err := destination.Append(ctx, value); err != nil {
				return err
			}
		}

		return nil
	}
}

func TestBuildCollectionRollsBackOnErrorAndPanic(t *testing.T) {
	fault, cleanup := errors.New("append failed"), errors.New("release failed")
	payload := errors.New("append panicked")
	releasePanic := errors.New("release panicked")
	for _, tc := range []struct {
		wantPayload any
		source      *closableList
		wantCleanup *runtime.CleanupPanic
		name        string
		wantErr     []error
		wantCloses  int
	}{
		{name: "success", source: &closableList{}, wantErr: nil, wantPayload: nil, wantCloses: 0, wantCleanup: nil},
		{name: "population error", source: &closableList{appendErr: fault}, wantErr: []error{fault}, wantPayload: nil, wantCloses: 1, wantCleanup: nil},
		{name: "population error and release error", source: &closableList{appendErr: fault, closeErr: cleanup}, wantErr: []error{fault, cleanup}, wantPayload: nil, wantCloses: 1, wantCleanup: nil},
		{name: "population panic", source: &closableList{appendPanic: payload}, wantErr: nil, wantPayload: payload, wantCloses: 1, wantCleanup: nil},
		{name: "population panic and release error", source: &closableList{appendPanic: payload, closeErr: cleanup}, wantErr: nil, wantPayload: payload, wantCloses: 1, wantCleanup: nil},
		{name: "population error and release panic", source: &closableList{appendErr: fault, closePanic: releasePanic}, wantErr: []error{fault, releasePanic}, wantPayload: nil, wantCloses: 1, wantCleanup: &runtime.CleanupPanic{}},
		{name: "factory error", source: &closableList{newErr: fault}, wantErr: []error{fault}, wantPayload: nil, wantCloses: 0, wantCleanup: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.source.Array = runtime.NewArrayWith(runtime.Int(7))
			var result runtime.List
			var err error
			recovered := func() (recovered any) {
				defer func() { recovered = recover() }()
				result, err = runtime.BuildCollection(t.Context(), runtime.Factory[runtime.List](tc.source), fill(runtime.Int(1)))

				return nil
			}()
			if recovered != tc.wantPayload {
				t.Fatalf("panic = %v, want %v", recovered, tc.wantPayload)
			}

			for _, want := range tc.wantErr {
				if !errors.Is(err, want) {
					t.Fatalf("error %v lost %v", err, want)
				}
			}

			if tc.wantCleanup != nil && !errors.As(err, &tc.wantCleanup) {
				t.Fatalf("release panic not captured: %v", err)
			}

			if len(tc.wantErr) == 0 && tc.wantPayload == nil {
				if err != nil || result != tc.source.created {
					t.Fatalf("result = %v, %v", result, err)
				}
			}

			if tc.source.news != 1 || (tc.source.created != nil && tc.source.created.closes != tc.wantCloses) || tc.source.closes != 0 {
				t.Fatalf("news=%d destination closes=%v source closes=%d", tc.source.news, tc.source.created, tc.source.closes)
			}

			if length, err := tc.source.Length(t.Context()); err != nil || length != 1 {
				t.Fatal("borrowed source changed")
			}
		})
	}
}

func TestBuildCollectionLeavesInMemoryDestinationsAlone(t *testing.T) {
	source := runtime.NewArrayWith(runtime.Int(1), runtime.Int(2))
	result, err := runtime.BuildCollection(t.Context(), runtime.Factory[runtime.List](source), fill(runtime.Int(3)))
	if err != nil {
		t.Fatal(err)
	}

	if length, err := result.Length(t.Context()); err != nil || length != 1 {
		t.Fatalf("destination length = %d, %v", length, err)
	}

	fault := errors.New("population failed")
	if _, err := runtime.BuildCollection(t.Context(), runtime.Factory[runtime.List](source), func(context.Context, runtime.List) error { return fault }); !errors.Is(err, fault) {
		t.Fatalf("error = %v", err)
	}

	if _, err := runtime.BuildCollection[runtime.List](t.Context(), nil, fill()); !errors.Is(err, runtime.ErrInvalidArgument) {
		t.Fatalf("nil factory = %v", err)
	}
}

// A declared managed destination is reserved before New, published to the
// enclosing owner after population and released once with it. Without issued
// authority the caller owns it, as the factory contract already promises.
func TestBuildCollectionManagedDestination(t *testing.T) {
	fault := errors.New("append failed")
	owner, err := ownership.NewExecution(1)
	if err != nil {
		t.Fatal(err)
	}
	published := &closableList{Array: runtime.NewArrayWith(runtime.Int(7)), declared: true}
	rejected := &closableList{Array: runtime.NewArray(0), declared: true}
	failed := &closableList{Array: runtime.NewArray(0), declared: true, appendErr: fault}
	_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
		result, err := runtime.BuildCollection(call, runtime.Factory[runtime.List](failed), fill(runtime.Int(1)))
		if !errors.Is(err, fault) || result != nil || failed.created.closes != 1 {
			t.Fatalf("failed population = %v, %v, closes = %d", result, err, failed.created.closes)
		}

		result, err = runtime.BuildCollection(call, runtime.Factory[runtime.List](published), fill(runtime.Int(1)))
		if err != nil || result != published.created || published.created.closes != 0 {
			t.Fatalf("published destination = %v, %v", result, err)
		}

		// The published destination holds the only slot.
		if _, err := runtime.BuildCollection(call, runtime.Factory[runtime.List](rejected), fill()); !errors.Is(err, runtime.ErrAcquisitionLimit) || rejected.news != 0 {
			t.Fatalf("at capacity = %v, news = %d", err, rejected.news)
		}

		return runtime.None, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if length, err := published.created.Length(t.Context()); err != nil || length != 1 || published.created.closes != 0 {
		t.Fatalf("published destination unusable before owner close: %d, %v, closes = %d", length, err, published.created.closes)
	}

	if err := owner.Drain(); err != nil || published.created.closes != 1 {
		t.Fatalf("drain = %v, closes = %d", err, published.created.closes)
	}

	standalone := &closableList{Array: runtime.NewArray(0), declared: true}
	result, err := runtime.BuildCollection(t.Context(), runtime.Factory[runtime.List](standalone), fill(runtime.Int(1)))
	if err != nil || result != standalone.created || standalone.created.closes != 0 {
		t.Fatalf("standalone managed destination = %v, %v", result, err)
	}
}
