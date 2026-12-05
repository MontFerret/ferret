package sdk_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestAcquireConcurrentFactories(t *testing.T) {
	const workers = 8

	for _, tc := range []struct {
		name     string
		capacity int
	}{
		{"independent", workers},
		{"final slot", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := sdktest.NewManagedScope(t, tc.capacity)
			var factories, releases atomic.Int32
			start := make(chan struct{})
			entered := make(chan struct{}, workers)
			unblock := make(chan struct{})
			resume := sync.OnceFunc(func() { close(unblock) })
			defer resume()

			finished := make(chan error, workers)
			invokeManaged(t, scope, func(ctx runtime.CallContext) {
				for range workers {
					go func() {
						<-start
						_, err := sdk.Acquire(ctx, func() (*runtime.Acquisition, error) {
							factories.Add(1)
							entered <- struct{}{}
							<-unblock

							return runtime.NewAcquisition(func() error { releases.Add(1); return nil }), nil
						})
						finished <- err
					}()
				}

				close(start)

				for range tc.capacity {
					awaitAcquireEvent(t, entered)
				}
				for range workers - tc.capacity {
					requireAcquisitionError(t, awaitAcquireEvent(t, finished), runtime.ErrAcquisitionLimit)
				}

				resume()

				for range tc.capacity {
					requireAcquisitionError(t, awaitAcquireEvent(t, finished), nil)
				}
			})

			if factories.Load() != int32(tc.capacity) || releases.Load() != 0 {
				t.Fatalf("before close: factories = %d, releases = %d", factories.Load(), releases.Load())
			}

			requireAcquisitionError(t, scope.Close(), nil)

			if releases.Load() != int32(tc.capacity) {
				t.Fatalf("releases = %d, capacity = %d", releases.Load(), tc.capacity)
			}
		})
	}
}

func TestAcquireConcurrentAliasedOffers(t *testing.T) {
	first := sdktest.NewManagedScope(t, 1)
	second := sdktest.NewManagedScope(t, 1)
	var factories, releases atomic.Int32
	h := runtime.NewAcquisition(func() error { releases.Add(1); return nil })
	alias := *h
	entered := make(chan struct{}, 2)
	unblock := make(chan struct{})
	resume := sync.OnceFunc(func() { close(unblock) })
	defer resume()

	finished := make(chan error, 2)
	for _, offer := range []struct {
		scope  *sdktest.ManagedScope
		handle *runtime.Acquisition
	}{
		{first, h},
		{second, &alias},
	} {
		go func() {
			_, err := offer.scope.Invoke(t.Context(), func(ctx runtime.CallContext) (runtime.Value, error) {
				_, err := sdk.Acquire(ctx, func() (*runtime.Acquisition, error) {
					factories.Add(1)
					entered <- struct{}{}
					<-unblock

					return offer.handle, nil
				})

				return runtime.None, err
			})
			finished <- err
		}()
	}

	awaitAcquireEvent(t, entered)
	awaitAcquireEvent(t, entered)
	resume()

	firstErr, secondErr := awaitAcquireEvent(t, finished), awaitAcquireEvent(t, finished)
	if firstErr != nil {
		firstErr, secondErr = secondErr, firstErr
	}
	if firstErr != nil || secondErr != runtime.ErrAcquisitionOwned || factories.Load() != 2 || releases.Load() != 0 {
		t.Fatalf("offers = %v, %v, factories = %d, releases = %d", firstErr, secondErr, factories.Load(), releases.Load())
	}

	requireAcquisitionError(t, first.Close(), nil)
	requireAcquisitionError(t, second.Close(), nil)

	if releases.Load() != 1 {
		t.Fatalf("release count = %d", releases.Load())
	}
}

func TestAcquireNestedIndependentResources(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 2)
	var releaseOrder []string
	newCloser := func(name string) *factoryCloser {
		return &factoryCloser{release: func() error {
			releaseOrder = append(releaseOrder, name)

			return nil
		}}
	}

	invokeManaged(t, scope, func(ctx runtime.CallContext) {
		// The inner helper can reserve the final slot and publish before the
		// outer factory returns. The outer reservation still covers its open.
		outer, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
			_, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) { return newCloser("inner"), nil })
			if err != nil {
				return nil, err
			}

			return newCloser("outer"), nil
		})
		requireAcquisitionError(t, err, nil)

		if outer == nil || len(releaseOrder) != 0 {
			t.Fatalf("outer = %v, releases = %v", outer, releaseOrder)
		}
	})

	requireAcquisitionError(t, scope.Close(), nil)

	if len(releaseOrder) != 2 || releaseOrder[0] != "outer" || releaseOrder[1] != "inner" {
		t.Fatalf("release order = %v", releaseOrder)
	}
}

func TestAcquireCanceledFactoryRollback(t *testing.T) {
	for _, mode := range []string{"ordinary Go closer", "managed cleanup panic"} {
		t.Run(mode, func(t *testing.T) {
			scope := sdktest.NewManagedScope(t, 1)
			parent, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("factory canceled")
			cleanupFailure := runtime.ErrAcquisitionOwned
			factories, releases := 0, 0

			_, err := scope.Invoke(parent, func(ctx runtime.CallContext) (runtime.Value, error) {
				if mode == "ordinary Go closer" {
					result, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
						factories++
						cancel(cause)

						return &factoryCloser{release: func() error { releases++; return cleanupFailure }}, nil
					})
					if result != nil {
						t.Fatal("published canceled host output")
					}

					return runtime.None, err
				}

				result, err := sdk.Acquire(ctx, func() (*factoryManaged, error) {
					factories++
					h := runtime.NewAcquisition(func() error { releases++; panic(cleanupFailure) })

					return &factoryManaged{
						handle: h.Acquisition,
						id:     func() uint64 { cancel(cause); return h.ResourceID() },
						close:  func() error { panic("arbitrary Close called") },
					}, nil
				})
				if result != nil {
					t.Fatal("published canceled native output")
				}

				return runtime.None, err
			})
			requireAcquisitionError(t, err, context.Canceled)
			requireAcquisitionError(t, err, cause)
			requireAcquisitionError(t, err, cleanupFailure)

			var recovered *runtime.CleanupPanic
			if mode == "managed cleanup panic" && (!errors.As(err, &recovered) || recovered.Payload != cleanupFailure || len(recovered.Stack) == 0) {
				t.Fatalf("cleanup panic = %#v", recovered)
			}

			invokeManaged(t, scope, func(ctx runtime.CallContext) {
				_, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
					return &factoryCloser{release: func() error { return nil }}, nil
				})
				requireAcquisitionError(t, err, nil)
			})

			requireAcquisitionError(t, scope.Close(), nil)

			if releases != 1 || factories != 1 {
				t.Fatalf("factories = %d, rollback releases = %d", factories, releases)
			}
		})
	}
}

func TestAcquireRevokedAfterCanceledCommit(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	parent, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	observed, proceed := make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(proceed) })
	defer resume()
	ctx := cancellationBarrier{
		Context: parent,
		onCanceled: sync.OnceFunc(func() {
			close(observed)
			<-proceed
		}),
	}
	cause, cleanup := errors.New("factory canceled"), errors.New("rollback failed")
	outcome := make(chan error, 1)
	var releases atomic.Int32

	_, err := scope.Invoke(ctx, func(call runtime.CallContext) (runtime.Value, error) {
		go func() {
			resource, err := sdk.AcquireHost(call, func() (*factoryCloser, error) {
				cancel(cause)

				return &factoryCloser{release: func() error {
					releases.Add(1)

					return cleanup
				}}, nil
			})
			if resource != nil {
				t.Error("canceled commit published a resource")
			}

			outcome <- err
		}()

		// Return while the worker reads the cancellation error from the parent.
		// Invoke revokes the permit before the worker can start rollback.
		awaitAcquireEvent(t, observed)

		return runtime.None, nil
	})
	requireAcquisitionError(t, err, nil)
	resume()
	err = awaitAcquireEvent(t, outcome)
	for _, want := range []error{context.Canceled, cause, runtime.ErrOwnershipUnavailable, cleanup} {
		requireAcquisitionError(t, err, want)
	}

	invokeManaged(t, scope, func(ctx runtime.CallContext) {
		_, err := sdk.Acquire(ctx, func() (*runtime.Acquisition, error) {
			return runtime.NewAcquisition(func() error { return nil }), nil
		})
		requireAcquisitionError(t, err, nil)
	})
	requireAcquisitionError(t, scope.Close(), nil)
	if got := releases.Load(); got != 1 {
		t.Fatalf("rollback releases = %d, want 1", got)
	}
}

func TestAcquireRevokedWorkerRetainsChargeDuringRollback(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	factoryEntered, finishFactory := make(chan struct{}), make(chan struct{})
	rollbackEntered, finishRollback := make(chan struct{}), make(chan struct{})
	resumeFactory := sync.OnceFunc(func() { close(finishFactory) })
	resumeRollback := sync.OnceFunc(func() { close(finishRollback) })
	defer resumeFactory()
	defer resumeRollback()

	firstOutcome := make(chan error, 1)
	cleanupFailure := errors.New("late release failure")
	var releases atomic.Int32

	invokeManaged(t, scope, func(ctx runtime.CallContext) {
		// Deliberately let a worker outlive the callback to verify the
		// revocation boundary. Valid callbacks join before returning.
		go func() {
			resource, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
				close(factoryEntered)
				<-finishFactory

				return &factoryCloser{release: func() error {
					releases.Add(1)
					close(rollbackEntered)
					<-finishRollback

					return cleanupFailure
				}}, nil
			})
			if resource != nil {
				t.Error("late factory published an acquisition")
			}
			firstOutcome <- err
		}()
		awaitAcquireEvent(t, factoryEntered)
	})

	resumeFactory()
	awaitAcquireEvent(t, rollbackEntered)

	invokeManaged(t, scope, func(ctx runtime.CallContext) {
		_, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
			t.Fatal("another factory used the slot during rollback")

			return nil, nil
		})
		requireAcquisitionError(t, err, runtime.ErrAcquisitionLimit)
	})

	resumeRollback()
	err := awaitAcquireEvent(t, firstOutcome)
	requireAcquisitionError(t, err, runtime.ErrOwnershipUnavailable)
	requireAcquisitionError(t, err, cleanupFailure)

	invokeManaged(t, scope, func(ctx runtime.CallContext) {
		_, err := sdk.AcquireHost(ctx, func() (*factoryCloser, error) {
			return &factoryCloser{release: func() error { return nil }}, nil
		})
		requireAcquisitionError(t, err, nil)
	})

	requireAcquisitionError(t, scope.Close(), nil)

	if releases.Load() != 1 {
		t.Fatalf("late releases = %d", releases.Load())
	}
}

func TestAcquireRevokedWorkerPreservesFactoryError(t *testing.T) {
	scope := sdktest.NewManagedScope(t, 1)
	entered, unblock := make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(unblock) })
	defer resume()

	failure := errors.New("late factory failure")
	outcome := make(chan error, 1)
	var releases atomic.Int32
	partial := runtime.NewAcquisition(func() error { releases.Add(1); return nil })

	invokeManaged(t, scope, func(ctx runtime.CallContext) {
		go func() {
			result, err := sdk.Acquire(ctx, func() (*runtime.Acquisition, error) {
				close(entered)
				<-unblock

				return partial, failure
			})
			if result != nil {
				t.Error("late failed factory published partial output")
			}

			outcome <- err
		}()
		awaitAcquireEvent(t, entered)
	})

	resume()
	err := awaitAcquireEvent(t, outcome)
	requireAcquisitionError(t, err, failure)
	requireAcquisitionError(t, err, runtime.ErrOwnershipUnavailable)

	invokeManaged(t, scope, func(ctx runtime.CallContext) {
		_, err := sdk.Acquire(ctx, func() (*runtime.Acquisition, error) {
			return runtime.NewAcquisition(func() error { return nil }), nil
		})
		requireAcquisitionError(t, err, nil)
	})

	requireAcquisitionError(t, scope.Close(), nil)

	if releases.Load() != 0 {
		t.Fatalf("scope closed the producer's partial output %d times", releases.Load())
	}

	requireAcquisitionError(t, partial.Close(), nil)

	if releases.Load() != 1 {
		t.Fatalf("producer cleanup attempts = %d", releases.Load())
	}
}

type cancellationBarrier struct {
	context.Context
	onCanceled func()
}

func (c cancellationBarrier) Err() error {
	err := c.Context.Err()
	if err != nil {
		c.onCanceled()
	}

	return err
}

func awaitAcquireEvent[T any](t *testing.T, channel <-chan T) T {
	t.Helper()

	select {
	case result := <-channel:
		return result
	case <-time.After(10 * time.Second):
		t.Fatal("acquisition worker did not reach the expected barrier")

		var zero T
		return zero
	}
}
