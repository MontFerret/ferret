package sdk_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
)

func TestAcquireViewAdmission(t *testing.T) {
	if _, _, err := sdk.Standalone(t.Context(), 0); err == nil {
		t.Fatal("accepted an unbounded standalone account")
	}

	parent, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	root, end, err := sdk.Standalone(parent, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer end()

	starts, closes := 0, 0
	value := [1]string{"view"}
	open := func(context.Context) ([1]string, func() error, error) {
		starts++

		return value, func() error { closes++; return nil }, nil
	}
	refuse := func(ctx context.Context, want ...error) {
		t.Helper()
		before := starts
		v, err := sdk.Acquire(ctx, open)
		for _, cause := range want {
			if !errors.Is(err, cause) || v != [1]string{} || starts != before {
				t.Fatalf("open = %v, %v, %d new starts, want %v", v, err, starts-before, cause)
			}
		}
	}

	refuse(t.Context(), sdk.ErrMissingAuthority)
	refuse(runtime.NewDirectCallContext(root), sdk.ErrMissingAuthority)
	request, stop := context.WithCancelCause(root)
	cause := errors.New("request ended")
	stop(cause)
	refuse(request, context.Canceled, cause)
	got, err := sdk.Acquire(root, open)
	if got != value || err != nil || starts != 1 || closes != 0 {
		t.Fatalf("view = %v, err = %v, starts = %d, closes = %d", got, err, starts, closes)
	}
	refuse(root, sdk.ErrResourceLimit)
	cancel(cause)
	refuse(context.WithoutCancel(root), context.Canceled, cause)
	if err := end(); err != nil || closes != 1 {
		t.Fatalf("end = %v, closes = %d", err, closes)
	}
	refuse(root, sdk.ErrExpiredAuthority)
	if err := end(); err != nil || closes != 1 {
		t.Fatalf("repeat end = %v, closes = %d", err, closes)
	}
}

func TestAcquireViewRollback(t *testing.T) {
	ctx, end, err := sdk.Standalone(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer end()

	if _, err := sdk.Acquire[int](ctx, nil); err != runtime.ErrInvalidArgument {
		t.Fatalf("nil view factory: %v", err)
	}

	if _, err := sdk.AcquireManaged[*runtime.Acquisition](ctx, nil); err != runtime.ErrInvalidArgument {
		t.Fatalf("nil managed factory: %v", err)
	}

	if _, err := sdk.AcquireHost[*runtime.Acquisition](ctx, nil); err != runtime.ErrInvalidArgument {
		t.Fatalf("nil host factory: %v", err)
	}

	openErr, closeErr := errors.New("open"), errors.New("release")
	prejoined := errors.Join(openErr, closeErr)
	calls := 0
	for _, failure := range []error{nil, prejoined} {
		v, err := sdk.Acquire(ctx, func(context.Context) (*int, func() error, error) {
			return nil, func() error {
				calls++
				_, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
					t.Fatal("reentrant open during rollback")

					return 0, nil, nil
				})
				if err != sdk.ErrResourceLimit {
					t.Fatalf("rollback refunded early: %v", err)
				}

				return closeErr
			}, failure
		})
		if failure == nil {
			failure = runtime.ErrInvalidAcquisition
		}
		parts, ok := err.(interface{ Unwrap() []error })
		if v != nil || !ok || !slices.Equal(parts.Unwrap(), []error{failure, closeErr}) {
			t.Fatalf("view=%v err=%v", v, err)
		}
	}
	if calls != 2 {
		t.Fatalf("rollback attempts=%d", calls)
	}
	if _, err := sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
		return 1, nil, nil
	}); err != runtime.ErrInvalidAcquisition {
		t.Fatalf("nil release accepted: %v", err)
	}

	func() {
		defer func() {
			if recover() != openErr {
				t.Fatal("lost factory panic")
			}
		}()
		_, _ = sdk.Acquire(ctx, func(context.Context) (int, func() error, error) { panic(openErr) })
	}()
	if err := sdk.Transfer(ctx, runtime.NewAcquisition(func() error { return nil })); err != nil {
		t.Fatalf("slot not reusable after rollback: %v", err)
	}
}

func TestAcquireViewCancellationAndSeal(t *testing.T) {
	for _, by := range []string{"request", "issuer"} {
		t.Run(by, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, end, err := sdk.Standalone(t.Context(), 1)
				if err != nil {
					t.Fatal(err)
				}
				request, cancel := context.WithCancelCause(ctx)
				defer cancel(nil)
				cause := errors.New("canceled")
				finish, retire := make(chan struct{}), make(chan struct{})
				releases := 0
				worker, closed := make(chan error, 1), make(chan error, 1)
				go func() {
					v, err := sdk.Acquire(request, func(got context.Context) (int, func() error, error) {
						if got != request {
							t.Error("open lost the request")
						}
						<-finish

						return 7, func() error {
							releases++
							<-retire

							return nil
						}, nil
					})
					if v != 0 {
						t.Error("late view escaped")
					}
					worker <- err
				}()
				synctest.Wait()
				want := error(sdk.ErrExpiredAuthority)
				if by == "issuer" {
					go func() { closed <- end() }()
					synctest.Wait()
				} else {
					cancel(cause)
					want = sdk.ErrResourceLimit
				}
				close(finish)
				synctest.Wait()
				if releases != 1 {
					t.Fatal("missing rollback")
				}
				if err := sdk.Transfer(ctx, nil); by == "issuer" && err != want {
					t.Fatalf("seal allowed transfer inspection: %v", err)
				}
				_, err = sdk.Acquire(ctx, func(context.Context) (int, func() error, error) {
					t.Fatal("open started while rolling back")

					return 0, nil, nil
				})
				if err != want {
					t.Fatalf("during rollback got %v, want %v", err, want)
				}
				select {
				case <-closed:
					t.Fatal("end did not wait for rollback")
				default:
				}
				close(retire)
				err = <-worker
				if by == "request" {
					if !errors.Is(err, cause) || !errors.Is(err, context.Canceled) {
						t.Fatalf("commit lost cancellation: %v", err)
					}
					if err := sdk.Transfer(ctx, runtime.NewAcquisition(func() error { return nil })); err != nil {
						t.Fatalf("slot not reusable: %v", err)
					}
					closed <- end()
				} else if !errors.Is(err, sdk.ErrExpiredAuthority) {
					t.Fatalf("commit after seal: %v", err)
				}
				if err := <-closed; err != nil || releases != 1 {
					t.Fatalf("end=%v releases=%d", err, releases)
				}
			})
		})
	}
}

func TestAcquireViewFactoryReturnsCancellation(t *testing.T) {
	root, end, err := sdk.Standalone(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(root)
	defer cancel(nil)
	cause, fault := errors.New("request canceled"), errors.New("rollback")
	calls := 0
	v, err := sdk.Acquire(ctx, func(request context.Context) (int, func() error, error) {
		cancel(cause)

		return 9, func() error {
			calls++

			return fault
		}, request.Err()
	})
	if v != 0 || !errors.Is(err, context.Canceled) || !errors.Is(err, cause) || !errors.Is(err, fault) {
		t.Fatalf("canceled partial handoff: value=%d err=%v", v, err)
	}
	if err := end(); err != nil || calls != 1 {
		t.Fatalf("end=%v attempted=%d", err, calls)
	}
}
