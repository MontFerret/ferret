package utils

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func TestWaitDurationContract(t *testing.T) {
	callCtx := runtime.NewDirectCallContext(t.Context())
	if value, err := Wait(callCtx, runtime.ZeroDuration); err != nil || value != runtime.None {
		t.Fatalf("Wait(0s) = %v, %v", value, err)
	}
	if value, err := Wait(callCtx, runtime.NewInt(0)); err != nil || value != runtime.None {
		t.Fatalf("Wait(0ms) = %v, %v", value, err)
	}
	if value, err := Wait(callCtx, runtime.NewString("0s")); err != nil || value != runtime.None {
		t.Fatalf("Wait(\"0s\") = %v, %v", value, err)
	}
	if _, err := Wait(callCtx, runtime.NewDuration(-time.Nanosecond)); !errors.Is(err, runtime.ErrInvalidArgument) {
		t.Fatalf("Wait(negative) error = %v", err)
	}
}

func TestWaitCancellation(t *testing.T) {
	parentCtx, cancel := context.WithCancel(t.Context())
	ctx := runtime.NewDirectCallContext(parentCtx)
	cancel()

	if _, err := Wait(ctx, runtime.NewDuration(time.Hour)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait(canceled) error = %v", err)
	}
}

func TestWaitCancellationWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	observed := &observedWaitContext{Context: ctx, ready: make(chan struct{})}
	finished := make(chan error, 1)
	go func() {
		_, err := Wait(runtime.NewDirectCallContext(observed), runtime.NewDuration(time.Hour))
		finished <- err
	}()

	select {
	case <-observed.ready:
		cancel()
	case <-time.After(5 * time.Second):
		t.Fatal("Wait never reached its cancellation select")
	}

	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Wait error = %v, want cancellation", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not observe cancellation")
	}
}

func TestWaitDeadline(t *testing.T) {
	parentCtx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	ctx := runtime.NewDirectCallContext(parentCtx)
	defer cancel()

	if _, err := Wait(ctx, runtime.NewDuration(time.Hour)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait error = %v, want deadline exceeded", err)
	}
}
