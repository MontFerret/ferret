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
			fallback := captureFallback(t)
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

			// Only a rollback failure that a panic left without a return is
			// reported; this standalone call has no boundary but the fallback.
			unreturned := tc.wantPayload != nil && tc.source.closeErr != nil
			if (len(*fallback) == 1) != unreturned || (unreturned && !errors.Is((*fallback)[0], cleanup)) {
				t.Fatalf("fallback received %v", *fallback)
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

// A managed destination keeps the admission restrictions of the invocation it
// was reserved under. A context that only derives from that invocation is
// refused before New, and an invocation that returns or is canceled while the
// destination is being filled can no longer publish it: the destination is
// rolled back once, and the sources and members it borrowed stay with their
// owners.
func TestBuildCollectionManagedDestinationKeepsInvocationAuthority(t *testing.T) {
	newMember := func(releases *int) managedMember {
		return managedMember{runtime.String("member"), runtime.NewAcquisition(func() error { *releases++; return nil })}
	}
	expectNoFreeSlot := func(t *testing.T, owner ownership.Owner, when string) {
		t.Helper()
		invoke(t, t.Context(), owner, func(call runtime.CallContext) {
			if _, err := invocation.Reserve(call); !errors.Is(err, runtime.ErrAcquisitionLimit) {
				t.Fatalf("%s: reservation = %v, want the destination's slot still charged", when, err)
			}
		})
	}

	for _, d := range derivations {
		t.Run("derived context/"+d.name, func(t *testing.T) {
			owner := newExecution(t, 1)
			managed := &closableList{Array: runtime.NewArray(0), declared: true}
			plain := &closableList{Array: runtime.NewArray(0)}
			var retained context.Context
			invoke(t, t.Context(), owner, func(call runtime.CallContext) {
				derived, cancel := d.derive(call)
				defer cancel()

				retained = derived
				if _, err := runtime.BuildCollection(derived, runtime.Factory[runtime.List](managed), fill(runtime.Int(1))); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
					t.Fatalf("managed destination under a derived context = %v", err)
				}

				// An in-memory destination never consults authority.
				result, err := runtime.BuildCollection(derived, runtime.Factory[runtime.List](plain), fill(runtime.Int(1)))
				if err != nil || result != plain.created || plain.created.closes != 0 {
					t.Fatalf("plain destination under a derived context = %v, %v", result, err)
				}

				if _, err := invocation.Reserve(call); err != nil {
					t.Fatalf("a refused or plain destination spent the managed slot: %v", err)
				}
			})

			if _, err := runtime.BuildCollection(retained, runtime.Factory[runtime.List](managed), fill(runtime.Int(1))); !errors.Is(err, runtime.ErrOwnershipUnavailable) {
				t.Fatalf("managed destination after revocation = %v", err)
			}

			if managed.news != 0 {
				t.Fatalf("refused destination was opened %d times", managed.news)
			}

			if err := owner.Drain(); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("revoked during population", func(t *testing.T) {
		type built struct {
			result runtime.List
			err    error
		}
		owner := newExecution(t, 2)
		memberReleases := 0
		member := newMember(&memberReleases)
		lent := &countingCursor{values: ints(1, 2)}
		factory := &closableList{Array: runtime.NewArray(0), declared: true}
		entered, resume := make(chan struct{}), make(chan struct{})
		done := make(chan built, 1)
		invoke(t, t.Context(), owner, func(call runtime.CallContext) {
			if err := call.Adopt(member); err != nil {
				t.Fatal(err)
			}

			go func() {
				result, err := runtime.BuildCollection(call, runtime.Factory[runtime.List](factory), func(ctx context.Context, destination runtime.List) error {
					close(entered)
					<-resume

					if err := destination.Append(ctx, member); err != nil {
						return err
					}

					return runtime.ForEach(ctx, borrowedSource(lent), func(ctx context.Context, value, _ runtime.Value) (runtime.Boolean, error) {
						return true, destination.Append(ctx, value)
					})
				})
				done <- built{result, err}
			}()

			<-entered
		})

		expectNoFreeSlot(t, owner, "population running after revocation")
		close(resume)

		outcome := <-done
		if !errors.Is(outcome.err, runtime.ErrOwnershipUnavailable) || outcome.result != nil {
			t.Fatalf("publication after revocation = %v, %v", outcome.result, outcome.err)
		}

		if factory.news != 1 || factory.created.closes != 1 {
			t.Fatalf("destination opens = %d, rollbacks = %d", factory.news, factory.created.closes)
		}

		if memberReleases != 0 || lent.closes != 0 {
			t.Fatalf("rollback released a borrowed member (%d) or source (%d)", memberReleases, lent.closes)
		}

		// The rolled-back destination returned its slot.
		next := &closableList{Array: runtime.NewArray(0), declared: true}
		invoke(t, t.Context(), owner, func(call runtime.CallContext) {
			if _, err := runtime.BuildCollection(call, runtime.Factory[runtime.List](next), fill(runtime.Int(1))); err != nil {
				t.Fatalf("build after rollback = %v", err)
			}
		})

		if err := owner.Drain(); err != nil || memberReleases != 1 || next.created.closes != 1 || factory.created.closes != 1 {
			t.Fatalf("drain = %v, member = %d, published = %d, rolled back = %d", err, memberReleases, next.created.closes, factory.created.closes)
		}
	})

	t.Run("canceled during population", func(t *testing.T) {
		cause := errors.New("authority canceled")
		owner := newExecution(t, 2)
		memberReleases := 0
		member := newMember(&memberReleases)
		factory := &closableList{Array: runtime.NewArray(0), declared: true}
		parent, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)

		invoke(t, parent, owner, func(call runtime.CallContext) {
			if err := call.Adopt(member); err != nil {
				t.Fatal(err)
			}

			result, err := runtime.BuildCollection(call, runtime.Factory[runtime.List](factory), func(ctx context.Context, destination runtime.List) error {
				if err := destination.Append(ctx, member); err != nil {
					return err
				}

				cancel(cause)

				return nil
			})
			if !errors.Is(err, context.Canceled) || !errors.Is(err, cause) || result != nil {
				t.Fatalf("publication after cancellation = %v, %v", result, err)
			}
		})

		if factory.news != 1 || factory.created.closes != 1 || memberReleases != 0 {
			t.Fatalf("opens = %d, rollbacks = %d, member releases = %d", factory.news, factory.created.closes, memberReleases)
		}

		if err := owner.Drain(); err != nil || memberReleases != 1 || factory.created.closes != 1 {
			t.Fatalf("drain = %v, member = %d, rolled back = %d", err, memberReleases, factory.created.closes)
		}
	})
}

type inaccessibleDestination struct {
	*runtime.Array
	fault  error
	reads  int
	closes int
}

func (v *inaccessibleDestination) New(context.Context) (runtime.List, error) { return v, nil }
func (v *inaccessibleDestination) ResourceID() uint64                        { return 1 }
func (v *inaccessibleDestination) Acquisition() *runtime.Acquisition         { v.reads++; panic(v.fault) }
func (v *inaccessibleDestination) Close() error                              { v.closes++; return nil }

func TestRollbackDestinationPreservesPopulationPanic(t *testing.T) {
	work, lookup := errors.New("population"), errors.New("acquisition lookup")
	dst := &inaccessibleDestination{Array: runtime.NewArray(0), fault: lookup}
	fallback := captureFallback(t)
	got := recoverFrom(func() {
		_, _ = runtime.BuildCollection(t.Context(), runtime.Factory[runtime.List](dst), func(context.Context, runtime.List) error { panic(work) })
	})
	var fault *runtime.CleanupPanic
	if got != work || dst.reads != 1 || dst.closes != 0 || len(*fallback) != 1 || !errors.As((*fallback)[0], &fault) || fault.Payload != lookup || len(fault.Stack) == 0 {
		t.Fatalf("panic %v, reads %d, closes %d, fallback %v", got, dst.reads, dst.closes, *fallback)
	}
}
