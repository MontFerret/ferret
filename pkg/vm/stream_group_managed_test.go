package vm

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

func TestManagedStreamGroupOpensEachArmOnce(t *testing.T) {
	fault := errors.New("subscribe failed")
	payload := errors.New("subscribe panicked")
	for _, tc := range []struct {
		wantErr   error
		wantPanic any
		name      string
		capacity  int
	}{
		{name: "success", capacity: 3},
		{name: "later subscribe fails", capacity: 3, wantErr: fault},
		{name: "budget exhausted", capacity: 1, wantErr: runtime.ErrAcquisitionLimit},
		{name: "later subscribe panics", capacity: 3, wantPanic: payload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, err := ownership.NewExecution(tc.capacity)
			requireManaged(t, err)
			started := make(chan struct{})
			a, b := newStrictObservable(), newStrictObservable()
			first := &streamGroupSetupObservable{subscribeFn: func(ctx context.Context) (runtime.Stream, error) {
				close(started)

				return a.Subscribe(ctx, runtime.Subscription{})
			}}
			var second runtime.Observable = b
			if tc.wantErr == fault {
				b.subscribeErr = fault
			}

			if tc.wantPanic != nil {
				second = &panickingObservable{payload: payload}
			}

			descriptors := []streamGroupDescriptor{
				{observable: first, eventName: "tick"},
				{observable: gatedSubscription{second, started}, eventName: "tick"},
			}
			recovered := capturePanic(func() {
				_, err = invocation.Invoke(t.Context(), owner, func(call runtime.CallContext) (runtime.Value, error) {
					permit, _, err := invocation.Authority(call)
					requireManaged(t, err)
					group, err := openStreamGroup(invocation.Isolate(call), permit, descriptors)
					if !errors.Is(err, tc.wantErr) {
						t.Fatalf("open = %v, want %v", err, tc.wantErr)
					}

					if err == nil {
						requireManaged(t, group.Close())
						requireManaged(t, group.Close())
					}

					return runtime.None, nil
				})
				requireManaged(t, err)
			})
			if recovered != tc.wantPanic {
				t.Fatalf("panic = %v, want %v", recovered, tc.wantPanic)
			}

			if a.subscriptions != 1 || a.stream.closeCount() != 1 {
				t.Fatalf("first arm starts=%d closes=%d", a.subscriptions, a.stream.closeCount())
			}

			wantStarts, wantCloses := 1, 1
			if tc.wantPanic != nil || tc.capacity == 1 {
				wantStarts, wantCloses = 0, 0
			} else if tc.wantErr != nil {
				wantCloses = 0
			}

			if b.subscriptions != wantStarts || b.stream.closeCount() != wantCloses {
				t.Fatalf("second arm starts=%d closes=%d, want %d and %d", b.subscriptions, b.stream.closeCount(), wantStarts, wantCloses)
			}

			requireManaged(t, owner.Drain())
		})
	}
}

// The VM checks cancellation before ARM_DONE and can unwind the entire
// group. Retire one arm directly to exercise both orders of its two joins.
func TestManagedStreamGroupArmRetirement(t *testing.T) {
	for _, path := range []string{"local", "deadline"} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				checkArmRetirement(t, path)
			})
		})
	}
}

func checkArmRetirement(t *testing.T, path string) {
	t.Helper()
	cause := errors.New("caller deadline")
	parent, cancel := context.WithTimeoutCause(t.Context(), time.Millisecond, cause)
	defer cancel()
	ctx := &delayedWaitDeadline{parent, make(chan struct{}), make(chan struct{})}

	entered := make(chan context.Context)
	resume := make(chan struct{})
	first := newOpenStrictObservable(func(c context.Context) {
		entered <- c
		<-resume
	})

	// Deliver a message to start the iterator, then leave this loan open.
	var peer context.Context
	second := newOpenStrictObservable(func(c context.Context) { peer = c })
	second.stream.events = make(chan runtime.Message, 1)
	second.stream.events <- runtime.NewValueMessage(runtime.Int(7))

	owner, err := ownership.NewExecution(1)
	requireManaged(t, err)
	group, err := openStreamGroup(ctx, owner.PermitContext(ctx), []streamGroupDescriptor{
		{observable: first, eventName: "a"},
		{observable: &waitLoan{second}, eventName: "b"},
	})
	requireManaged(t, err)
	it := group.Iterate(0).(*data.StreamGroupIterator)
	requireManaged(t, it.Next(ctx))
	reader := <-entered

	if path == "deadline" {
		// Let the worker exit while the caller's notification is held.
		<-parent.Done()
		close(ctx.done)
		close(resume)
		synctest.Wait()
	}

	retired := make(chan error, 1)
	go func() { retired <- it.ArmDone(0) }()
	synctest.Wait()
	if len(retired) != 0 || first.stream.closeCount() != 0 {
		t.Error("arm settled before both reader exit and cancellation")
	}

	if path == "local" {
		if reader.Err() != context.Canceled || ctx.Err() != nil {
			t.Errorf("inside Read: reader=%v caller=%v", reader.Err(), ctx.Err())
		}

		close(resume)
	} else {
		if reader.Err() != nil {
			t.Errorf("reader canceled before notification: %v", reader.Err())
		}

		close(ctx.resume)
	}

	synctest.Wait()
	select {
	case err := <-retired:
		requireManaged(t, err)
	default:
		t.Fatal("arm did not retire after reader exit and cancellation")
	}

	if path == "deadline" {
		if reader.Err() != context.DeadlineExceeded || context.Cause(reader) != cause {
			t.Errorf("reader error=%v cause=%v", reader.Err(), context.Cause(reader))
		}
	} else if ctx.Err() != nil || peer.Err() != nil {
		t.Errorf("retiring one arm stopped caller=%v peer=%v", ctx.Err(), peer.Err())
	}

	if first.stream.closeCount() != 1 {
		t.Error("fresh arm still open after retirement")
	}

	requireManaged(t, it.Close())
	requireManaged(t, owner.Drain())
	if first.stream.closeCount() != 1 || second.stream.closeCount() != 0 {
		t.Errorf("fresh closes=%d loan closes=%d", first.stream.closeCount(), second.stream.closeCount())
	}
}
