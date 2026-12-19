package vm

import (
	"context"
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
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
